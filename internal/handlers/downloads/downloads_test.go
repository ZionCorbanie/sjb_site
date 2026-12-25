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
	subsections   map[uint]store.DownloadSubsection
	items         map[uint]store.DownloadItem
	nextSectionID uint
	nextSubID     uint
	nextItemID    uint
	createItemErr error
}

func newFakeDownloadStore() *fakeDownloadStore {
	return &fakeDownloadStore{
		sections:      map[uint]store.DownloadSection{},
		subsections:   map[uint]store.DownloadSubsection{},
		items:         map[uint]store.DownloadItem{},
		nextSectionID: 1,
		nextSubID:     1,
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
	for subID, subsection := range s.subsections {
		if subsection.SectionID == id {
			s.deleteSubsection(subID)
		}
	}
	delete(s.sections, id)
	return nil
}

func (s *fakeDownloadStore) ListDownloadSubsections() (*[]store.DownloadSubsection, error) {
	items := make([]store.DownloadSubsection, 0, len(s.subsections))
	for _, item := range s.subsections {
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

func (s *fakeDownloadStore) GetDownloadSubsection(id uint) (*store.DownloadSubsection, error) {
	item, ok := s.subsections[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (s *fakeDownloadStore) CreateDownloadSubsection(subsection *store.DownloadSubsection) error {
	if subsection.ID == 0 {
		subsection.ID = s.nextSubID
		s.nextSubID++
	}
	s.subsections[subsection.ID] = *subsection
	return nil
}

func (s *fakeDownloadStore) UpdateDownloadSubsection(subsection *store.DownloadSubsection) error {
	if _, ok := s.subsections[subsection.ID]; !ok {
		return errors.New("not found")
	}
	s.subsections[subsection.ID] = *subsection
	return nil
}

func (s *fakeDownloadStore) deleteSubsection(id uint) {
	for itemID, item := range s.items {
		if item.SubsectionID == id {
			delete(s.items, itemID)
		}
	}
	delete(s.subsections, id)
}

func (s *fakeDownloadStore) DeleteDownloadSubsection(id uint) error {
	s.deleteSubsection(id)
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

func (f *downloadTestFixture) addItem(t *testing.T, subsectionID uint, title, description, originalName, content string, position int) store.DownloadItem {
	t.Helper()
	filename, size, err := f.service.SaveDownloadFile(originalName, strings.NewReader(content), mediafiles.MaxDownloadFileBytes)
	if err != nil {
		t.Fatalf("SaveDownloadFile: %v", err)
	}
	item := store.DownloadItem{
		ID:           f.store.nextItemID,
		SubsectionID: subsectionID,
		Title:        title,
		Description:  description,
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

func TestDownloadsPublicPageIsHierarchicalAndFilesAreServedAsAttachments(t *testing.T) {
	f := newDownloadTestFixture(t)
	f.store.sections[1] = store.DownloadSection{ID: 1, Title: "Statuten en reglementen", Description: "Formele documenten", Position: 1}
	f.store.sections[2] = store.DownloadSection{ID: 2, Title: "Handleidingen", Position: 2}
	f.store.subsections[1] = store.DownloadSubsection{ID: 1, SectionID: 1, Title: "Bestuur en vereniging", Position: 1}
	f.store.subsections[2] = store.DownloadSubsection{ID: 2, SectionID: 1, Title: "Privacy", Position: 2}
	f.store.subsections[3] = store.DownloadSubsection{ID: 3, SectionID: 2, Title: "Voor commissies", Position: 1}
	first := f.addItem(t, 1, "Huishoudelijk reglement", "Actuele versie", "Huishoudelijk reglement.pdf", "%PDF-1.4 regels", 1)
	second := f.addItem(t, 2, "Privacyverklaring", "AVG", "Privacyverklaring 2026.pdf", "%PDF-1.4 privacy", 1)
	third := f.addItem(t, 3, "Handleiding bardienst", "", "Bardienst.docx", "docx-inhoud", 1)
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
		"Bestuur en vereniging",
		"Privacy",
		"Handleidingen",
		"Voor commissies",
		"Huishoudelijk reglement",
		"Actuele versie",
		"Privacyverklaring",
		"Handleiding bardienst",
		"PDF",
		"DOCX",
		"Bijgewerkt 04-03-2026",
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
	if strings.Index(body, "Huishoudelijk reglement") > strings.Index(body, "Handleiding bardienst") {
		t.Fatalf("subsections/downloads should follow configured order")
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
		{item: first, wantType: "application/pdf", wantName: "Huishoudelijk reglement.pdf", wantBody: "%PDF-1.4 regels"},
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

func TestDownloadManagementCreatesHierarchyAndReplacesFiles(t *testing.T) {
	f := newDownloadTestFixture(t)
	admin := &store.User{ID: 1, FirstName: "Bestuurder", UserType: "admin"}

	newSectionRec := httptest.NewRecorder()
	f.manage.NewSection(newSectionRec, downloadRequest(http.MethodGet, "/admin/downloads/koppen/nieuw", nil, nil, admin))
	if newSectionRec.Code != http.StatusOK || !strings.Contains(newSectionRec.Body.String(), "Nieuwe downloadkop") {
		t.Fatalf("new section form status=%d body=%q", newSectionRec.Code, newSectionRec.Body.String())
	}

	createSectionRec := httptest.NewRecorder()
	f.manage.CreateSection(createSectionRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {"Statuten en reglementen"}, "description": {"Formele documenten"}, "position": {"1"}}, nil, admin))
	if createSectionRec.Code != http.StatusSeeOther || createSectionRec.Header().Get("Location") != "/admin/downloads?saved=1" {
		t.Fatalf("create section status=%d location=%q body=%q", createSectionRec.Code, createSectionRec.Header().Get("Location"), createSectionRec.Body.String())
	}
	if len(f.store.sections) != 1 || f.store.sections[1].Title != "Statuten en reglementen" || f.store.sections[1].Position != 1 {
		t.Fatalf("unexpected created section: %+v", f.store.sections)
	}

	createSubRec := httptest.NewRecorder()
	f.manage.CreateSubsection(createSubRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen/1/subkoppen",
		url.Values{"title": {"Privacy"}, "position": {"1"}}, map[string]string{"sectionId": "1"}, admin))
	if createSubRec.Code != http.StatusSeeOther {
		t.Fatalf("create subsection status=%d body=%q", createSubRec.Code, createSubRec.Body.String())
	}
	if len(f.store.subsections) != 1 || f.store.subsections[1].SectionID != 1 || f.store.subsections[1].Title != "Privacy" {
		t.Fatalf("unexpected created subsection: %+v", f.store.subsections)
	}

	newDownloadRec := httptest.NewRecorder()
	f.manage.NewDownload(newDownloadRec, downloadRequest(http.MethodGet, "/admin/downloads/subkoppen/1/downloads/nieuw", nil, map[string]string{"subsectionId": "1"}, admin))
	if newDownloadRec.Code != http.StatusOK || !strings.Contains(newDownloadRec.Body.String(), "Document toevoegen") {
		t.Fatalf("new download form status=%d body=%q", newDownloadRec.Code, newDownloadRec.Body.String())
	}

	createDownloadRec := httptest.NewRecorder()
	f.manage.CreateDownload(createDownloadRec, downloadMultipartRequest(t, "/admin/downloads/subkoppen/1/downloads",
		map[string]string{"title": "Privacyverklaring", "description": "AVG", "position": "1"},
		"Privacyverklaring 2026.pdf", []byte("%PDF-1.4 privacy"), map[string]string{"subsectionId": "1"}, admin))
	if createDownloadRec.Code != http.StatusSeeOther || createDownloadRec.Header().Get("Location") != "/admin/downloads?saved=1" {
		t.Fatalf("create download status=%d location=%q body=%q", createDownloadRec.Code, createDownloadRec.Header().Get("Location"), createDownloadRec.Body.String())
	}
	if len(f.store.items) != 1 {
		t.Fatalf("created %d download items, want 1", len(f.store.items))
	}
	created := f.store.items[1]
	if created.SubsectionID != 1 || created.Title != "Privacyverklaring" || created.Description != "AVG" || created.OriginalName != "Privacyverklaring 2026.pdf" || created.Size != int64(len("%PDF-1.4 privacy")) {
		t.Fatalf("unexpected created download: %+v", created)
	}
	if !strings.HasPrefix(created.Filename, "privacyverklaring-2026-") || !strings.HasSuffix(created.Filename, ".pdf") {
		t.Fatalf("unexpected stored filename %q", created.Filename)
	}
	oldPath := filepath.Join(f.root, mediafiles.DownloadsDirectory, created.Filename)
	if content, err := os.ReadFile(oldPath); err != nil || string(content) != "%PDF-1.4 privacy" {
		t.Fatalf("stored download = %q err=%v", content, err)
	}

	indexRec := httptest.NewRecorder()
	f.manage.Index(indexRec, downloadRequest(http.MethodGet, "/admin/downloads?saved=1", nil, nil, admin))
	indexBody := indexRec.Body.String()
	for _, want := range []string{
		"Downloads opgeslagen.",
		"Statuten en reglementen",
		"Privacy",
		"Privacyverklaring",
		`href="/admin/downloads/documenten/1"`,
		`href="/admin/downloads/subkoppen/1/downloads/nieuw"`,
		`href="/leden/downloads/bestand/1"`,
		"Document toevoegen",
		"Nieuwe kop",
	} {
		if !strings.Contains(indexBody, want) {
			t.Fatalf("download admin index does not contain %q", want)
		}
	}

	editRec := httptest.NewRecorder()
	f.manage.EditDownload(editRec, downloadRequest(http.MethodGet, "/admin/downloads/documenten/1", nil, map[string]string{"downloadId": "1"}, admin))
	editBody := editRec.Body.String()
	for _, want := range []string{"Document bewerken", "Privacyverklaring 2026.pdf", "Bekijk huidig bestand", `action="/admin/downloads/documenten/1"`, "Laat leeg om het huidige bestand te behouden"} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit download form does not contain %q", want)
		}
	}

	// Updating metadata without a new file keeps the current file.
	metaRec := httptest.NewRecorder()
	f.manage.UpdateDownload(metaRec, downloadMultipartRequest(t, "/admin/downloads/documenten/1",
		map[string]string{"title": "Privacyverklaring 2026", "description": "Bijgewerkt", "position": "2"},
		"", nil, map[string]string{"downloadId": "1"}, admin))
	if metaRec.Code != http.StatusSeeOther {
		t.Fatalf("metadata update status=%d body=%q", metaRec.Code, metaRec.Body.String())
	}
	updated := f.store.items[1]
	if updated.Title != "Privacyverklaring 2026" || updated.Description != "Bijgewerkt" || updated.Position != 2 || updated.Filename != created.Filename {
		t.Fatalf("metadata update should preserve file: %+v", updated)
	}

	replaceRec := httptest.NewRecorder()
	f.manage.UpdateDownload(replaceRec, downloadMultipartRequest(t, "/admin/downloads/documenten/1",
		map[string]string{"title": "Privacyverklaring 2026", "description": "Nieuwste versie", "position": "2"},
		"Privacyverklaring 2026 definitief.pdf", []byte("%PDF-1.7 nieuw"), map[string]string{"downloadId": "1"}, admin))
	if replaceRec.Code != http.StatusSeeOther {
		t.Fatalf("replace download status=%d body=%q", replaceRec.Code, replaceRec.Body.String())
	}
	replaced := f.store.items[1]
	if replaced.Filename == created.Filename || replaced.OriginalName != "Privacyverklaring 2026 definitief.pdf" || replaced.Size != int64(len("%PDF-1.7 nieuw")) {
		t.Fatalf("file replacement did not update item: %+v", replaced)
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
		map[string]string{"title": "Privacyverklaring 2026", "description": "Nieuwste versie", "position": "2"},
		"script.exe", []byte("kwaad"), map[string]string{"downloadId": "1"}, admin))
	if invalidRec.Code != http.StatusBadRequest || !strings.Contains(invalidRec.Body.String(), "ondersteund document") {
		t.Fatalf("invalid replacement status=%d body=%q", invalidRec.Code, invalidRec.Body.String())
	}
	if f.store.items[1].Filename != replaced.Filename {
		t.Fatalf("invalid replacement must keep existing file")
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
	if len(f.store.items) != 0 {
		t.Fatalf("download should be deleted from store")
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("download file should be deleted, err=%v", err)
	}
}

func TestDownloadManagementValidationAndCascadeCleanup(t *testing.T) {
	f := newDownloadTestFixture(t)
	admin := &store.User{ID: 1, UserType: "admin"}

	badSection := httptest.NewRecorder()
	f.manage.CreateSection(badSection, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {""}, "position": {"abc"}}, nil, admin))
	if badSection.Code != http.StatusBadRequest || !strings.Contains(badSection.Body.String(), "Vul een titel") {
		t.Fatalf("invalid section status=%d body=%q", badSection.Code, badSection.Body.String())
	}
	badPosition := httptest.NewRecorder()
	f.manage.CreateSection(badPosition, downloadRequest(http.MethodPost, "/admin/downloads/koppen",
		url.Values{"title": {"Documenten"}, "position": {"abc"}}, nil, admin))
	if badPosition.Code != http.StatusBadRequest || !strings.Contains(badPosition.Body.String(), "geldige volgorde") {
		t.Fatalf("invalid position status=%d body=%q", badPosition.Code, badPosition.Body.String())
	}

	f.store.sections[1] = store.DownloadSection{ID: 1, Title: "Documenten", Position: 1}
	f.store.subsections[1] = store.DownloadSubsection{ID: 1, SectionID: 1, Title: "Formulieren", Position: 1}
	item := f.addItem(t, 1, "Formulier", "", "Formulier.pdf", "pdf", 1)
	itemPath := filepath.Join(f.root, mediafiles.DownloadsDirectory, item.Filename)

	missingFileRec := httptest.NewRecorder()
	f.manage.CreateDownload(missingFileRec, downloadMultipartRequest(t, "/admin/downloads/subkoppen/1/downloads",
		map[string]string{"title": "Nieuw", "position": "2"}, "", nil, map[string]string{"subsectionId": "1"}, admin))
	if missingFileRec.Code != http.StatusBadRequest || !strings.Contains(missingFileRec.Body.String(), "Kies een document") {
		t.Fatalf("missing file status=%d body=%q", missingFileRec.Code, missingFileRec.Body.String())
	}
	invalidTitleRec := httptest.NewRecorder()
	f.manage.CreateDownload(invalidTitleRec, downloadMultipartRequest(t, "/admin/downloads/subkoppen/1/downloads",
		map[string]string{"title": strings.Repeat("x", 256), "position": "2"}, "test.pdf", []byte("pdf"), map[string]string{"subsectionId": "1"}, admin))
	if invalidTitleRec.Code != http.StatusBadRequest || !strings.Contains(invalidTitleRec.Body.String(), "maximaal 255") {
		t.Fatalf("long title status=%d body=%q", invalidTitleRec.Code, invalidTitleRec.Body.String())
	}

	// A DB failure after upload removes the newly stored file.
	f.store.createItemErr = errors.New("db kapot")
	failRec := httptest.NewRecorder()
	f.manage.CreateDownload(failRec, downloadMultipartRequest(t, "/admin/downloads/subkoppen/1/downloads",
		map[string]string{"title": "Mislukt", "position": "2"}, "mislukt.pdf", []byte("pdf"), map[string]string{"subsectionId": "1"}, admin))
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

	// Deleting a subsection deletes its downloads and files.
	deleteSubRec := httptest.NewRecorder()
	f.manage.DeleteSubsection(deleteSubRec, downloadRequest(http.MethodPost, "/admin/downloads/subkoppen/1/delete", nil, map[string]string{"subsectionId": "1"}, admin))
	if deleteSubRec.Code != http.StatusSeeOther {
		t.Fatalf("delete subsection status=%d body=%q", deleteSubRec.Code, deleteSubRec.Body.String())
	}
	if len(f.store.subsections) != 0 || len(f.store.items) != 0 {
		t.Fatalf("subsection cascade should remove children")
	}
	if _, err := os.Stat(itemPath); !os.IsNotExist(err) {
		t.Fatalf("subsection delete should remove file, err=%v", err)
	}

	// Create another item and delete its parent section.
	item = f.addItem(t, 2, "Document", "", "Document.pdf", "pdf", 1)
	f.store.subsections[2] = store.DownloadSubsection{ID: 2, SectionID: 1, Title: "Sub", Position: 1}
	itemPath = filepath.Join(f.root, mediafiles.DownloadsDirectory, item.Filename)
	sectionDeleteRec := httptest.NewRecorder()
	f.manage.DeleteSection(sectionDeleteRec, downloadRequest(http.MethodPost, "/admin/downloads/koppen/1/delete", nil, map[string]string{"sectionId": "1"}, admin))
	if sectionDeleteRec.Code != http.StatusSeeOther {
		t.Fatalf("delete section status=%d body=%q", sectionDeleteRec.Code, sectionDeleteRec.Body.String())
	}
	if len(f.store.sections) != 0 || len(f.store.subsections) != 0 || len(f.store.items) != 0 {
		t.Fatalf("section delete should cascade")
	}
	if _, err := os.Stat(itemPath); !os.IsNotExist(err) {
		t.Fatalf("section delete should remove file, err=%v", err)
	}

	// Edit/new endpoints return 404 for unknown ids.
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		params  map[string]string
	}{
		{name: "edit section", handler: f.manage.EditSection, params: map[string]string{"sectionId": "99"}},
		{name: "edit subsection", handler: f.manage.EditSubsection, params: map[string]string{"subsectionId": "99"}},
		{name: "edit download", handler: f.manage.EditDownload, params: map[string]string{"downloadId": "99"}},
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
