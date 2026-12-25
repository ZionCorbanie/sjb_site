package media

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type fakeBromtolStore struct {
	bromtols  map[uint]store.Bromtol
	nextID    uint
	listErr   error
	getErr    error
	createErr error
	updateErr error
	deleteErr error
	created   []store.Bromtol
	updated   []store.Bromtol
	deleted   []uint
}

func newFakeBromtolStore(records ...store.Bromtol) *fakeBromtolStore {
	s := &fakeBromtolStore{bromtols: map[uint]store.Bromtol{}, nextID: 1}
	for _, record := range records {
		if record.ID == 0 {
			record.ID = s.nextID
		}
		s.bromtols[record.ID] = record
		if record.ID >= s.nextID {
			s.nextID = record.ID + 1
		}
	}
	return s
}

func (s *fakeBromtolStore) ListBromtols() (*[]store.Bromtol, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	records := make([]store.Bromtol, 0, len(s.bromtols))
	for _, record := range s.bromtols {
		records = append(records, record)
	}
	sort.SliceStable(records, func(i, j int) bool {
		if !records[i].Date.Equal(records[j].Date) {
			return records[i].Date.After(records[j].Date)
		}
		return records[i].ID > records[j].ID
	})
	return &records, nil
}

func (s *fakeBromtolStore) GetBromtol(id uint) (*store.Bromtol, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	record, ok := s.bromtols[id]
	if !ok {
		return nil, nil
	}
	return &record, nil
}

func (s *fakeBromtolStore) CreateBromtol(record *store.Bromtol) error {
	if s.createErr != nil {
		return s.createErr
	}
	if record.ID == 0 {
		record.ID = s.nextID
		s.nextID++
	}
	s.bromtols[record.ID] = *record
	s.created = append(s.created, *record)
	return nil
}

func (s *fakeBromtolStore) UpdateBromtol(record *store.Bromtol) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	if _, ok := s.bromtols[record.ID]; !ok {
		return errors.New("not found")
	}
	s.bromtols[record.ID] = *record
	s.updated = append(s.updated, *record)
	return nil
}

func (s *fakeBromtolStore) DeleteBromtol(id uint) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.bromtols, id)
	s.deleted = append(s.deleted, id)
	return nil
}

type fakeBromtolThumbnailer struct {
	err   error
	calls int
}

func (f *fakeBromtolThumbnailer) Thumbnail(_ context.Context, pdfPath, outputPath string) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	if _, err := os.Stat(pdfPath); err != nil {
		return err
	}
	return os.WriteFile(outputPath, []byte("thumb:"+filepath.Base(pdfPath)), 0o644)
}

type bromtolTestFixture struct {
	root        string
	service     *mediafiles.Service
	store       *fakeBromtolStore
	activity    *recordingMediaActivityStore
	thumbnailer *fakeBromtolThumbnailer
	handler     *BromtolHandler
	manage      *BromtolManageHandler
}

func newBromtolTestFixture(t *testing.T, records ...store.Bromtol) *bromtolTestFixture {
	t.Helper()
	root := t.TempDir()
	service, err := mediafiles.NewService(root)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	recordStore := newFakeBromtolStore(records...)
	activity := &recordingMediaActivityStore{}
	thumbnailer := &fakeBromtolThumbnailer{}
	return &bromtolTestFixture{
		root:        root,
		service:     service,
		store:       recordStore,
		activity:    activity,
		thumbnailer: thumbnailer,
		handler: NewBromtolHandler(BromtolHandlerParams{
			BromtolStore: recordStore,
			Files:        service,
		}),
		manage: NewBromtolManageHandler(BromtolManageHandlerParams{
			BromtolStore:  recordStore,
			Files:         service,
			ActivityStore: activity,
			Thumbnailer:   thumbnailer,
		}),
	}
}

func bromtolTestPDF(content string) []byte {
	return []byte("%PDF-1.4\n" + content + "\n%%EOF\n")
}

func (f *bromtolTestFixture) addStoredBromtol(t *testing.T, record store.Bromtol, pdfContent string) store.Bromtol {
	t.Helper()
	filename, err := f.service.SaveBromtolPDF("De Bromtol.pdf", bytes.NewReader(bromtolTestPDF(pdfContent)), mediafiles.MaxBromtolPDFBytes)
	if err != nil {
		t.Fatalf("SaveBromtolPDF: %v", err)
	}
	thumbnail, err := f.service.GenerateBromtolThumbnail(context.Background(), filename, f.thumbnailer)
	if err != nil {
		t.Fatalf("GenerateBromtolThumbnail: %v", err)
	}
	record.Filename = filename
	record.Thumbnail = thumbnail
	if record.ID == 0 {
		record.ID = f.store.nextID
		f.store.nextID++
	}
	f.store.bromtols[record.ID] = record
	return record
}

func bromtolRequest(method, target string, params map[string]string, user *store.User, permissions []string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(permissions) > 0 {
		ctx = context.WithValue(ctx, middleware.PermissionsKey, permissions)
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

func bromtolMultipartRequest(t *testing.T, target, title, filename string, content []byte, params map[string]string, user *store.User, permissions []string, extra ...url.Values) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("title", title); err != nil {
		t.Fatalf("write title: %v", err)
	}
	for _, values := range extra {
		for key, list := range values {
			for _, value := range list {
				if err := writer.WriteField(key, value); err != nil {
					t.Fatalf("write extra field %s: %v", key, err)
				}
			}
		}
	}
	if filename != "" {
		part, err := writer.CreateFormFile("pdf", filename)
		if err != nil {
			t.Fatalf("create pdf field: %v", err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatalf("write pdf field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, target, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(permissions) > 0 {
		ctx = context.WithValue(ctx, middleware.PermissionsKey, permissions)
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

func (f *bromtolTestFixture) pdfFileCount(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.root, mediafiles.BromtolsDirectory))
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatalf("read bromtols dir: %v", err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".pdf") {
			count++
		}
	}
	return count
}

func TestBromtolPageAndFileServing(t *testing.T) {
	f := newBromtolTestFixture(t)
	older := f.addStoredBromtol(t, store.Bromtol{ID: 1, Title: "De Bromtol 2025", Date: time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)}, "oud")
	newer := f.addStoredBromtol(t, store.Bromtol{ID: 2, Title: "De Bromtol 2026", Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}, "nieuw")
	member := &store.User{ID: 7, UserType: "lid"}

	listRec := httptest.NewRecorder()
	f.handler.List(listRec, bromtolRequest(http.MethodGet, "/media/bromtol", nil, member, nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%q", listRec.Code, listRec.Body.String())
	}
	body := listRec.Body.String()
	for _, want := range []string{
		"Bromtol",
		"De Bromtol 2025",
		"De Bromtol 2026",
		`href="/media/bromtol/2/pdf"`,
		`src="/media/bromtol/2/thumbnail"`,
		`href="/media/bromtol/1/pdf"`,
		`src="/media/bromtol/1/thumbnail"`,
		"01-03-2026",
		"aspect-[210/297]",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("Bromtol page does not contain %q", want)
		}
	}
	if strings.Index(body, "De Bromtol 2026") > strings.Index(body, "De Bromtol 2025") {
		t.Fatalf("Bromtols should be listed newest first")
	}
	if strings.Contains(body, "Bromtols beheren") {
		t.Fatalf("regular member should not see Bromtol management link")
	}

	managerRec := httptest.NewRecorder()
	f.handler.List(managerRec, bromtolRequest(http.MethodGet, "/media/bromtol", nil, member, []string{store.PermissionMediaBromtolsManage}))
	if !strings.Contains(managerRec.Body.String(), "Bromtols beheren") || !strings.Contains(managerRec.Body.String(), `href="/media/bromtol/beheer"`) {
		t.Fatalf("Bromtol manager should see management link")
	}

	pdfRec := httptest.NewRecorder()
	f.handler.PDF(pdfRec, bromtolRequest(http.MethodGet, "/media/bromtol/2/pdf", map[string]string{"bromtolId": "2"}, member, nil))
	if pdfRec.Code != http.StatusOK || !strings.HasPrefix(pdfRec.Body.String(), "%PDF-1.4") {
		t.Fatalf("pdf response status=%d body=%q", pdfRec.Code, pdfRec.Body.String())
	}
	if got := pdfRec.Header().Get("Content-Type"); got != "application/pdf" {
		t.Fatalf("pdf Content-Type = %q", got)
	}
	if got := pdfRec.Header().Get("Content-Disposition"); !strings.Contains(got, "inline") {
		t.Fatalf("pdf Content-Disposition = %q, want inline", got)
	}

	thumbRec := httptest.NewRecorder()
	f.handler.Thumbnail(thumbRec, bromtolRequest(http.MethodGet, "/media/bromtol/2/thumbnail", map[string]string{"bromtolId": "2"}, member, nil))
	if thumbRec.Code != http.StatusOK || thumbRec.Body.String() != "thumb:"+newer.Filename {
		t.Fatalf("thumbnail response status=%d body=%q", thumbRec.Code, thumbRec.Body.String())
	}
	if got := thumbRec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("thumbnail Content-Type = %q", got)
	}

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		params  map[string]string
		target  string
	}{
		{name: "missing pdf record", handler: f.handler.PDF, params: map[string]string{"bromtolId": "99"}, target: "/media/bromtol/99/pdf"},
		{name: "invalid pdf id", handler: f.handler.PDF, params: map[string]string{"bromtolId": "abc"}, target: "/media/bromtol/abc/pdf"},
		{name: "missing thumb record", handler: f.handler.Thumbnail, params: map[string]string{"bromtolId": "99"}, target: "/media/bromtol/99/thumbnail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, bromtolRequest(http.MethodGet, tc.target, tc.params, member, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d, want 404", rec.Code)
			}
		})
	}

	// A record whose PDF disappeared should return 404.
	f.store.bromtols[1] = store.Bromtol{ID: 1, Title: older.Title, Filename: "bestaat-niet.pdf", Date: older.Date}
	missingPDFRec := httptest.NewRecorder()
	f.handler.PDF(missingPDFRec, bromtolRequest(http.MethodGet, "/media/bromtol/1/pdf", map[string]string{"bromtolId": "1"}, member, nil))
	if missingPDFRec.Code != http.StatusNotFound {
		t.Fatalf("missing PDF file status=%d, want 404", missingPDFRec.Code)
	}

	empty := newBromtolTestFixture(t)
	emptyRec := httptest.NewRecorder()
	empty.handler.List(emptyRec, bromtolRequest(http.MethodGet, "/media/bromtol", nil, member, nil))
	if !strings.Contains(emptyRec.Body.String(), "Nog geen Bromtols") {
		t.Fatalf("empty Bromtol page should show empty state")
	}
}

func TestBromtolManageCreateEditReplaceAndDelete(t *testing.T) {
	f := newBromtolTestFixture(t)
	admin := &store.User{ID: 1, FirstName: "Beheerder", UserType: "admin"}

	newRec := httptest.NewRecorder()
	f.manage.New(newRec, bromtolRequest(http.MethodGet, "/media/bromtol/beheer/nieuw", nil, admin, nil))
	if newRec.Code != http.StatusOK {
		t.Fatalf("new form status=%d body=%q", newRec.Code, newRec.Body.String())
	}
	newBody := newRec.Body.String()
	for _, want := range []string{
		"Nieuwe Bromtol uploaden",
		`action="/media/bromtol/beheer"`,
		`enctype="multipart/form-data"`,
		`name="title"`,
		`name="pdf"`,
		"required",
		"Bromtol uploaden",
	} {
		if !strings.Contains(newBody, want) {
			t.Fatalf("new Bromtol form does not contain %q", want)
		}
	}

	createRec := httptest.NewRecorder()
	f.manage.Create(createRec, bromtolMultipartRequest(t, "/media/bromtol/beheer", "De Bromtol 2026", "De Bromtol 2026.pdf", bromtolTestPDF("eerste"), nil, admin, nil))
	if createRec.Code != http.StatusSeeOther || createRec.Header().Get("Location") != "/media/bromtol/beheer?saved=1" {
		t.Fatalf("create status=%d location=%q body=%q", createRec.Code, createRec.Header().Get("Location"), createRec.Body.String())
	}
	if len(f.store.created) != 1 {
		t.Fatalf("created %d records, want 1", len(f.store.created))
	}
	record := f.store.created[0]
	if record.ID == 0 || record.Title != "De Bromtol 2026" || record.Filename == "" || record.Thumbnail == "" || record.Date.IsZero() {
		t.Fatalf("unexpected created Bromtol: %+v", record)
	}
	if !strings.HasPrefix(record.Filename, "de-bromtol-2026-") || !strings.HasSuffix(record.Filename, ".pdf") {
		t.Fatalf("unexpected stored PDF filename %q", record.Filename)
	}
	pdfFile, _, err := f.service.OpenBromtolPDF(record.Filename)
	if err != nil {
		t.Fatalf("created PDF missing: %v", err)
	}
	pdfFile.Close()
	thumbFile, _, err := f.service.OpenBromtolThumbnail(record.Thumbnail)
	if err != nil {
		t.Fatalf("created thumbnail missing: %v", err)
	}
	thumbFile.Close()
	if len(f.activity.entries) != 1 || f.activity.entries[0].Action != "bromtol_created" || !strings.Contains(f.activity.entries[0].Summary, "De Bromtol 2026") {
		t.Fatalf("unexpected create activity: %+v", f.activity.entries)
	}

	listRec := httptest.NewRecorder()
	f.manage.List(listRec, bromtolRequest(http.MethodGet, "/media/bromtol/beheer?saved=1", nil, admin, nil))
	listBody := listRec.Body.String()
	for _, want := range []string{
		"Bromtols beheren",
		"Bromtol opgeslagen.",
		"De Bromtol 2026",
		"Bekijk PDF",
		`href="/media/bromtol/beheer/1"`,
		`action="/media/bromtol/beheer/1/delete"`,
		"Nieuwe Bromtol uploaden",
	} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("Bromtol manage list does not contain %q", want)
		}
	}

	editRec := httptest.NewRecorder()
	f.manage.Edit(editRec, bromtolRequest(http.MethodGet, "/media/bromtol/beheer/1", map[string]string{"bromtolId": "1"}, admin, nil))
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit status=%d body=%q", editRec.Code, editRec.Body.String())
	}
	editBody := editRec.Body.String()
	for _, want := range []string{
		"Bromtol bewerken",
		`value="De Bromtol 2026"`,
		`name="date"`,
		`type="date"`,
		`value="` + record.Date.Format("2006-01-02") + `"`,
		"Uitbrengdatum",
		"Bekijk huidige PDF",
		`src="/media/bromtol/1/thumbnail"`,
		`href="/media/bromtol/1/pdf"`,
		"Laat leeg om de huidige PDF te behouden",
		"Bromtol opslaan",
		"Bromtol verwijderen",
	} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit Bromtol page does not contain %q", want)
		}
	}

	renameRec := httptest.NewRecorder()
	f.manage.Update(renameRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "De Bromtol 2026 nr. 2", "", nil, map[string]string{"bromtolId": "1"}, admin, nil))
	if renameRec.Code != http.StatusSeeOther || renameRec.Header().Get("Location") != "/media/bromtol/beheer/1?saved=1" {
		t.Fatalf("rename status=%d location=%q body=%q", renameRec.Code, renameRec.Header().Get("Location"), renameRec.Body.String())
	}
	renamed := f.store.bromtols[1]
	if renamed.Title != "De Bromtol 2026 nr. 2" || renamed.Filename != record.Filename || renamed.Thumbnail != record.Thumbnail || !renamed.Date.Equal(record.Date) {
		t.Fatalf("title-only update should preserve files and date: %+v", renamed)
	}

	dateRec := httptest.NewRecorder()
	f.manage.Update(dateRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "De Bromtol 2026 nr. 2", "", nil, map[string]string{"bromtolId": "1"}, admin, nil, url.Values{"date": {"2024-09-01"}}))
	if dateRec.Code != http.StatusSeeOther {
		t.Fatalf("date update status=%d body=%q", dateRec.Code, dateRec.Body.String())
	}
	expectedDate, err := time.ParseInLocation("2006-01-02", "2024-09-01", time.Local)
	if err != nil {
		t.Fatalf("parse expected date: %v", err)
	}
	if got := f.store.bromtols[1].Date; !got.Equal(expectedDate) {
		t.Fatalf("release date = %v, want %v", got, expectedDate)
	}
	if got := f.store.bromtols[1]; got.Filename != record.Filename || got.Thumbnail != record.Thumbnail {
		t.Fatalf("date-only update should preserve files: %+v", got)
	}
	dateListRec := httptest.NewRecorder()
	f.manage.List(dateListRec, bromtolRequest(http.MethodGet, "/media/bromtol/beheer", nil, admin, nil))
	if !strings.Contains(dateListRec.Body.String(), "01-09-2024") {
		t.Fatalf("manage list should show updated release date")
	}

	invalidDateRec := httptest.NewRecorder()
	f.manage.Update(invalidDateRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "De Bromtol 2026 nr. 2", "", nil, map[string]string{"bromtolId": "1"}, admin, nil, url.Values{"date": {"2024-13-40"}}))
	if invalidDateRec.Code != http.StatusBadRequest || !strings.Contains(invalidDateRec.Body.String(), "geldige uitbrengdatum") {
		t.Fatalf("invalid date status=%d body=%q", invalidDateRec.Code, invalidDateRec.Body.String())
	}
	if !strings.Contains(invalidDateRec.Body.String(), `value="2024-13-40"`) {
		t.Fatalf("invalid date form should preserve the typed value")
	}
	if got := f.store.bromtols[1].Date; !got.Equal(expectedDate) {
		t.Fatalf("invalid date must not change stored date: %v", got)
	}

	replaceRec := httptest.NewRecorder()
	f.manage.Update(replaceRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "De Bromtol 2026 nr. 2", "vervangen.pdf", bromtolTestPDF("tweede"), map[string]string{"bromtolId": "1"}, admin, nil))
	if replaceRec.Code != http.StatusSeeOther {
		t.Fatalf("replace status=%d body=%q", replaceRec.Code, replaceRec.Body.String())
	}
	replaced := f.store.bromtols[1]
	if replaced.Filename == record.Filename || replaced.Thumbnail == record.Thumbnail {
		t.Fatalf("PDF replacement should create new filename and thumbnail: %+v", replaced)
	}
	if _, _, err := f.service.OpenBromtolPDF(record.Filename); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("old PDF should be deleted after replacement, err=%v", err)
	}
	if _, _, err := f.service.OpenBromtolThumbnail(record.Thumbnail); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("old thumbnail should be deleted after replacement, err=%v", err)
	}
	newFile, _, err := f.service.OpenBromtolPDF(replaced.Filename)
	if err != nil {
		t.Fatalf("replacement PDF missing: %v", err)
	}
	newFile.Close()
	if f.pdfFileCount(t) != 1 {
		t.Fatalf("expected exactly one PDF after replacement, got %d", f.pdfFileCount(t))
	}

	// Invalid replacement must keep the existing PDF and remove any partial file.
	invalidRec := httptest.NewRecorder()
	f.manage.Update(invalidRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "De Bromtol 2026 nr. 2", "kapot.pdf", []byte("geen pdf"), map[string]string{"bromtolId": "1"}, admin, nil))
	if invalidRec.Code != http.StatusBadRequest || !strings.Contains(invalidRec.Body.String(), "geldige PDF") {
		t.Fatalf("invalid replacement status=%d body=%q", invalidRec.Code, invalidRec.Body.String())
	}
	if f.store.bromtols[1].Filename != replaced.Filename || f.pdfFileCount(t) != 1 {
		t.Fatalf("invalid replacement must not change stored PDF")
	}
	emptyTitleRec := httptest.NewRecorder()
	f.manage.Update(emptyTitleRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "  ", "", nil, map[string]string{"bromtolId": "1"}, admin, nil))
	if emptyTitleRec.Code != http.StatusBadRequest || !strings.Contains(emptyTitleRec.Body.String(), "Vul een titel") {
		t.Fatalf("empty title update status=%d body=%q", emptyTitleRec.Code, emptyTitleRec.Body.String())
	}

	deleteRec := httptest.NewRecorder()
	f.manage.Delete(deleteRec, bromtolRequest(http.MethodPost, "/media/bromtol/beheer/1/delete", map[string]string{"bromtolId": "1"}, admin, nil))
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/media/bromtol/beheer?deleted=1" {
		t.Fatalf("delete status=%d location=%q", deleteRec.Code, deleteRec.Header().Get("Location"))
	}
	if _, ok := f.store.bromtols[1]; ok || len(f.store.deleted) != 1 {
		t.Fatalf("record should be deleted from store")
	}
	if f.pdfFileCount(t) != 0 {
		t.Fatalf("PDF file should be deleted with the Bromtol")
	}
	lastActivity := f.activity.entries[len(f.activity.entries)-1]
	if lastActivity.Action != "bromtol_deleted" || !strings.Contains(lastActivity.Summary, "verwijderd") {
		t.Fatalf("unexpected delete activity: %+v", lastActivity)
	}

	deletedListRec := httptest.NewRecorder()
	f.manage.List(deletedListRec, bromtolRequest(http.MethodGet, "/media/bromtol/beheer?deleted=1", nil, admin, nil))
	if !strings.Contains(deletedListRec.Body.String(), "Bromtol verwijderd.") {
		t.Fatalf("manage list should show deleted notice")
	}
}

func TestBromtolManageValidationAndFailureCleanup(t *testing.T) {
	f := newBromtolTestFixture(t)
	admin := &store.User{ID: 1, UserType: "admin"}

	for _, tc := range []struct {
		name     string
		title    string
		filename string
		content  []byte
		wantMsg  string
	}{
		{name: "empty title", title: "", filename: "test.pdf", content: bromtolTestPDF("x"), wantMsg: "Vul een titel"},
		{name: "missing file", title: "De Bromtol", filename: "", content: nil, wantMsg: "Kies een PDF-bestand"},
		{name: "non pdf extension", title: "De Bromtol", filename: "test.txt", content: []byte("%PDF-1.4"), wantMsg: "Upload een PDF-bestand"},
		{name: "invalid pdf", title: "De Bromtol", filename: "test.pdf", content: []byte("geen pdf"), wantMsg: "geldige PDF"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.manage.Create(rec, bromtolMultipartRequest(t, "/media/bromtol/beheer", tc.title, tc.filename, tc.content, nil, admin, nil))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Fatalf("status=%d body=%q, want 400 with %q", rec.Code, rec.Body.String(), tc.wantMsg)
			}
		})
	}
	if len(f.store.created) != 0 || f.pdfFileCount(t) != 0 {
		t.Fatalf("validation failures must not create records or files")
	}

	f.thumbnailer.err = errors.New("renderer kapot")
	renderRec := httptest.NewRecorder()
	f.manage.Create(renderRec, bromtolMultipartRequest(t, "/media/bromtol/beheer", "De Bromtol", "test.pdf", bromtolTestPDF("x"), nil, admin, nil))
	if renderRec.Code != http.StatusBadRequest || !strings.Contains(renderRec.Body.String(), "thumbnail") {
		t.Fatalf("renderer failure status=%d body=%q", renderRec.Code, renderRec.Body.String())
	}
	if len(f.store.created) != 0 || f.pdfFileCount(t) != 0 {
		t.Fatalf("renderer failure must clean up the uploaded PDF")
	}

	f.thumbnailer.err = nil
	f.store.createErr = errors.New("db kapot")
	dbFailRec := httptest.NewRecorder()
	f.manage.Create(dbFailRec, bromtolMultipartRequest(t, "/media/bromtol/beheer", "De Bromtol", "test.pdf", bromtolTestPDF("x"), nil, admin, nil))
	if dbFailRec.Code != http.StatusInternalServerError || !strings.Contains(dbFailRec.Body.String(), "kon niet worden opgeslagen") {
		t.Fatalf("DB failure status=%d body=%q", dbFailRec.Code, dbFailRec.Body.String())
	}
	if len(f.store.created) != 0 || f.pdfFileCount(t) != 0 {
		t.Fatalf("DB failure must clean up PDF and thumbnail")
	}
	f.store.createErr = nil

	createdRec := httptest.NewRecorder()
	f.manage.Create(createdRec, bromtolMultipartRequest(t, "/media/bromtol/beheer", "De Bromtol", "test.pdf", bromtolTestPDF("x"), nil, admin, nil))
	if createdRec.Code != http.StatusSeeOther {
		t.Fatalf("create status=%d", createdRec.Code)
	}
	original := f.store.bromtols[1]
	f.store.updateErr = errors.New("db kapot")
	updateFailRec := httptest.NewRecorder()
	f.manage.Update(updateFailRec, bromtolMultipartRequest(t, "/media/bromtol/beheer/1", "Nieuw", "nieuw.pdf", bromtolTestPDF("nieuw"), map[string]string{"bromtolId": "1"}, admin, nil))
	if updateFailRec.Code != http.StatusInternalServerError {
		t.Fatalf("update DB failure status=%d body=%q", updateFailRec.Code, updateFailRec.Body.String())
	}
	if f.store.bromtols[1].Filename != original.Filename || f.pdfFileCount(t) != 1 {
		t.Fatalf("failed update must preserve original PDF and clean up replacement")
	}

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		target  string
	}{
		{name: "edit", handler: f.manage.Edit, target: "/media/bromtol/beheer/99"},
		{name: "update", handler: f.manage.Update, target: "/media/bromtol/beheer/99"},
		{name: "delete", handler: f.manage.Delete, target: "/media/bromtol/beheer/99/delete"},
	} {
		t.Run("missing id "+tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := bromtolRequest(http.MethodPost, tc.target, map[string]string{"bromtolId": "99"}, admin, nil)
			if tc.name == "edit" {
				req = bromtolRequest(http.MethodGet, tc.target, map[string]string{"bromtolId": "99"}, admin, nil)
			}
			tc.handler(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d, want 404", rec.Code)
			}
		})
	}
}
