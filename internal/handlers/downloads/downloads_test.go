package downloads

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type fakeDownloadStore struct {
	sections      map[uint]store.DownloadSection
	items         map[uint]store.DownloadItem
	nextSectionID uint
	nextItemID    uint
	createItemErr error
}

func newFakeDownloadStore() *fakeDownloadStore {
	return &fakeDownloadStore{
		sections:      map[uint]store.DownloadSection{},
		items:         map[uint]store.DownloadItem{},
		nextSectionID: 1,
		nextItemID:    1,
	}
}

func (s *fakeDownloadStore) ListDownloadSections() (*[]store.DownloadSection, error) {
	items := make([]store.DownloadSection, 0, len(s.sections))
	for _, item := range s.sections {
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Position != items[j].Position {
			return items[i].Position < items[j].Position
		}
		return items[i].ID < items[j].ID
	})
	return &items, nil
}

func (s *fakeDownloadStore) GetDownloadSection(id uint) (*store.DownloadSection, error) {
	item, ok := s.sections[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (s *fakeDownloadStore) CreateDownloadSection(section *store.DownloadSection) error {
	if section.ID == 0 {
		section.ID = s.nextSectionID
		s.nextSectionID++
	}
	s.sections[section.ID] = *section
	return nil
}

func (s *fakeDownloadStore) UpdateDownloadSection(section *store.DownloadSection) error {
	if _, ok := s.sections[section.ID]; !ok {
		return errors.New("not found")
	}
	s.sections[section.ID] = *section
	return nil
}

func (s *fakeDownloadStore) DeleteDownloadSection(id uint) error {
	for itemID, item := range s.items {
		if item.SectionID == id {
			delete(s.items, itemID)
		}
	}
	delete(s.sections, id)
	return nil
}

func (s *fakeDownloadStore) ListDownloadItems() (*[]store.DownloadItem, error) {
	items := make([]store.DownloadItem, 0, len(s.items))
	for _, item := range s.items {
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Position != items[j].Position {
			return items[i].Position < items[j].Position
		}
		return items[i].ID < items[j].ID
	})
	return &items, nil
}

func (s *fakeDownloadStore) GetDownloadItem(id uint) (*store.DownloadItem, error) {
	item, ok := s.items[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (s *fakeDownloadStore) CreateDownloadItem(item *store.DownloadItem) error {
	if s.createItemErr != nil {
		return s.createItemErr
	}
	if item.ID == 0 {
		item.ID = s.nextItemID
		s.nextItemID++
	}
	s.items[item.ID] = *item
	return nil
}

func (s *fakeDownloadStore) UpdateDownloadItem(item *store.DownloadItem) error {
	if _, ok := s.items[item.ID]; !ok {
		return errors.New("not found")
	}
	s.items[item.ID] = *item
	return nil
}

func (s *fakeDownloadStore) DeleteDownloadItem(id uint) error {
	delete(s.items, id)
	return nil
}

type recordingDownloadActivity struct {
	entries []store.ActivityLog
}

func (s *recordingDownloadActivity) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}

func (s *recordingDownloadActivity) GetActivities(store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return &[]store.ActivityLog{}, 0, nil
}

func (s *recordingDownloadActivity) GetRecentActivities(int) (*[]store.ActivityLog, error) {
	return &[]store.ActivityLog{}, nil
}

type downloadTestFixture struct {
	root     string
	service  *mediafiles.Service
	store    *fakeDownloadStore
	activity *recordingDownloadActivity
	handler  *Handler
	manage   *ManageHandler
}

func newDownloadTestFixture(t *testing.T) *downloadTestFixture {
	t.Helper()
	root := t.TempDir()
	service, err := mediafiles.NewService(root)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	store := newFakeDownloadStore()
	activity := &recordingDownloadActivity{}
	return &downloadTestFixture{
		root:     root,
		service:  service,
		store:    store,
		activity: activity,
		handler: NewHandler(HandlerParams{
			DownloadStore: store,
			Files:         service,
		}),
		manage: NewManageHandler(ManageHandlerParams{
			DownloadStore: store,
			Files:         service,
			ActivityStore: activity,
		}),
	}
}

func (f *downloadTestFixture) addItem(t *testing.T, sectionID uint, originalName, content string, position int) store.DownloadItem {
	t.Helper()
	filename, size, err := f.service.SaveDownloadFile(originalName, strings.NewReader(content), mediafiles.MaxDownloadFileBytes)
	if err != nil {
		t.Fatalf("SaveDownloadFile: %v", err)
	}
	item := store.DownloadItem{
		ID:           f.store.nextItemID,
		SectionID:    sectionID,
		Filename:     filename,
		OriginalName: originalName,
		Size:         size,
		Position:     position,
		UpdatedAt:    time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC),
	}
	f.store.nextItemID++
	f.store.items[item.ID] = item
	return item
}

func downloadRequest(method, target string, values url.Values, params map[string]string, user *store.User) *http.Request {
	var body *strings.Reader
	if values != nil {
		body = strings.NewReader(values.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if values != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(params) > 0 {
		rctx := chi.NewRouteContext()
		for key, value := range params {
			rctx.URLParams.Add(key, value)
		}
		ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	}
	return req.WithContext(ctx)
}

func downloadMultipartRequest(t *testing.T, target string, fields map[string]string, filename string, content []byte, params map[string]string, user *store.User) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field %s: %v", key, err)
		}
	}
	if filename != "" {
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("create file: %v", err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, target, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(params) > 0 {
		rctx := chi.NewRouteContext()
		for key, value := range params {
			rctx.URLParams.Add(key, value)
		}
		ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	}
	return req.WithContext(ctx)
}

func TestDownloadsPublicPageIsSimpleListAndFilesAreServed(t *testing.T) {
	f := newDownloadTestFixture(t)
	f.store.sections[1] = store.DownloadSection{ID: 1, Title: "Statuten en reglementen", Description: "Formele documenten", Position: 1}
	f.store.sections[2] = store.DownloadSection{ID: 2, Title: "Handleidingen", Position: 2}
	f.store.sections[3] = store.DownloadSection{ID: 3, Title: "Lege kop", Position: 3}
	first := f.addItem(t, 1, "HR-2026.pdf", "%PDF-1.4 regels", 1)
	first.Name = "Huishoudelijk reglement"
	f.store.items[first.ID] = first
	second := f.addItem(t, 1, "Privacyverklaring 2026.pdf", "%PDF-1.4 privacy", 2)
	third := f.addItem(t, 2, "Bardienst.docx", "docx-inhoud", 1)
	member := &store.User{ID: 7, UserType: "lid"}

	rec := httptest.NewRecorder()
	f.handler.Index(rec, downloadRequest(http.MethodGet, "/leden/downloads", nil, nil, member))
	if rec.Code != http.StatusOK {
		t.Fatalf("downloads page status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Statuten en reglementen",
		"Formele documenten",
		"Handleidingen",
		"Lege kop",
		"Nog geen documenten in deze kop.",
		"Huishoudelijk reglement",
		"Privacyverklaring 2026.pdf",
		"Bardienst.docx",
		"PDF",
		"DOCX",
		"Bijgewerkt 04-03-2026",
		"divide-y divide-stone-200 border-y border-stone-200",
		`href="/leden/downloads/bestand/1"`,
		`href="/leden/downloads/bestand/2"`,
		`href="/leden/downloads/bestand/3"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("downloads page does not contain %q", want)
		}
	}
	if strings.Contains(body, "Downloads beheren") {
		t.Fatalf("regular member should not see download management link")
	}
	if strings.Contains(body, "HR-2026.pdf") {
		t.Fatalf("custom document name should replace the filename on the public page")
	}
	if strings.Contains(strings.ToLower(body), "subkop") {
		t.Fatalf("public page should not mention subheadings")
	}
	if strings.Index(body, "Huishoudelijk reglement") > strings.Index(body, "Privacyverklaring 2026.pdf") ||
		strings.Index(body, "Privacyverklaring 2026.pdf") > strings.Index(body, "Handleidingen") ||
		strings.Index(body, "Handleidingen") > strings.Index(body, "Bardienst.docx") {
		t.Fatalf("sections and downloads should follow configured order")
	}

	adminRec := httptest.NewRecorder()
	f.handler.Index(adminRec, downloadRequest(http.MethodGet, "/leden/downloads", nil, nil, &store.User{ID: 1, UserType: "admin"}))
	if !strings.Contains(adminRec.Body.String(), "Downloads beheren") || !strings.Contains(adminRec.Body.String(), `href="/admin/downloads"`) {
		t.Fatalf("admin should see download management link")
	}

	for _, tc := range []struct {
		item     store.DownloadItem
		wantType string
		wantName string
		wantBody string
	}{
		{item: first, wantType: "application/pdf", wantName: "HR-2026.pdf", wantBody: "%PDF-1.4 regels"},
		{item: second, wantType: "application/pdf", wantName: "Privacyverklaring 2026.pdf", wantBody: "%PDF-1.4 privacy"},
		{item: third, wantType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", wantName: "Bardienst.docx", wantBody: "docx-inhoud"},
	} {
		fileRec := httptest.NewRecorder()
		f.handler.File(fileRec, downloadRequest(http.MethodGet, "/leden/downloads/bestand/x", nil,
			map[string]string{"downloadId": strconv.FormatUint(uint64(tc.item.ID), 10)}, member))
		if fileRec.Code != http.StatusOK || fileRec.Body.String() != tc.wantBody {
			t.Fatalf("file %d status=%d body=%q", tc.item.ID, fileRec.Code, fileRec.Body.String())
		}
		if got := fileRec.Header().Get("Content-Type"); !strings.HasPrefix(got, tc.wantType) {
			t.Fatalf("file %d Content-Type = %q, want %q", tc.item.ID, got, tc.wantType)
		}
		disposition := fileRec.Header().Get("Content-Disposition")
		if !strings.HasPrefix(disposition, "attachment;") || !strings.Contains(disposition, tc.wantName) {
			t.Fatalf("file %d Content-Disposition = %q, want attachment with %q", tc.item.ID, disposition, tc.wantName)
		}
		if got := fileRec.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
			t.Fatalf("file %d Cache-Control = %q, want no-cache", tc.item.ID, got)
		}
	}

	for _, tc := range []struct {
		id     string
		status int
	}{
		{id: "99", status: http.StatusNotFound},
		{id: "abc", status: http.StatusNotFound},
	} {
		miss := httptest.NewRecorder()
		f.handler.File(miss, downloadRequest(http.MethodGet, "/leden/downloads/bestand/x", nil, map[string]string{"downloadId": tc.id}, member))
		if miss.Code != tc.status {
			t.Fatalf("file id %q status=%d, want %d", tc.id, miss.Code, tc.status)
		}
	}

	empty := newDownloadTestFixture(t)
	emptyRec := httptest.NewRecorder()
	empty.handler.Index(emptyRec, downloadRequest(http.MethodGet, "/leden/downloads", nil, nil, member))
	if !strings.Contains(emptyRec.Body.String(), "Nog geen downloads") {
		t.Fatalf("empty downloads page should show empty state")
	}
}

func TestDownloadManagementCreatesHeadingsAndReplacesFiles(t *testing.T) {
	f := newDownloadTestFixture(t)
	admin := &store.User{ID: 1, FirstName: "Bestuurder", UserType: "admin"}

	newSectionRec := httptest.NewRecorder()
	f.manage.NewSection(newSectionRec, downloadRequest(http.MethodGet, "/admin/downloads/koppen/nieuw", nil, nil, admin))
	if newSectionRec.Code != http.StatusOK || !strings.Contains(newSectionRec.Body.String(), "Nieuwe downloadkop") {
		t.Fatalf("new section form status=%d body=%q", newSectionRec.Code, newSectionRec.Body.String())
	}
	if strings.Contains(newSectionRec.Body.String(), `name="position"`) {
		t.Fatalf("new section form should not have a position field")
	}

	createSectionRec := httptest.NewRecorder()
	f.manage.CreateSection(createSectionRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {"Statuten en reglementen"}, "description": {"Formele documenten"}}, nil, admin))
	if createSectionRec.Code != http.StatusSeeOther || createSectionRec.Header().Get("Location") != "/admin/downloads?saved=1" {
		t.Fatalf("create section status=%d location=%q body=%q", createSectionRec.Code, createSectionRec.Header().Get("Location"), createSectionRec.Body.String())
	}
	if len(f.store.sections) != 1 || f.store.sections[1].Title != "Statuten en reglementen" || f.store.sections[1].Position != 1 {
		t.Fatalf("unexpected created section: %+v", f.store.sections)
	}

	createSecondSectionRec := httptest.NewRecorder()
	f.manage.CreateSection(createSecondSectionRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {"Handleidingen"}, "description": {"Voor commissies"}}, nil, admin))
	if createSecondSectionRec.Code != http.StatusSeeOther {
		t.Fatalf("create second section status=%d body=%q", createSecondSectionRec.Code, createSecondSectionRec.Body.String())
	}
	if f.store.sections[2].Position != 2 {
		t.Fatalf("second section should be appended at position 2: %+v", f.store.sections[2])
	}

	updateSectionRec := httptest.NewRecorder()
	f.manage.UpdateSection(updateSectionRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen/2",
		url.Values{"title": {"Handleidingen bijgewerkt"}, "description": {"Voor commissies"}}, map[string]string{"sectionId": "2"}, admin))
	if updateSectionRec.Code != http.StatusSeeOther {
		t.Fatalf("update section status=%d body=%q", updateSectionRec.Code, updateSectionRec.Body.String())
	}
	if f.store.sections[2].Title != "Handleidingen bijgewerkt" || f.store.sections[2].Position != 2 {
		t.Fatalf("section update should preserve position: %+v", f.store.sections[2])
	}

	newDownloadRec := httptest.NewRecorder()
	f.manage.NewDownload(newDownloadRec, downloadRequest(http.MethodGet, "/admin/downloads/koppen/1/downloads/nieuw", nil, map[string]string{"sectionId": "1"}, admin))
	if newDownloadRec.Code != http.StatusOK {
		t.Fatalf("new download form status=%d body=%q", newDownloadRec.Code, newDownloadRec.Body.String())
	}
	newDownloadBody := newDownloadRec.Body.String()
	for _, want := range []string{"Document toevoegen", "Statuten en reglementen", "Laat de naam leeg om de bestandsnaam te gebruiken", `name="name"`} {
		if !strings.Contains(newDownloadBody, want) {
			t.Fatalf("new download form does not contain %q", want)
		}
	}
	for _, unwanted := range []string{`name="title"`, `name="description"`, `name="position"`} {
		if strings.Contains(newDownloadBody, unwanted) {
			t.Fatalf("new download form should not contain %q", unwanted)
		}
	}

	createDownloadRec := httptest.NewRecorder()
	f.manage.CreateDownload(createDownloadRec, downloadMultipartRequest(t, "/admin/downloads/koppen/1/downloads",
		map[string]string{"name": "Privacyverklaring"}, "Privacyverklaring 2026.pdf", []byte("%PDF-1.4 privacy"), map[string]string{"sectionId": "1"}, admin))
	if createDownloadRec.Code != http.StatusSeeOther || createDownloadRec.Header().Get("Location") != "/admin/downloads?saved=1" {
		t.Fatalf("create download status=%d location=%q body=%q", createDownloadRec.Code, createDownloadRec.Header().Get("Location"), createDownloadRec.Body.String())
	}
	if len(f.store.items) != 1 {
		t.Fatalf("created %d download items, want 1", len(f.store.items))
	}
	created := f.store.items[1]
	if created.SectionID != 1 || created.Name != "Privacyverklaring" || created.OriginalName != "Privacyverklaring 2026.pdf" || created.Size != int64(len("%PDF-1.4 privacy")) || created.Position != 1 {
		t.Fatalf("unexpected created download: %+v", created)
	}
	if !strings.HasPrefix(created.Filename, "privacyverklaring-2026-") || !strings.HasSuffix(created.Filename, ".pdf") {
		t.Fatalf("unexpected stored filename %q", created.Filename)
	}
	oldPath := filepath.Join(f.root, mediafiles.DownloadsDirectory, created.Filename)
	if content, err := os.ReadFile(oldPath); err != nil || string(content) != "%PDF-1.4 privacy" {
		t.Fatalf("stored download = %q err=%v", content, err)
	}

	secondDownloadRec := httptest.NewRecorder()
	f.manage.CreateDownload(secondDownloadRec, downloadMultipartRequest(t, "/admin/downloads/koppen/1/downloads",
		nil, "Huishoudelijk reglement.pdf", []byte("%PDF-1.4 regels"), map[string]string{"sectionId": "1"}, admin))
	if secondDownloadRec.Code != http.StatusSeeOther {
		t.Fatalf("create second download status=%d body=%q", secondDownloadRec.Code, secondDownloadRec.Body.String())
	}
	if f.store.items[2].Position != 2 {
		t.Fatalf("second download should be appended at position 2: %+v", f.store.items[2])
	}

	thirdDownloadRec := httptest.NewRecorder()
	f.manage.CreateDownload(thirdDownloadRec, downloadMultipartRequest(t, "/admin/downloads/koppen/2/downloads",
		nil, "Bardienst.docx", []byte("docx-inhoud"), map[string]string{"sectionId": "2"}, admin))
	if thirdDownloadRec.Code != http.StatusSeeOther {
		t.Fatalf("create third download status=%d body=%q", thirdDownloadRec.Code, thirdDownloadRec.Body.String())
	}
	if f.store.items[3].SectionID != 2 || f.store.items[3].Position != 1 {
		t.Fatalf("unexpected third download: %+v", f.store.items[3])
	}

	indexRec := httptest.NewRecorder()
	f.manage.Index(indexRec, downloadRequest(http.MethodGet, "/admin/downloads?saved=1", nil, nil, admin))
	indexBody := indexRec.Body.String()
	for _, want := range []string{
		"Downloads opgeslagen.",
		"Statuten en reglementen",
		"Handleidingen bijgewerkt",
		"Privacyverklaring",
		"bestand: Privacyverklaring 2026.pdf",
		"Huishoudelijk reglement.pdf",
		"Bardienst.docx",
		`href="/admin/downloads/documenten/1"`,
		`href="/admin/downloads/koppen/1/downloads/nieuw"`,
		`href="/leden/downloads/bestand/1"`,
		`action="/admin/downloads/koppen/1/omlaag"`,
		`action="/admin/downloads/koppen/2/omhoog"`,
		`action="/admin/downloads/documenten/2/omhoog"`,
		`action="/admin/downloads/documenten/1/omlaag"`,
	} {
		if !strings.Contains(indexBody, want) {
			t.Fatalf("download admin index does not contain %q", want)
		}
	}
	for _, unwanted := range []string{"Volgorde:", "Subkop", "subkop"} {
		if strings.Contains(indexBody, unwanted) {
			t.Fatalf("download admin index should not contain %q", unwanted)
		}
	}

	editRec := httptest.NewRecorder()
	f.manage.EditDownload(editRec, downloadRequest(http.MethodGet, "/admin/downloads/documenten/1", nil, map[string]string{"downloadId": "1"}, admin))
	editBody := editRec.Body.String()
	for _, want := range []string{"Document bewerken", "Privacyverklaring 2026.pdf", "Bekijk huidig bestand", `action="/admin/downloads/documenten/1"`, `name="name"`, `value="Privacyverklaring"`, "Laat leeg om het huidige bestand te behouden"} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit download form does not contain %q", want)
		}
	}
	for _, unwanted := range []string{`name="title"`, `name="description"`, `name="position"`} {
		if strings.Contains(editBody, unwanted) {
			t.Fatalf("edit download form should not contain %q", unwanted)
		}
	}

	// Changing only the name keeps the current file.
	renameRec := httptest.NewRecorder()
	f.manage.UpdateDownload(renameRec, downloadMultipartRequest(t, "/admin/downloads/documenten/1",
		map[string]string{"name": "Privacyverklaring 2026"}, "", nil, map[string]string{"downloadId": "1"}, admin))
	if renameRec.Code != http.StatusSeeOther {
		t.Fatalf("rename download status=%d body=%q", renameRec.Code, renameRec.Body.String())
	}
	renamed := f.store.items[1]
	if renamed.Name != "Privacyverklaring 2026" || renamed.Filename != created.Filename || renamed.OriginalName != "Privacyverklaring 2026.pdf" {
		t.Fatalf("name update should keep the existing file: %+v", renamed)
	}

	replaceRec := httptest.NewRecorder()
	f.manage.UpdateDownload(replaceRec, downloadMultipartRequest(t, "/admin/downloads/documenten/1",
		map[string]string{"name": "Privacyverklaring 2026 definitief"}, "Privacyverklaring 2026 definitief.pdf", []byte("%PDF-1.7 nieuw"), map[string]string{"downloadId": "1"}, admin))
	if replaceRec.Code != http.StatusSeeOther {
		t.Fatalf("replace download status=%d body=%q", replaceRec.Code, replaceRec.Body.String())
	}
	replaced := f.store.items[1]
	if replaced.Filename == created.Filename || replaced.Name != "Privacyverklaring 2026 definitief" || replaced.OriginalName != "Privacyverklaring 2026 definitief.pdf" || replaced.Size != int64(len("%PDF-1.7 nieuw")) || replaced.SectionID != 1 || replaced.Position != 1 {
		t.Fatalf("file replacement did not update item correctly: %+v", replaced)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old download file should be removed after replacement, err=%v", err)
	}
	newPath := filepath.Join(f.root, mediafiles.DownloadsDirectory, replaced.Filename)
	if content, err := os.ReadFile(newPath); err != nil || string(content) != "%PDF-1.7 nieuw" {
		t.Fatalf("replacement file = %q err=%v", content, err)
	}

	// Invalid replacement preserves the current file and removes nothing.
	invalidRec := httptest.NewRecorder()
	f.manage.UpdateDownload(invalidRec, downloadMultipartRequest(t, "/admin/downloads/documenten/1",
		nil, "script.exe", []byte("kwaad"), map[string]string{"downloadId": "1"}, admin))
	if invalidRec.Code != http.StatusBadRequest || !strings.Contains(invalidRec.Body.String(), "ondersteund document") {
		t.Fatalf("invalid replacement status=%d body=%q", invalidRec.Code, invalidRec.Body.String())
	}
	if f.store.items[1].Filename != replaced.Filename {
		t.Fatalf("invalid replacement must keep existing file")
	}

	// Clearing the name falls back to the filename and keeps the current file.
	clearNameRec := httptest.NewRecorder()
	f.manage.UpdateDownload(clearNameRec, downloadMultipartRequest(t, "/admin/downloads/documenten/1",
		map[string]string{"name": "   "}, "", nil, map[string]string{"downloadId": "1"}, admin))
	if clearNameRec.Code != http.StatusSeeOther {
		t.Fatalf("clear name status=%d body=%q", clearNameRec.Code, clearNameRec.Body.String())
	}
	cleared := f.store.items[1]
	if cleared.Name != "" || cleared.Filename != replaced.Filename || cleared.OriginalName != "Privacyverklaring 2026 definitief.pdf" {
		t.Fatalf("clearing name should fall back to filename: %+v", cleared)
	}

	for _, entry := range f.activity.entries {
		if entry.EntityType != "downloads" {
			t.Fatalf("unexpected activity entity type: %+v", entry)
		}
	}

	deleteRec := httptest.NewRecorder()
	f.manage.DeleteDownload(deleteRec, downloadRequest(http.MethodPost, "/admin/downloads/documenten/1/delete", nil, map[string]string{"downloadId": "1"}, admin))
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/admin/downloads?deleted=1" {
		t.Fatalf("delete download status=%d location=%q", deleteRec.Code, deleteRec.Header().Get("Location"))
	}
	if _, exists := f.store.items[1]; exists {
		t.Fatalf("download should be deleted from store")
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("download file should be deleted, err=%v", err)
	}
}

func TestDownloadManagementReordersWithArrows(t *testing.T) {
	f := newDownloadTestFixture(t)
	admin := &store.User{ID: 1, UserType: "admin"}
	f.store.sections[1] = store.DownloadSection{ID: 1, Title: "A", Position: 1}
	f.store.sections[2] = store.DownloadSection{ID: 2, Title: "B", Position: 2}
	f.store.sections[3] = store.DownloadSection{ID: 3, Title: "C", Position: 3}
	f.addItem(t, 1, "A.pdf", "pdf", 1)
	f.addItem(t, 1, "B.pdf", "pdf", 2)
	f.addItem(t, 1, "C.pdf", "pdf", 3)
	f.addItem(t, 2, "Ander.pdf", "pdf", 1)

	sectionTitles := func() []string {
		items, _ := f.store.ListDownloadSections()
		titles := make([]string, 0, len(*items))
		for _, item := range *items {
			titles = append(titles, item.Title)
		}
		return titles
	}
	sectionItemIDs := func(sectionID uint) []uint {
		items, _ := f.store.ListDownloadItems()
		ids := []uint{}
		for _, item := range *items {
			if item.SectionID == sectionID {
				ids = append(ids, item.ID)
			}
		}
		return ids
	}
	requireIDs := func(name string, got []uint, want ...uint) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
	}

	moveDown := httptest.NewRecorder()
	f.manage.MoveSectionDown(moveDown, downloadRequest(http.MethodPost, "/admin/downloads/koppen/1/omlaag", nil, map[string]string{"sectionId": "1"}, admin))
	if moveDown.Code != http.StatusSeeOther {
		t.Fatalf("move section down status=%d body=%q", moveDown.Code, moveDown.Body.String())
	}
	if got := strings.Join(sectionTitles(), ","); got != "B,A,C" {
		t.Fatalf("sections after moving A down = %s, want B,A,C", got)
	}
	moveUp := httptest.NewRecorder()
	f.manage.MoveSectionUp(moveUp, downloadRequest(http.MethodPost, "/admin/downloads/koppen/3/omhoog", nil, map[string]string{"sectionId": "3"}, admin))
	if moveUp.Code != http.StatusSeeOther {
		t.Fatalf("move section up status=%d body=%q", moveUp.Code, moveUp.Body.String())
	}
	if got := strings.Join(sectionTitles(), ","); got != "B,C,A" {
		t.Fatalf("sections after moving C up = %s, want B,C,A", got)
	}
	if f.store.sections[2].Position != 1 || f.store.sections[3].Position != 2 || f.store.sections[1].Position != 3 {
		t.Fatalf("positions not normalised after section reorder: %+v", f.store.sections)
	}
	moveBoundary := httptest.NewRecorder()
	f.manage.MoveSectionUp(moveBoundary, downloadRequest(http.MethodPost, "/admin/downloads/koppen/2/omhoog", nil, map[string]string{"sectionId": "2"}, admin))
	if moveBoundary.Code != http.StatusSeeOther || moveBoundary.Header().Get("Location") != "/admin/downloads" {
		t.Fatalf("boundary section move status=%d location=%q", moveBoundary.Code, moveBoundary.Header().Get("Location"))
	}
	if got := strings.Join(sectionTitles(), ","); got != "B,C,A" {
		t.Fatalf("boundary section move should not change order: %s", got)
	}

	moveItemUp := httptest.NewRecorder()
	f.manage.MoveDownloadUp(moveItemUp, downloadRequest(http.MethodPost, "/admin/downloads/documenten/3/omhoog", nil, map[string]string{"downloadId": "3"}, admin))
	if moveItemUp.Code != http.StatusSeeOther {
		t.Fatalf("move item up status=%d body=%q", moveItemUp.Code, moveItemUp.Body.String())
	}
	requireIDs("items in section 1 after moving C up", sectionItemIDs(1), 1, 3, 2)
	moveItemDown := httptest.NewRecorder()
	f.manage.MoveDownloadDown(moveItemDown, downloadRequest(http.MethodPost, "/admin/downloads/documenten/1/omlaag", nil, map[string]string{"downloadId": "1"}, admin))
	if moveItemDown.Code != http.StatusSeeOther {
		t.Fatalf("move item down status=%d body=%q", moveItemDown.Code, moveItemDown.Body.String())
	}
	requireIDs("items in section 1 after moving A down", sectionItemIDs(1), 3, 1, 2)
	requireIDs("items in section 2 remain untouched", sectionItemIDs(2), 4)
	if f.store.items[3].Position != 1 || f.store.items[1].Position != 2 || f.store.items[2].Position != 3 {
		t.Fatalf("positions not normalised after download reorder: %+v", f.store.items)
	}
	itemBoundary := httptest.NewRecorder()
	f.manage.MoveDownloadUp(itemBoundary, downloadRequest(http.MethodPost, "/admin/downloads/documenten/3/omhoog", nil, map[string]string{"downloadId": "3"}, admin))
	if itemBoundary.Code != http.StatusSeeOther || itemBoundary.Header().Get("Location") != "/admin/downloads" {
		t.Fatalf("boundary download move status=%d location=%q", itemBoundary.Code, itemBoundary.Header().Get("Location"))
	}
	requireIDs("boundary download move should not change order", sectionItemIDs(1), 3, 1, 2)
}

func TestDownloadManagementValidationAndCascadeCleanup(t *testing.T) {
	f := newDownloadTestFixture(t)
	admin := &store.User{ID: 1, UserType: "admin"}

	badSection := httptest.NewRecorder()
	f.manage.CreateSection(badSection, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {""}}, nil, admin))
	if badSection.Code != http.StatusBadRequest || !strings.Contains(badSection.Body.String(), "Vul een titel") {
		t.Fatalf("invalid section status=%d body=%q", badSection.Code, badSection.Body.String())
	}
	longTitleRec := httptest.NewRecorder()
	f.manage.CreateSection(longTitleRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {strings.Repeat("x", 256)}}, nil, admin))
	if longTitleRec.Code != http.StatusBadRequest || !strings.Contains(longTitleRec.Body.String(), "maximaal 255") {
		t.Fatalf("long section title status=%d body=%q", longTitleRec.Code, longTitleRec.Body.String())
	}

	f.store.sections[1] = store.DownloadSection{ID: 1, Title: "Documenten", Position: 1}
	item := f.addItem(t, 1, "Formulier.pdf", "pdf", 1)
	itemPath := filepath.Join(f.root, mediafiles.DownloadsDirectory, item.Filename)

	missingFileRec := httptest.NewRecorder()
	f.manage.CreateDownload(missingFileRec, downloadMultipartRequest(t, "/admin/downloads/koppen/1/downloads",
		nil, "", nil, map[string]string{"sectionId": "1"}, admin))
	if missingFileRec.Code != http.StatusBadRequest || !strings.Contains(missingFileRec.Body.String(), "Kies een document") {
		t.Fatalf("missing file status=%d body=%q", missingFileRec.Code, missingFileRec.Body.String())
	}
	invalidFileRec := httptest.NewRecorder()
	f.manage.CreateDownload(invalidFileRec, downloadMultipartRequest(t, "/admin/downloads/koppen/1/downloads",
		nil, "script.exe", []byte("kwaad"), map[string]string{"sectionId": "1"}, admin))
	if invalidFileRec.Code != http.StatusBadRequest || !strings.Contains(invalidFileRec.Body.String(), "ondersteund document") {
		t.Fatalf("invalid file status=%d body=%q", invalidFileRec.Code, invalidFileRec.Body.String())
	}
	longNameRec := httptest.NewRecorder()
	f.manage.CreateDownload(longNameRec, downloadMultipartRequest(t, "/admin/downloads/koppen/1/downloads",
		map[string]string{"name": strings.Repeat("x", 256)}, "naam.pdf", []byte("pdf"), map[string]string{"sectionId": "1"}, admin))
	if longNameRec.Code != http.StatusBadRequest || !strings.Contains(longNameRec.Body.String(), "maximaal 255") {
		t.Fatalf("long name status=%d body=%q", longNameRec.Code, longNameRec.Body.String())
	}
	if len(f.store.items) != 1 {
		t.Fatalf("invalid uploads should not create downloads, got %d", len(f.store.items))
	}

	// A DB failure after upload removes the newly stored file.
	f.store.createItemErr = errors.New("db kapot")
	failRec := httptest.NewRecorder()
	f.manage.CreateDownload(failRec, downloadMultipartRequest(t, "/admin/downloads/koppen/1/downloads",
		nil, "mislukt.pdf", []byte("pdf"), map[string]string{"sectionId": "1"}, admin))
	if failRec.Code != http.StatusInternalServerError {
		t.Fatalf("DB failure status=%d body=%q", failRec.Code, failRec.Body.String())
	}
	entries, err := os.ReadDir(filepath.Join(f.root, mediafiles.DownloadsDirectory))
	if err != nil {
		t.Fatalf("read downloads dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "mislukt-") {
			t.Fatalf("failed upload left a file behind: %s", entry.Name())
		}
	}
	f.store.createItemErr = nil

	sectionDeleteRec := httptest.NewRecorder()
	f.manage.DeleteSection(sectionDeleteRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen/1/delete", nil, map[string]string{"sectionId": "1"}, admin))
	if sectionDeleteRec.Code != http.StatusSeeOther || sectionDeleteRec.Header().Get("Location") != "/admin/downloads?deleted=1" {
		t.Fatalf("delete section status=%d body=%q", sectionDeleteRec.Code, sectionDeleteRec.Body.String())
	}
	if len(f.store.sections) != 0 || len(f.store.items) != 0 {
		t.Fatalf("section delete should cascade to downloads")
	}
	if _, err := os.Stat(itemPath); !os.IsNotExist(err) {
		t.Fatalf("section delete should remove file, err=%v", err)
	}

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		params  map[string]string
	}{
		{name: "edit section", handler: f.manage.EditSection, params: map[string]string{"sectionId": "99"}},
		{name: "move section", handler: f.manage.MoveSectionUp, params: map[string]string{"sectionId": "99"}},
		{name: "edit download", handler: f.manage.EditDownload, params: map[string]string{"downloadId": "99"}},
		{name: "move download", handler: f.manage.MoveDownloadUp, params: map[string]string{"downloadId": "99"}},
		{name: "invalid download", handler: f.manage.EditDownload, params: map[string]string{"downloadId": "abc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, downloadRequest(http.MethodGet, "/admin/downloads/x", nil, tc.params, admin))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d, want 404", rec.Code)
			}
		})
	}
}
