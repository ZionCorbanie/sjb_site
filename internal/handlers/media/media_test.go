package media

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"html"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type fakeMediaAlbumStore struct {
	albums      map[uint]store.MediaAlbum
	nextID      uint
	listErr     error
	getErr      error
	byDirErr    error
	createErr   error
	updateErr   error
	deleteErr   error
	created     []store.MediaAlbum
	updated     []store.MediaAlbum
	deleted     []uint
	createCalls int
	updateCalls int
	deleteCalls int
}

func newFakeMediaAlbumStore(albums ...store.MediaAlbum) *fakeMediaAlbumStore {
	s := &fakeMediaAlbumStore{albums: map[uint]store.MediaAlbum{}, nextID: 1}
	for _, album := range albums {
		if album.ID == 0 {
			album.ID = s.nextID
		}
		s.albums[album.ID] = album
		if album.ID >= s.nextID {
			s.nextID = album.ID + 1
		}
	}
	return s
}

func (s *fakeMediaAlbumStore) ListAlbums() (*[]store.MediaAlbum, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	albums := make([]store.MediaAlbum, 0, len(s.albums))
	for _, album := range s.albums {
		albums = append(albums, album)
	}
	return &albums, nil
}

func (s *fakeMediaAlbumStore) GetAlbum(id uint) (*store.MediaAlbum, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	album, ok := s.albums[id]
	if !ok {
		return nil, nil
	}
	return &album, nil
}

func (s *fakeMediaAlbumStore) GetAlbumByDirectory(directory string) (*store.MediaAlbum, error) {
	if s.byDirErr != nil {
		return nil, s.byDirErr
	}
	for _, album := range s.albums {
		if album.Directory == directory {
			copied := album
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *fakeMediaAlbumStore) CreateAlbum(album *store.MediaAlbum) error {
	s.createCalls++
	if s.createErr != nil {
		return s.createErr
	}
	if album.ID == 0 {
		album.ID = s.nextID
		s.nextID++
	}
	s.albums[album.ID] = *album
	s.created = append(s.created, *album)
	return nil
}

func (s *fakeMediaAlbumStore) UpdateAlbum(album *store.MediaAlbum) error {
	s.updateCalls++
	if s.updateErr != nil {
		return s.updateErr
	}
	if _, ok := s.albums[album.ID]; !ok {
		return errors.New("not found")
	}
	s.albums[album.ID] = *album
	s.updated = append(s.updated, *album)
	return nil
}

func (s *fakeMediaAlbumStore) DeleteAlbum(id uint) error {
	s.deleteCalls++
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.albums, id)
	s.deleted = append(s.deleted, id)
	return nil
}

type recordingMediaActivityStore struct {
	entries []store.ActivityLog
}

func (s *recordingMediaActivityStore) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}

func (s *recordingMediaActivityStore) GetActivities(store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return &[]store.ActivityLog{}, 0, nil
}

func (s *recordingMediaActivityStore) GetRecentActivities(int) (*[]store.ActivityLog, error) {
	return &[]store.ActivityLog{}, nil
}

type recordingMediaEnqueuer struct {
	directories []string
}

func (e *recordingMediaEnqueuer) Enqueue(directory string) {
	e.directories = append(e.directories, directory)
}

func (e *recordingMediaEnqueuer) has(directory string) bool {
	for _, existing := range e.directories {
		if existing == directory {
			return true
		}
	}
	return false
}

type mediaTestFixture struct {
	root      string
	service   *mediafiles.Service
	albums    *fakeMediaAlbumStore
	reactions *fakeMediaReactionStore
	activity  *recordingMediaActivityStore
	enqueuer  *recordingMediaEnqueuer
	handler   *Handler
	manage    *ManageHandler
}

func newMediaTestFixture(t *testing.T, albums ...store.MediaAlbum) *mediaTestFixture {
	t.Helper()
	mediaRoot := t.TempDir()
	root := filepath.Join(mediaRoot, mediafiles.AlbumsDirectory)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir albums root: %v", err)
	}
	service, err := mediafiles.NewService(mediaRoot)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	albumStore := newFakeMediaAlbumStore(albums...)
	reactions := newFakeMediaReactionStore()
	activity := &recordingMediaActivityStore{}
	enqueuer := &recordingMediaEnqueuer{}
	return &mediaTestFixture{
		root:      root,
		service:   service,
		albums:    albumStore,
		reactions: reactions,
		activity:  activity,
		enqueuer:  enqueuer,
		handler: NewHandler(HandlerParams{
			AlbumStore:    albumStore,
			ReactionStore: reactions,
			Files:         service,
			Processor:     enqueuer,
		}),
		manage: NewManageHandler(ManageHandlerParams{
			AlbumStore:    albumStore,
			ReactionStore: reactions,
			Files:         service,
			ActivityStore: activity,
			Processor:     enqueuer,
		}),
	}
}

func writeMediaFile(t *testing.T, path string, content string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}
}

func mediaRequest(method string, target string, values url.Values, params map[string]string, user *store.User, permissions []string) *http.Request {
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
	if len(permissions) > 0 {
		ctx = context.WithValue(ctx, middleware.PermissionsKey, permissions)
	}
	req = req.WithContext(ctx)
	if len(params) > 0 {
		rctx := chi.NewRouteContext()
		for key, value := range params {
			rctx.URLParams.Add(key, value)
		}
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	}
	return req
}

func TestPhotosListsAlbumsNewestFirstAndHidesUnavailableDirectories(t *testing.T) {
	f := newMediaTestFixture(t,
		store.MediaAlbum{ID: 1, Name: "Oud Album", Directory: "oud", Thumbnail: "oud.jpg", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Published: true},
		store.MediaAlbum{ID: 2, Name: "Nieuw Album", Directory: "nieuw", Thumbnail: "", Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), Published: true},
		store.MediaAlbum{ID: 3, Name: "Ontbrekend Album", Directory: "bestaat-niet", Thumbnail: "", Date: time.Now(), Published: true},
	)
	writeMediaFile(t, filepath.Join(f.root, "oud", "oud.jpg"), "oud", time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "nieuw", "nieuw.png"), "nieuw", time.Date(2025, 3, 15, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "nieuw", "clip.mp4"), "video", time.Date(2025, 2, 1, 12, 0, 0, 0, time.UTC))

	rec := httptest.NewRecorder()
	f.handler.Photos(rec, mediaRequest(http.MethodGet, "/media/fotos", nil, nil, &store.User{ID: 7, UserType: "lid"}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	newIndex := strings.Index(body, "Nieuw Album")
	oldIndex := strings.Index(body, "Oud Album")
	if newIndex < 0 || oldIndex < 0 || newIndex > oldIndex {
		t.Fatalf("albums should render newest first: new=%d old=%d", newIndex, oldIndex)
	}
	if strings.Contains(body, "Ontbrekend Album") {
		t.Fatalf("album with unavailable directory should be hidden")
	}
	for _, want := range []string{
		`href="/media/fotos/2"`,
		`href="/media/fotos/1"`,
		`src="/media/bestand/2/nieuw.png"`,
		`src="/media/bestand/1/oud.jpg"`,
		"flex flex-wrap gap-6",
		"15-03-2025",
		"1 foto, 1 video",
		"Albums beheren",
	} {
		// The manage link is only shown on a second request with permission.
		if want == "Albums beheren" {
			continue
		}
		if !strings.Contains(body, want) {
			t.Fatalf("photos page does not contain %q", want)
		}
	}
	if strings.Contains(body, "/media/beheer") {
		t.Fatalf("regular member should not see album management link")
	}

	manageReq := mediaRequest(http.MethodGet, "/media/fotos", nil, nil,
		&store.User{ID: 7, UserType: "lid"}, []string{store.PermissionMediaAlbumsManage})
	manageRec := httptest.NewRecorder()
	f.handler.Photos(manageRec, manageReq)
	if !strings.Contains(manageRec.Body.String(), "Albums beheren") || !strings.Contains(manageRec.Body.String(), `href="/media/beheer"`) {
		t.Fatalf("permitted member should see album management link")
	}
}

func TestPhotosUsesPlaceholderForAlbumWithoutPhotos(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 4, Name: "Videoalbum", Directory: "video", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "video", "clip.mp4"), "video", time.Now())
	rec := httptest.NewRecorder()
	f.handler.Photos(rec, mediaRequest(http.MethodGet, "/media/fotos", nil, nil, &store.User{ID: 7}, nil))
	body := rec.Body.String()
	if !strings.Contains(body, `src="/static/img/placeholder-group.png"`) || !strings.Contains(body, "Videoalbum") || !strings.Contains(body, "1 video") {
		t.Fatalf("expected video-only album with placeholder thumbnail, got body without expected content")
	}
}

func TestAlbumPageShowsPhotosAndVideosWithInternalFileURLs(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID:        7,
		Name:      "Gala 2025",
		Directory: "gala",
		Thumbnail: "foto.jpg",
		Date:      time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
		Published: true,
	})
	writeMediaFile(t, filepath.Join(f.root, "gala", "foto.jpg"), "foto", time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "gala", "clip.mp4"), "video", time.Date(2025, 6, 2, 12, 0, 0, 0, time.UTC))

	req := mediaRequest(http.MethodGet, "/media/fotos/7", nil, map[string]string{"albumId": "7"}, &store.User{ID: 7}, nil)
	rec := httptest.NewRecorder()
	f.handler.Album(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Gala 2025",
		"1 foto, 1 video",
		`src="/media/bestand/7/foto.jpg"`,
		`hx-get="/media/foto/7/foto.jpg"`,
		`hx-get="/media/foto/7/clip.mp4"`,
		`src="/static/img/placeholder-group.png"`,
		`id="media-viewer"`,
		`href="/media/fotos"`,
		"02-06-2025",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("album page does not contain %q", want)
		}
	}
	if strings.Contains(body, "<source src=") {
		t.Fatalf("album grid should not embed full videos; opening the viewer should load them")
	}
	if strings.Contains(body, `class="truncate px-3 py-2 text-xs text-neutral-500"`) {
		t.Fatalf("album grid should show clean thumbnails without filenames underneath")
	}
	if strings.Contains(body, "Album aanpassen") || strings.Contains(body, `href="/media/beheer/`) {
		t.Fatalf("regular member should not see album edit button")
	}
	if !f.enqueuer.has("gala") {
		t.Fatalf("album without manifest should enqueue background indexing")
	}

	managerRec := httptest.NewRecorder()
	f.handler.Album(managerRec, mediaRequest(http.MethodGet, "/media/fotos/7", nil, map[string]string{"albumId": "7"},
		&store.User{ID: 7, UserType: "lid"}, []string{store.PermissionMediaAlbumsManage}))
	managerBody := managerRec.Body.String()
	if managerRec.Code != http.StatusOK || !strings.Contains(managerBody, `href="/media/beheer/7"`) || !strings.Contains(managerBody, "Album aanpassen") {
		t.Fatalf("album manager should see edit button, status=%d", managerRec.Code)
	}

	photoViewerReq := mediaRequest(http.MethodGet, "/media/foto/x", nil, map[string]string{"albumId": "7", "*": "foto.jpg"}, &store.User{ID: 7}, nil)
	photoViewerRec := httptest.NewRecorder()
	f.handler.Viewer(photoViewerRec, photoViewerReq)
	if photoViewerRec.Code != http.StatusOK {
		t.Fatalf("photo viewer status = %d: %s", photoViewerRec.Code, photoViewerRec.Body.String())
	}
	photoViewerBody := photoViewerRec.Body.String()
	for _, want := range []string{
		`src="/media/bestand/7/foto.jpg"`,
		`<span class="truncate">foto.jpg</span>`,
		"Open origineel",
	} {
		if !strings.Contains(photoViewerBody, want) {
			t.Fatalf("photo viewer does not contain %q", want)
		}
	}

	videoViewerReq := mediaRequest(http.MethodGet, "/media/foto/x", nil, map[string]string{"albumId": "7", "*": "clip.mp4"}, &store.User{ID: 7}, nil)
	videoViewerRec := httptest.NewRecorder()
	f.handler.Viewer(videoViewerRec, videoViewerReq)
	videoViewerBody := videoViewerRec.Body.String()
	for _, want := range []string{"<video", `<source src="/media/bestand/7/clip.mp4">`, `poster="/static/img/placeholder-group.png"`} {
		if !strings.Contains(videoViewerBody, want) {
			t.Fatalf("video viewer does not contain %q", want)
		}
	}

	missingRec := httptest.NewRecorder()
	f.handler.Album(missingRec, mediaRequest(http.MethodGet, "/media/fotos/99", nil, map[string]string{"albumId": "99"}, &store.User{ID: 7}, nil))
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("missing album status = %d, want 404", missingRec.Code)
	}

	badDirRec := httptest.NewRecorder()
	f.handler.Album(badDirRec, mediaRequest(http.MethodGet, "/media/fotos/1", nil, map[string]string{"albumId": "1"}, &store.User{ID: 7}, nil))
	if badDirRec.Code != http.StatusNotFound {
		t.Fatalf("unavailable album directory status = %d, want 404", badDirRec.Code)
	}

	emptyFixture := newMediaTestFixture(t, store.MediaAlbum{ID: 8, Name: "Leeg", Directory: "leeg", Published: true})
	if err := os.MkdirAll(filepath.Join(emptyFixture.root, "leeg"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	emptyRec := httptest.NewRecorder()
	emptyFixture.handler.Album(emptyRec, mediaRequest(http.MethodGet, "/media/fotos/8", nil, map[string]string{"albumId": "8"}, &store.User{ID: 7}, nil))
	if emptyRec.Code != http.StatusOK || !strings.Contains(emptyRec.Body.String(), "Nog geen mediabestanden") {
		t.Fatalf("empty album status=%d body=%q", emptyRec.Code, emptyRec.Body.String())
	}
}

func TestViewerUsesGeneratedPreviewWithoutManifest(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 7, Name: "Gala", Directory: "gala", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "gala", "foto.jpg"), "full", time.Now())
	preview := mediafiles.PreviewName("foto.jpg")
	thumb := mediafiles.ThumbnailName("foto.jpg")
	writeMediaFile(t, filepath.Join(f.root, "gala", mediafiles.ThumbnailsDirectory, preview), "preview", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "gala", mediafiles.ThumbnailsDirectory, thumb), "thumb", time.Now())

	rec := httptest.NewRecorder()
	f.handler.Viewer(rec, mediaRequest(http.MethodGet, "/media/foto/7/x", nil,
		map[string]string{"albumId": "7", "*": "foto.jpg"}, &store.User{ID: 7}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer status=%d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`src="/media/thumbnail/7/` + thumb + `"`,
		`src="/media/thumbnail/7/` + preview + `"`,
		`href="/media/bestand/7/foto.jpg"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("viewer without manifest does not contain %q", want)
		}
	}
	if strings.Contains(body, `src="/media/bestand/7/foto.jpg"`) {
		t.Fatalf("viewer should use existing generated preview instead of full original")
	}
}

func TestMediaFileServesOnlySupportedFilesInsideAlbum(t *testing.T) {
	album := store.MediaAlbum{ID: 5, Name: "Feest", Directory: "feest", Published: true}
	f := newMediaTestFixture(t, album)
	writeMediaFile(t, filepath.Join(f.root, "feest", "foto.jpg"), "jpeg-inhoud", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "video-inhoud", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "feest", "notitie.txt"), "geheim", time.Now())
	outside := filepath.Join(t.TempDir(), "buiten.jpg")
	writeMediaFile(t, outside, "buiten", time.Now())
	if err := os.Symlink(outside, filepath.Join(f.root, "feest", "link.jpg")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	req := mediaRequest(http.MethodGet, "/media/bestand/5/foto.jpg", nil, map[string]string{"albumId": "5", "filename": "foto.jpg"}, &store.User{ID: 7}, nil)
	rec := httptest.NewRecorder()
	f.handler.File(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "jpeg-inhoud" {
		t.Fatalf("file response status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "private") {
		t.Fatalf("Cache-Control = %q, want private", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("Content-Type = %q, want image/jpeg", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}

	// The global HTML middleware sets text/html before file handlers run; media
	// responses must override it so originals open correctly in a new tab.
	htmlWrapped := middleware.TextHTMLMiddleware(http.HandlerFunc(f.handler.File))
	for filename, wantType := range map[string]string{"foto.jpg": "image/jpeg", "clip.mp4": "video/mp4"} {
		wrappedRec := httptest.NewRecorder()
		htmlWrapped.ServeHTTP(wrappedRec, mediaRequest(http.MethodGet, "/media/bestand/5/"+filename, nil,
			map[string]string{"albumId": "5", "filename": filename}, &store.User{ID: 7}, nil))
		if wrappedRec.Code != http.StatusOK {
			t.Fatalf("wrapped file %q status=%d", filename, wrappedRec.Code)
		}
		if got := wrappedRec.Header().Get("Content-Type"); got != wantType {
			t.Fatalf("wrapped file %q Content-Type = %q, want %q", filename, got, wantType)
		}
	}

	for _, tc := range []struct {
		name   string
		album  string
		file   string
		status int
	}{
		{name: "missing album", album: "99", file: "foto.jpg", status: http.StatusNotFound},
		{name: "invalid album id", album: "abc", file: "foto.jpg", status: http.StatusNotFound},
		{name: "unsupported file", album: "5", file: "notitie.txt", status: http.StatusNotFound},
		{name: "missing file", album: "5", file: "bestaat-niet.jpg", status: http.StatusNotFound},
		{name: "path traversal", album: "5", file: "../secret.jpg", status: http.StatusNotFound},
		{name: "symlink file", album: "5", file: "link.jpg", status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.handler.File(rec, mediaRequest(http.MethodGet, "/media/bestand/x", nil, map[string]string{"albumId": tc.album, "filename": tc.file}, &store.User{ID: 7}, nil))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
	if got := mediaFileURL(5, "feest foto.jpg"); got != "/media/bestand/5/feest%20foto.jpg" {
		t.Fatalf("mediaFileURL escaped = %q", got)
	}
}

func TestMediaFileRouteDecodesEscapedFilenames(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 5, Name: "Feest", Directory: "feest", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "feest", "feest foto.jpg"), "jpeg-inhoud", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "feest", "sub", "genest foto.png"), "png-inhoud", time.Now())

	router := chi.NewRouter()
	router.Get("/media/bestand/{albumId}/*", f.handler.File)
	for target, want := range map[string]string{
		"/media/bestand/5/feest%20foto.jpg":      "jpeg-inhoud",
		"/media/bestand/5/sub/genest%20foto.png": "png-inhoud",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Fatalf("encoded filename route %q status=%d body=%q", target, rec.Code, rec.Body.String())
		}
	}

	albumRec := httptest.NewRecorder()
	f.handler.Album(albumRec, mediaRequest(http.MethodGet, "/media/fotos/5", nil, map[string]string{"albumId": "5"}, &store.User{ID: 7}, nil))
	body := albumRec.Body.String()
	for _, want := range []string{
		`src="/media/bestand/5/feest%20foto.jpg"`,
		`src="/media/bestand/5/sub/genest%20foto.png"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("album page should escape nested media filenames in URLs, missing %q", want)
		}
	}
}

func TestMediaIndexPage(t *testing.T) {
	f := newMediaTestFixture(t)
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		target  string
		wants   []string
	}{
		{
			name:    "index",
			handler: f.handler.Index,
			target:  "/media",
			wants:   []string{"Media", "Foto's (en video's)", "Muziek", "Bromtol", `href="/media/fotos"`, `href="/media/muziek"`, `href="/media/bromtol"`, "XpoCie"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := html.UnescapeString(rec.Body.String())
			for _, want := range tc.wants {
				if !strings.Contains(body, want) {
					t.Fatalf("response does not contain %q", want)
				}
			}
		})
	}
}

func TestManageNewSelectsDirectoryAndShowsThumbnailOptions(t *testing.T) {
	f := newMediaTestFixture(t)
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "b.png"), "b", time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "video", time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "gala", "g.jpg"), "g", time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))

	req := mediaRequest(http.MethodGet, "/media/beheer/nieuw", nil, nil, &store.User{ID: 1, UserType: "admin"}, nil)
	rec := httptest.NewRecorder()
	f.manage.New(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Nieuw media-album",
		`name="directory"`,
		`value="feest" selected`,
		`value="gala"`,
		`name="name"`,
		`name="thumbnail"`,
		`value="a.jpg"`,
		`value="b.png"`,
		"Automatisch (willekeurige foto)",
		"Album aanmaken",
		"Leeg laten gebruikt de mapnaam",
	} {
		if want == "Album aanmaken" {
			if !strings.Contains(body, want) {
				t.Fatalf("new album form does not contain %q", want)
			}
			continue
		}
		if !strings.Contains(body, want) {
			t.Fatalf("new album form does not contain %q", want)
		}
	}
	if strings.Contains(body, "clip.mp4") {
		t.Fatalf("video should not be offered as thumbnail")
	}

	galaReq := mediaRequest(http.MethodGet, "/media/beheer/nieuw?directory=gala", nil, nil, &store.User{ID: 1, UserType: "admin"}, nil)
	galaRec := httptest.NewRecorder()
	f.manage.New(galaRec, galaReq)
	if !strings.Contains(galaRec.Body.String(), `value="gala" selected`) || !strings.Contains(galaRec.Body.String(), `value="g.jpg"`) {
		t.Fatalf("directory query should select gala and its photos")
	}
}

func TestManageCreateDefaultsToDirectoryNameAndRandomPhoto(t *testing.T) {
	f := newMediaTestFixture(t)
	latest := time.Date(2025, 2, 20, 12, 0, 0, 0, time.UTC)
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "b.png"), "b", time.Date(2025, 2, 10, 14, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "video", latest)
	writeMediaFile(t, filepath.Join(f.root, "gala", "g.jpg"), "g", time.Date(2025, 4, 1, 12, 0, 0, 0, time.UTC))

	req := mediaRequest(http.MethodPost, "/media/beheer", url.Values{"directory": {"feest"}, "name": {""}, "thumbnail": {""}},
		nil, &store.User{ID: 1, FirstName: "Beheerder", UserType: "admin"}, nil)
	rec := httptest.NewRecorder()
	f.manage.Create(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/media/beheer?saved=1" {
		t.Fatalf("create response status=%d location=%q body=%q", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if len(f.albums.created) != 1 {
		t.Fatalf("created %d albums, want 1", len(f.albums.created))
	}
	album := f.albums.created[0]
	if album.ID == 0 || album.Name != "feest" || album.Directory != "feest" {
		t.Fatalf("unexpected album: %+v", album)
	}
	if album.Thumbnail != "a.jpg" && album.Thumbnail != "b.png" {
		t.Fatalf("expected random image thumbnail, got %q", album.Thumbnail)
	}
	if !album.Date.Equal(latest) {
		t.Fatalf("album date = %v, want newest media date %v", album.Date, latest)
	}
	if len(f.activity.entries) != 1 || f.activity.entries[0].EntityType != "media" || f.activity.entries[0].Action != "created" || !strings.Contains(f.activity.entries[0].Summary, "feest") {
		t.Fatalf("unexpected activity: %+v", f.activity.entries)
	}

	providedReq := mediaRequest(http.MethodPost, "/media/beheer", url.Values{"directory": {"gala"}, "name": {"Galafeest"}, "thumbnail": {"g.jpg"}},
		nil, &store.User{ID: 1, UserType: "admin"}, nil)
	providedRec := httptest.NewRecorder()
	f.manage.Create(providedRec, providedReq)
	if providedRec.Code != http.StatusSeeOther {
		t.Fatalf("provided create status = %d: %s", providedRec.Code, providedRec.Body.String())
	}
	last := f.albums.created[len(f.albums.created)-1]
	if last.Name != "Galafeest" || last.Directory != "gala" || last.Thumbnail != "g.jpg" {
		t.Fatalf("unexpected provided album: %+v", last)
	}

	// Absolute path inside the media root is accepted and normalized.
	writeMediaFile(t, filepath.Join(f.root, "dispuut", "d.jpg"), "d", time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC))
	absReq := mediaRequest(http.MethodPost, "/media/beheer", url.Values{"directory": {filepath.Join(f.root, "dispuut")}, "name": {"Dispuut"}, "thumbnail": {""}},
		nil, &store.User{ID: 1, UserType: "admin"}, nil)
	absRec := httptest.NewRecorder()
	f.manage.Create(absRec, absReq)
	if absRec.Code != http.StatusSeeOther {
		t.Fatalf("absolute directory create status = %d: %s", absRec.Code, absRec.Body.String())
	}
	if f.albums.created[len(f.albums.created)-1].Directory != "dispuut" {
		t.Fatalf("absolute directory should be stored relative to root")
	}
}

func TestManageCreateValidation(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 1, Name: "Bestaand", Directory: "feest"})
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "video", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "gala", "g.jpg"), "g", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "video", "clip.mp4"), "video", time.Now())
	longName := strings.Repeat("x", 256)

	cases := []struct {
		name    string
		fields  url.Values
		wantMsg string
	}{
		{name: "empty directory", fields: url.Values{"directory": {""}}, wantMsg: "geldige map"},
		{name: "traversal directory", fields: url.Values{"directory": {"../buiten"}}, wantMsg: "geldige map"},
		{name: "missing directory", fields: url.Values{"directory": {"bestaat-niet"}}, wantMsg: "bestaat niet of is niet leesbaar"},
		{name: "duplicate directory", fields: url.Values{"directory": {"feest"}, "name": {"Dubbel"}}, wantMsg: "bestaat al een media-album"},
		{name: "invalid thumbnail traversal", fields: url.Values{"directory": {"gala"}, "thumbnail": {"../g.jpg"}}, wantMsg: "geldige foto"},
		{name: "invalid thumbnail video", fields: url.Values{"directory": {"video"}, "thumbnail": {"clip.mp4"}}, wantMsg: "geldige foto"},
		{name: "invalid thumbnail other album", fields: url.Values{"directory": {"gala"}, "thumbnail": {"a.jpg"}}, wantMsg: "geldige foto"},
		{name: "too long name", fields: url.Values{"directory": {"gala"}, "name": {longName}}, wantMsg: "maximaal 255"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := mediaRequest(http.MethodPost, "/media/beheer", tc.fields, nil, &store.User{ID: 1, UserType: "admin"}, nil)
			rec := httptest.NewRecorder()
			f.manage.Create(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Fatalf("status=%d body=%q, want 400 with %q", rec.Code, rec.Body.String(), tc.wantMsg)
			}
		})
	}
	if len(f.albums.created) != 0 || len(f.activity.entries) != 0 {
		t.Fatalf("validation failures must not create album or activity")
	}

	// New page also reports a missing media root and shows no directory form.
	missingService, err := mediafiles.NewService(filepath.Join(t.TempDir(), "bestaat-niet"))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	missingManage := NewManageHandler(ManageHandlerParams{AlbumStore: f.albums, Files: missingService, ActivityStore: f.activity})
	rec := httptest.NewRecorder()
	missingManage.New(rec, mediaRequest(http.MethodGet, "/media/beheer/nieuw", nil, nil, &store.User{ID: 1, UserType: "admin"}, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mediacatalogus is niet gevonden") || !strings.Contains(rec.Body.String(), "geen mappen met foto") {
		t.Fatalf("missing root new page status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestManageListEditUpdateDeleteAndActivity(t *testing.T) {
	f := newMediaTestFixture(t,
		store.MediaAlbum{ID: 1, Name: "Feest", Directory: "feest", Thumbnail: "a.jpg", Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		store.MediaAlbum{ID: 2, Name: "Kapot", Directory: "bestaat-niet", Thumbnail: "weg.jpg", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
	)
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "b.png"), "b", time.Date(2025, 2, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "video", time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC))

	listRec := httptest.NewRecorder()
	f.manage.List(listRec, mediaRequest(http.MethodGet, "/media/beheer?saved=1", nil, nil, &store.User{ID: 1, UserType: "admin"}, nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", listRec.Code, listRec.Body.String())
	}
	listBody := html.UnescapeString(listRec.Body.String())
	for _, want := range []string{
		"Media-albums beheren",
		"Album opgeslagen.",
		"Feest",
		"Kapot",
		`Map: <code>feest</code>`,
		`src="/media/bestand/1/a.jpg"`,
		"2 foto's, 1 video",
		"Map niet beschikbaar",
		`href="/media/beheer/1"`,
		`action="/media/beheer/1/delete"`,
		"Album uploaden (zip)",
		`href="/admin"`,
	} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("manage list does not contain %q", want)
		}
	}

	editReq := mediaRequest(http.MethodGet, "/media/beheer/1", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil)
	editRec := httptest.NewRecorder()
	f.manage.Edit(editRec, editReq)
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit status = %d: %s", editRec.Code, editRec.Body.String())
	}
	editBody := editRec.Body.String()
	for _, want := range []string{
		"Media-album bewerken",
		`value="Feest"`,
		`<code class="mt-1 block break-all text-sm text-neutral-700">feest</code>`,
		`name="thumbnail" value="a.jpg"`,
		"Media in dit album",
		`id="album-files-upload"`,
		`action="/media/beheer/1/bestanden"`,
		`action="/media/beheer/1/thumbnail"`,
		`action="/media/beheer/1/bestanden/hernoemen"`,
		`data-media-rename-form`,
		`action="/media/beheer/1/bestanden/verwijderen"`,
		`name="filename" value="a.jpg"`,
		`name="filename" value="b.png"`,
		`name="filename" value="clip.mp4"`,
		"Album opslaan",
		"Thumbnail",
	} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit page does not contain %q", want)
		}
	}
	if strings.Contains(editBody, `id="album-thumbnail"`) {
		t.Fatalf("edit page should not render a thumbnail dropdown")
	}

	missingEditRec := httptest.NewRecorder()
	f.manage.Edit(missingEditRec, mediaRequest(http.MethodGet, "/media/beheer/99", nil, map[string]string{"albumId": "99"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if missingEditRec.Code != http.StatusNotFound {
		t.Fatalf("missing edit status = %d, want 404", missingEditRec.Code)
	}

	updateReq := mediaRequest(http.MethodPost, "/media/beheer/1", url.Values{"name": {"Nieuwe naam"}, "thumbnail": {"b.png"}},
		map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil)
	updateRec := httptest.NewRecorder()
	f.manage.Update(updateRec, updateReq)
	if updateRec.Code != http.StatusSeeOther || updateRec.Header().Get("Location") != "/media/beheer/1?saved=1" {
		t.Fatalf("update status=%d location=%q body=%q", updateRec.Code, updateRec.Header().Get("Location"), updateRec.Body.String())
	}
	updated := f.albums.albums[1]
	if updated.Name != "Nieuwe naam" || updated.Thumbnail != "b.png" || !updated.Date.Equal(time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected updated album: %+v", updated)
	}

	// Empty name/thumbnail use the folder name and a random photo.
	defaultReq := mediaRequest(http.MethodPost, "/media/beheer/1", url.Values{"name": {""}, "thumbnail": {""}},
		map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil)
	defaultRec := httptest.NewRecorder()
	f.manage.Update(defaultRec, defaultReq)
	if defaultRec.Code != http.StatusSeeOther {
		t.Fatalf("default update status = %d: %s", defaultRec.Code, defaultRec.Body.String())
	}
	updated = f.albums.albums[1]
	if updated.Name != "feest" || (updated.Thumbnail != "a.jpg" && updated.Thumbnail != "b.png") {
		t.Fatalf("default update should use folder name and random image, got %+v", updated)
	}

	invalidUpdateRec := httptest.NewRecorder()
	f.manage.Update(invalidUpdateRec, mediaRequest(http.MethodPost, "/media/beheer/1", url.Values{"name": {"Fout"}, "thumbnail": {"clip.mp4"}},
		map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if invalidUpdateRec.Code != http.StatusBadRequest || !strings.Contains(invalidUpdateRec.Body.String(), "geldige foto") {
		t.Fatalf("invalid update status=%d body=%q", invalidUpdateRec.Code, invalidUpdateRec.Body.String())
	}
	if f.albums.albums[1].Name == "Fout" {
		t.Fatalf("invalid update must not save")
	}

	missingDirUpdateRec := httptest.NewRecorder()
	f.manage.Update(missingDirUpdateRec, mediaRequest(http.MethodPost, "/media/beheer/2", url.Values{"name": {"Nieuw"}},
		map[string]string{"albumId": "2"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if missingDirUpdateRec.Code != http.StatusBadRequest || !strings.Contains(missingDirUpdateRec.Body.String(), "niet beschikbaar") {
		t.Fatalf("missing dir update status=%d body=%q", missingDirUpdateRec.Code, missingDirUpdateRec.Body.String())
	}

	// Deleting only removes the album record, never the NAS files.
	if _, err := os.Stat(filepath.Join(f.root, "feest", "a.jpg")); err != nil {
		t.Fatalf("precondition: media file missing: %v", err)
	}
	deleteRec := httptest.NewRecorder()
	f.manage.Delete(deleteRec, mediaRequest(http.MethodPost, "/media/beheer/1/delete", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/media/beheer?deleted=1" {
		t.Fatalf("delete status=%d location=%q", deleteRec.Code, deleteRec.Header().Get("Location"))
	}
	if _, exists := f.albums.albums[1]; exists || len(f.albums.deleted) != 1 || f.albums.deleted[0] != 1 {
		t.Fatalf("album should be deleted from store")
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", "a.jpg")); err != nil {
		t.Fatalf("deleting album must keep NAS file: %v", err)
	}

	missingDeleteRec := httptest.NewRecorder()
	f.manage.Delete(missingDeleteRec, mediaRequest(http.MethodPost, "/media/beheer/99/delete", nil, map[string]string{"albumId": "99"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if missingDeleteRec.Code != http.StatusNotFound {
		t.Fatalf("missing delete status = %d, want 404", missingDeleteRec.Code)
	}

	if len(f.activity.entries) != 3 {
		t.Fatalf("expected update, default update and delete activity entries, got %+v", f.activity.entries)
	}
	if f.activity.entries[0].EntityType != "media" || f.activity.entries[0].Action != "updated" || f.activity.entries[0].EntityID != 1 || !strings.Contains(f.activity.entries[0].Summary, "Nieuwe naam") {
		t.Fatalf("unexpected update activity: %+v", f.activity.entries[0])
	}
	if f.activity.entries[1].Action != "updated" || !strings.Contains(f.activity.entries[1].Summary, "feest") {
		t.Fatalf("unexpected default update activity: %+v", f.activity.entries[1])
	}
	if f.activity.entries[2].EntityType != "media" || f.activity.entries[2].Action != "deleted" || f.activity.entries[2].EntityID != 1 {
		t.Fatalf("unexpected delete activity: %+v", f.activity.entries[2])
	}
}

func TestManageHandlesStoreErrors(t *testing.T) {
	f := newMediaTestFixture(t)
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Now())
	f.albums.createErr = errors.New("db kapot")

	rec := httptest.NewRecorder()
	f.manage.Create(rec, mediaRequest(http.MethodPost, "/media/beheer", url.Values{"directory": {"feest"}}, nil, &store.User{ID: 1, UserType: "admin"}, nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "kon niet worden opgeslagen") {
		t.Fatalf("create store error status=%d body=%q", rec.Code, rec.Body.String())
	}

	f.albums.updateErr = errors.New("db kapot")
	f.albums.albums[1] = store.MediaAlbum{ID: 1, Name: "Feest", Directory: "feest"}
	updateRec := httptest.NewRecorder()
	f.manage.Update(updateRec, mediaRequest(http.MethodPost, "/media/beheer/1", url.Values{"name": {"Nieuw"}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if updateRec.Code != http.StatusInternalServerError {
		t.Fatalf("update store error status = %d, want 500", updateRec.Code)
	}

	f.albums.deleteErr = errors.New("db kapot")
	deleteRec := httptest.NewRecorder()
	f.manage.Delete(deleteRec, mediaRequest(http.MethodPost, "/media/beheer/1/delete", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1}, nil))
	if deleteRec.Code != http.StatusInternalServerError {
		t.Fatalf("delete store error status = %d, want 500", deleteRec.Code)
	}
}

type mediaZipTestEntry struct {
	name    string
	content string
}

func makeHandlerZip(t *testing.T, entries ...mediaZipTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, entry := range entries {
		part, err := writer.Create(entry.name)
		if err != nil {
			t.Fatalf("zip create %q: %v", entry.name, err)
		}
		if _, err := part.Write([]byte(entry.content)); err != nil {
			t.Fatalf("zip write %q: %v", entry.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

type handlerUploadFile struct {
	name    string
	content string
}

func mediaFilesUploadRequest(t *testing.T, albumID string, files []handlerUploadFile, user *store.User, permissions []string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, file := range files {
		part, err := writer.CreateFormFile("files", file.name)
		if err != nil {
			t.Fatalf("create file field %q: %v", file.name, err)
		}
		if _, err := part.Write([]byte(file.content)); err != nil {
			t.Fatalf("write file field %q: %v", file.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/media/beheer/"+albumID+"/bestanden", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(permissions) > 0 {
		ctx = context.WithValue(ctx, middleware.PermissionsKey, permissions)
	}
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("albumId", albumID)
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	return req.WithContext(ctx)
}

func mediaUploadRequest(t *testing.T, directory, name, filename string, archive []byte, user *store.User, permissions []string, extra ...url.Values) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("directory", directory); err != nil {
		t.Fatalf("write directory: %v", err)
	}
	if err := writer.WriteField("name", name); err != nil {
		t.Fatalf("write name: %v", err)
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
	if archive != nil {
		part, err := writer.CreateFormFile("archive", filename)
		if err != nil {
			t.Fatalf("create archive field: %v", err)
		}
		if _, err := part.Write(archive); err != nil {
			t.Fatalf("write archive: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/media/beheer/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(permissions) > 0 {
		ctx = context.WithValue(ctx, middleware.PermissionsKey, permissions)
	}
	return req.WithContext(ctx)
}

func TestManageUploadFilesAndDeleteFilesInExistingAlbum(t *testing.T) {
	oldDate := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID: 1, Name: "Feest", Directory: "feest", Thumbnail: "cover.jpg", Date: oldDate, Published: true,
	})
	writeMediaFile(t, filepath.Join(f.root, "feest", "cover.jpg"), "cover", time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "oud.jpg"), "oud", time.Date(2025, 1, 2, 12, 0, 0, 0, time.UTC))
	if err := f.service.ProcessAlbumIndex(context.Background(), "feest", handlerTestThumbnailer{}); err != nil {
		t.Fatalf("initial ProcessAlbumIndex: %v", err)
	}

	uploadReq := mediaFilesUploadRequest(t, "1", []handlerUploadFile{
		{name: "extra foto.jpg", content: "extra-foto"},
		{name: "clip.mp4", content: "extra-video"},
	}, &store.User{ID: 1, UserType: "admin"}, nil)
	uploadRec := httptest.NewRecorder()
	f.manage.UploadFiles(uploadRec, uploadReq)
	if uploadRec.Code != http.StatusSeeOther || uploadRec.Header().Get("Location") != "/media/beheer/1?uploaded=2" {
		t.Fatalf("upload files status=%d location=%q body=%q", uploadRec.Code, uploadRec.Header().Get("Location"), uploadRec.Body.String())
	}
	for relative, want := range map[string]string{
		"feest/extra foto.jpg": "extra-foto",
		"feest/clip.mp4":       "extra-video",
	} {
		content, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(relative)))
		if err != nil || string(content) != want {
			t.Fatalf("uploaded file %q = %q err=%v", relative, content, err)
		}
	}
	manifest, err := f.service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("upload should keep the manifest and add new entries: %v", err)
	}
	if len(manifest.Items) != 4 {
		t.Fatalf("manifest items after upload = %d, want 4: %+v", len(manifest.Items), manifest.Items)
	}
	coverItem, ok := manifest.Item("cover.jpg")
	if !ok || coverItem.Thumbnail == "" || coverItem.Preview == "" {
		t.Fatalf("existing manifest item should be preserved after upload: %+v", coverItem)
	}
	newItem, ok := manifest.Item("extra foto.jpg")
	if !ok || newItem.Thumbnail != "" || newItem.Preview != "" || newItem.Size == 0 {
		t.Fatalf("new upload should be added as pending manifest item: %+v", newItem)
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", mediafiles.ThumbnailsDirectory, coverItem.Thumbnail)); err != nil {
		t.Fatalf("existing thumbnail should not be removed by an upload: %v", err)
	}
	if !f.enqueuer.has("feest") {
		t.Fatalf("upload should enqueue background processing for new files")
	}
	if got := f.albums.albums[1]; got.Thumbnail != "cover.jpg" || !got.Date.After(oldDate) {
		t.Fatalf("album metadata not refreshed after upload: %+v", got)
	}
	if len(f.activity.entries) != 1 || f.activity.entries[0].Action != "files_uploaded" || !strings.Contains(f.activity.entries[0].Summary, "2 bestanden") {
		t.Fatalf("unexpected upload activity: %+v", f.activity.entries)
	}

	// Duplicate uploads reject the whole request before writing any new file.
	duplicateRec := httptest.NewRecorder()
	f.manage.UploadFiles(duplicateRec, mediaFilesUploadRequest(t, "1", []handlerUploadFile{
		{name: "nieuw.png", content: "nieuw"},
		{name: "extra foto.jpg", content: "overschrijven"},
	}, &store.User{ID: 1, UserType: "admin"}, nil))
	if duplicateRec.Code != http.StatusBadRequest || !strings.Contains(duplicateRec.Body.String(), "bestaat al") {
		t.Fatalf("duplicate upload status=%d body=%q", duplicateRec.Code, duplicateRec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", "nieuw.png")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("duplicate upload must not write earlier files from the same request")
	}
	content, _ := os.ReadFile(filepath.Join(f.root, "feest", "extra foto.jpg"))
	if string(content) != "extra-foto" {
		t.Fatalf("duplicate upload must not overwrite existing file")
	}

	for _, tc := range []struct {
		name    string
		files   []handlerUploadFile
		wantMsg string
	}{
		{name: "unsupported", files: []handlerUploadFile{{name: "notitie.txt", content: "x"}}, wantMsg: "geen geldige ondersteunde"},
		{name: "path", files: []handlerUploadFile{{name: `sub\foto.jpg`, content: "x"}}, wantMsg: "geen geldige ondersteunde"},
		{name: "duplicate in request", files: []handlerUploadFile{{name: "dubbel.jpg", content: "1"}, {name: "dubbel.jpg", content: "2"}}, wantMsg: "meerdere keren"},
		{name: "no files", files: nil, wantMsg: "minimaal één bestand"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.manage.UploadFiles(rec, mediaFilesUploadRequest(t, "1", tc.files, &store.User{ID: 1, UserType: "admin"}, nil))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Fatalf("status=%d body=%q, want 400 with %q", rec.Code, rec.Body.String(), tc.wantMsg)
			}
		})
	}

	writeMediaFile(t, filepath.Join(f.root, "feest", "sub", "weg.jpg"), "weg", time.Date(2025, 2, 1, 12, 0, 0, 0, time.UTC))
	if err := f.service.ProcessAlbumIndex(context.Background(), "feest", handlerTestThumbnailer{}); err != nil {
		t.Fatalf("ProcessAlbumIndex before delete: %v", err)
	}
	beforeDelete, err := f.service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest before delete: %v", err)
	}
	nestedItem, ok := beforeDelete.Item("sub/weg.jpg")
	if !ok || nestedItem.Thumbnail == "" || nestedItem.Preview == "" {
		t.Fatalf("nested file should be indexed before delete: %+v", nestedItem)
	}
	f.enqueuer.directories = nil
	deleteReq := mediaRequest(http.MethodPost, "/media/beheer/1/bestanden/verwijderen",
		url.Values{"filename": {"sub/weg.jpg"}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil)
	deleteRec := httptest.NewRecorder()
	f.manage.DeleteFile(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/media/beheer/1?file_deleted=1" {
		t.Fatalf("delete file status=%d location=%q body=%q", deleteRec.Code, deleteRec.Header().Get("Location"), deleteRec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", "sub", "weg.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deleted nested file should be removed")
	}
	afterDelete, err := f.service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("delete should update the manifest in place: %v", err)
	}
	if _, ok := afterDelete.Item("sub/weg.jpg"); ok {
		t.Fatalf("deleted file should be removed from manifest")
	}
	if _, ok := afterDelete.Item("cover.jpg"); !ok {
		t.Fatalf("other manifest items should remain after delete")
	}
	for _, rendition := range []string{nestedItem.Thumbnail, nestedItem.Preview} {
		if _, err := os.Stat(filepath.Join(f.root, "feest", mediafiles.ThumbnailsDirectory, rendition)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("deleted file rendition %q should be removed", rendition)
		}
	}
	if f.enqueuer.has("feest") {
		t.Fatalf("delete should not enqueue full album processing")
	}
	lastActivity := f.activity.entries[len(f.activity.entries)-1]
	if lastActivity.Action != "file_deleted" || !strings.Contains(lastActivity.Summary, "sub/weg.jpg") {
		t.Fatalf("unexpected delete activity: %+v", lastActivity)
	}

	// Deleting the cover selects another photo as replacement.
	coverReq := mediaRequest(http.MethodPost, "/media/beheer/1/bestanden/verwijderen",
		url.Values{"filename": {"cover.jpg"}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil)
	coverRec := httptest.NewRecorder()
	f.manage.DeleteFile(coverRec, coverReq)
	if coverRec.Code != http.StatusSeeOther {
		t.Fatalf("delete cover status=%d body=%q", coverRec.Code, coverRec.Body.String())
	}
	updated := f.albums.albums[1]
	if updated.Thumbnail == "" || updated.Thumbnail == "cover.jpg" {
		t.Fatalf("deleting cover should select a new thumbnail, got %q", updated.Thumbnail)
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", updated.Thumbnail)); err != nil {
		t.Fatalf("replacement thumbnail should be an existing photo: %v", err)
	}
	manifestAfterCoverDelete, err := f.service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after cover delete: %v", err)
	}
	if _, ok := manifestAfterCoverDelete.Item("cover.jpg"); ok {
		t.Fatalf("deleted cover should be removed from manifest")
	}
	if f.enqueuer.has("feest") {
		t.Fatalf("cover delete should not enqueue full album processing")
	}

	for _, filename := range []string{"../buiten.jpg", "bestaat-niet.jpg"} {
		rec := httptest.NewRecorder()
		f.manage.DeleteFile(rec, mediaRequest(http.MethodPost, "/media/beheer/1/bestanden/verwijderen",
			url.Values{"filename": {filename}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("delete invalid %q status=%d body=%q", filename, rec.Code, rec.Body.String())
		}
	}

	editRec := httptest.NewRecorder()
	f.manage.Edit(editRec, mediaRequest(http.MethodGet, "/media/beheer/1?uploaded=2", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit status=%d body=%q", editRec.Code, editRec.Body.String())
	}
	editBody := html.UnescapeString(editRec.Body.String())
	for _, want := range []string{
		"2 bestanden geüpload",
		"Media in dit album",
		"Uploaden",
		`action="/media/beheer/1/bestanden"`,
		`id="album-files-upload"`,
		`name="files"`,
		"multiple",
		`data-media-upload-input`,
		`action="/media/beheer/1/thumbnail"`,
		`action="/media/beheer/1/bestanden/hernoemen"`,
		`data-media-rename-form`,
		`action="/media/beheer/1/bestanden/verwijderen"`,
		`name="filename" value="extra foto.jpg"`,
		`name="filename" value="clip.mp4"`,
		"Thumbnail",
		`hx-get="/media/foto/1/extra%20foto.jpg"`,
		`hx-target="#media-viewer"`,
		`id="media-viewer"`,
	} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit page does not contain %q", want)
		}
	}
	if strings.Contains(editBody, `value="cover.jpg"`) {
		t.Fatalf("deleted cover file should no longer be listed in edit page")
	}

	deletedEditRec := httptest.NewRecorder()
	f.manage.Edit(deletedEditRec, mediaRequest(http.MethodGet, "/media/beheer/1?file_deleted=1", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if !strings.Contains(deletedEditRec.Body.String(), "Bestand verwijderd") {
		t.Fatalf("edit page should show file deletion notice")
	}
}

func TestManageEditMediaGridThumbnailFirstSetAndRename(t *testing.T) {
	oldDate := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID: 1, Name: "Feest", Directory: "feest", Thumbnail: "midden.jpg", Date: oldDate, Published: true,
	})
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a-inhoud", time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "midden.jpg"), "midden-inhoud", time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "clip-inhoud", time.Date(2025, 2, 1, 12, 0, 0, 0, time.UTC))

	editReq := mediaRequest(http.MethodGet, "/media/beheer/1", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil)
	editRec := httptest.NewRecorder()
	f.manage.Edit(editRec, editReq)
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit status=%d body=%q", editRec.Code, editRec.Body.String())
	}
	body := html.UnescapeString(editRec.Body.String())
	if strings.Contains(body, `id="album-thumbnail"`) || strings.Contains(body, "Automatisch (willekeurige foto)") {
		t.Fatalf("edit page should not render thumbnail dropdown options")
	}
	uploadIndex := strings.Index(body, `id="album-files-upload"`)
	thumbIndex := strings.Index(body, "Thumbnail</span>")
	middenIndex := strings.Index(body, `title="midden.jpg"`)
	aIndex := strings.Index(body, `title="a.jpg"`)
	clipIndex := strings.Index(body, `title="clip.mp4"`)
	if uploadIndex < 0 || thumbIndex < 0 || middenIndex < 0 || aIndex < 0 || clipIndex < 0 {
		t.Fatalf("media grid elements missing: upload=%d thumb=%d midden=%d a=%d clip=%d", uploadIndex, thumbIndex, middenIndex, aIndex, clipIndex)
	}
	if !(uploadIndex < thumbIndex && thumbIndex < middenIndex && middenIndex < aIndex && middenIndex < clipIndex) {
		t.Fatalf("expected upload tile, then highlighted thumbnail, then other media: upload=%d thumb=%d midden=%d a=%d clip=%d", uploadIndex, thumbIndex, middenIndex, aIndex, clipIndex)
	}
	for _, want := range []string{
		`ring-2 ring-red-200`,
		`title="Huidige thumbnail"`,
		`title="Als thumbnail instellen"`,
		`title="Hernoemen"`,
		`title="Verwijderen"`,
		`icon-[material-symbols-light--star-outline]`,
		`icon-[material-symbols-light--edit-outline]`,
		`icon-[material-symbols-light--delete-outline]`,
		`hx-get="/media/foto/1/midden.jpg"`,
		`hx-get="/media/foto/1/a.jpg"`,
		`hx-target="#media-viewer"`,
		`hx-swap="innerHTML"`,
		`id="media-viewer"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("media card does not contain %q", want)
		}
	}
	if got := strings.Count(body, `title="Als thumbnail instellen"`); got != 2 {
		t.Fatalf("thumbnail action count = %d, want 2 (all except current thumbnail)", got)
	}

	setRec := httptest.NewRecorder()
	f.manage.SetThumbnail(setRec, mediaRequest(http.MethodPost, "/media/beheer/1/thumbnail",
		url.Values{"filename": {"a.jpg"}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if setRec.Code != http.StatusSeeOther || setRec.Header().Get("Location") != "/media/beheer/1?thumbnail=1" {
		t.Fatalf("set thumbnail status=%d location=%q body=%q", setRec.Code, setRec.Header().Get("Location"), setRec.Body.String())
	}
	if f.albums.albums[1].Thumbnail != "a.jpg" {
		t.Fatalf("thumbnail not saved: %+v", f.albums.albums[1])
	}
	if len(f.activity.entries) != 1 || f.activity.entries[0].Action != "thumbnail_updated" || !strings.Contains(f.activity.entries[0].Summary, "a.jpg") {
		t.Fatalf("unexpected thumbnail activity: %+v", f.activity.entries)
	}
	for _, tc := range []struct {
		filename string
		wantMsg  string
	}{
		{filename: "clip.mp4", wantMsg: "geldige foto"},
		{filename: "bestaat-niet.jpg", wantMsg: "geldige foto"},
		{filename: "../buiten.jpg", wantMsg: "geldige foto"},
	} {
		rec := httptest.NewRecorder()
		f.manage.SetThumbnail(rec, mediaRequest(http.MethodPost, "/media/beheer/1/thumbnail",
			url.Values{"filename": {tc.filename}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
			t.Fatalf("set thumbnail %q status=%d body=%q", tc.filename, rec.Code, rec.Body.String())
		}
	}

	// Build a complete manifest so renaming can reuse the existing renditions.
	if err := f.service.ProcessAlbumIndex(context.Background(), "feest", handlerTestThumbnailer{}); err != nil {
		t.Fatalf("ProcessAlbumIndex before rename: %v", err)
	}
	f.enqueuer.directories = nil
	renameRec := httptest.NewRecorder()
	f.manage.RenameFile(renameRec, mediaRequest(http.MethodPost, "/media/beheer/1/bestanden/hernoemen",
		url.Values{"filename": {"a.jpg"}, "new_name": {"cover.jpg"}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if renameRec.Code != http.StatusSeeOther || renameRec.Header().Get("Location") != "/media/beheer/1?renamed=1" {
		t.Fatalf("rename status=%d location=%q body=%q", renameRec.Code, renameRec.Header().Get("Location"), renameRec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", "a.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("old file should be removed after rename")
	}
	content, err := os.ReadFile(filepath.Join(f.root, "feest", "cover.jpg"))
	if err != nil || string(content) != "a-inhoud" {
		t.Fatalf("renamed file content = %q err=%v", content, err)
	}
	if f.albums.albums[1].Thumbnail != "cover.jpg" {
		t.Fatalf("renaming the thumbnail should update album thumbnail, got %q", f.albums.albums[1].Thumbnail)
	}
	lastActivity := f.activity.entries[len(f.activity.entries)-1]
	if lastActivity.Action != "file_renamed" || !strings.Contains(lastActivity.Summary, "a.jpg") || !strings.Contains(lastActivity.Summary, "cover.jpg") {
		t.Fatalf("unexpected rename activity: %+v", lastActivity)
	}
	manifest, err := f.service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("rename should keep the manifest: %v", err)
	}
	if _, ok := manifest.Item("a.jpg"); ok {
		t.Fatalf("old filename should be removed from manifest")
	}
	renamedItem, ok := manifest.Item("cover.jpg")
	if !ok || renamedItem.Thumbnail != mediafiles.ThumbnailName("cover.jpg") || renamedItem.Preview != mediafiles.PreviewName("cover.jpg") {
		t.Fatalf("renamed manifest entry should reference moved renditions: %+v", renamedItem)
	}
	for _, rendition := range []string{renamedItem.Thumbnail, renamedItem.Preview} {
		if _, err := os.Stat(filepath.Join(f.root, "feest", mediafiles.ThumbnailsDirectory, rendition)); err != nil {
			t.Fatalf("renamed rendition %q missing: %v", rendition, err)
		}
	}
	for _, rendition := range []string{mediafiles.ThumbnailName("a.jpg"), mediafiles.PreviewName("a.jpg")} {
		if _, err := os.Stat(filepath.Join(f.root, "feest", mediafiles.ThumbnailsDirectory, rendition)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("old rendition %q should be removed after rename", rendition)
		}
	}
	if f.enqueuer.has("feest") {
		t.Fatalf("rename with complete renditions should not enqueue processing")
	}

	for _, tc := range []struct {
		name     string
		filename string
		newName  string
		wantMsg  string
	}{
		{name: "duplicate", filename: "midden.jpg", newName: "cover.jpg", wantMsg: "bestaat al"},
		{name: "different extension", filename: "midden.jpg", newName: "midden.png", wantMsg: "dezelfde bestandsextensie"},
		{name: "same name", filename: "midden.jpg", newName: "midden.jpg", wantMsg: "andere bestandsnaam"},
		{name: "missing", filename: "bestaat-niet.jpg", newName: "nieuw.jpg", wantMsg: "bestaat niet"},
		{name: "invalid path", filename: "midden.jpg", newName: "../nieuw.jpg", wantMsg: "zonder mappad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.manage.RenameFile(rec, mediaRequest(http.MethodPost, "/media/beheer/1/bestanden/hernoemen",
				url.Values{"filename": {tc.filename}, "new_name": {tc.newName}}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Fatalf("rename %s status=%d body=%q, want 400 with %q", tc.name, rec.Code, rec.Body.String(), tc.wantMsg)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(f.root, "feest", "midden.jpg")); err != nil {
		t.Fatalf("failed renames must preserve existing files: %v", err)
	}

	renamedEditRec := httptest.NewRecorder()
	f.manage.Edit(renamedEditRec, mediaRequest(http.MethodGet, "/media/beheer/1?renamed=1&thumbnail=1", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	renamedBody := html.UnescapeString(renamedEditRec.Body.String())
	for _, want := range []string{
		"Bestand hernoemd",
		"Thumbnail ingesteld",
		`name="thumbnail" value="cover.jpg"`,
		`title="cover.jpg"`,
		`hx-get="/media/foto/1/cover.jpg"`,
		`hx-get="/media/foto/1/midden.jpg"`,
		`id="media-viewer"`,
	} {
		if !strings.Contains(renamedBody, want) {
			t.Fatalf("edit page after rename does not contain %q", want)
		}
	}
	if strings.Contains(renamedBody, `name="filename" value="a.jpg"`) {
		t.Fatalf("old filename should no longer be listed")
	}
	uploadIndex = strings.Index(renamedBody, `id="album-files-upload"`)
	thumbIndex = strings.Index(renamedBody, "Thumbnail</span>")
	coverIndex := strings.Index(renamedBody, `title="cover.jpg"`)
	middenIndex = strings.Index(renamedBody, `title="midden.jpg"`)
	clipIndex = strings.Index(renamedBody, `title="clip.mp4"`)
	if uploadIndex < 0 || thumbIndex < 0 || coverIndex < 0 || middenIndex < 0 || clipIndex < 0 {
		t.Fatalf("renamed media grid elements missing: upload=%d thumb=%d cover=%d midden=%d clip=%d", uploadIndex, thumbIndex, coverIndex, middenIndex, clipIndex)
	}
	if !(uploadIndex < thumbIndex && thumbIndex < coverIndex && coverIndex < middenIndex && coverIndex < clipIndex) {
		t.Fatalf("renamed current thumbnail should be first and highlighted: upload=%d thumb=%d cover=%d midden=%d clip=%d", uploadIndex, thumbIndex, coverIndex, middenIndex, clipIndex)
	}
}

func TestManageRenameAndSetThumbnailRejectMissingAlbum(t *testing.T) {
	f := newMediaTestFixture(t)
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		values  url.Values
		target  string
		albumID string
	}{
		{name: "rename", handler: f.manage.RenameFile, values: url.Values{"filename": {"a.jpg"}, "new_name": {"b.jpg"}}, target: "/media/beheer/99/bestanden/hernoemen", albumID: "99"},
		{name: "thumbnail", handler: f.manage.SetThumbnail, values: url.Values{"filename": {"a.jpg"}}, target: "/media/beheer/99/thumbnail", albumID: "99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, mediaRequest(http.MethodPost, tc.target, tc.values, map[string]string{"albumId": tc.albumID}, &store.User{ID: 1, UserType: "admin"}, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d, want 404", rec.Code)
			}
		})
	}
}

func TestManageUploadFilesRejectsMissingAlbum(t *testing.T) {
	f := newMediaTestFixture(t)
	rec := httptest.NewRecorder()
	f.manage.UploadFiles(rec, mediaFilesUploadRequest(t, "99", []handlerUploadFile{{name: "foto.jpg", content: "x"}}, &store.User{ID: 1, UserType: "admin"}, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing album upload status=%d, want 404", rec.Code)
	}
	deleteRec := httptest.NewRecorder()
	f.manage.DeleteFile(deleteRec, mediaRequest(http.MethodPost, "/media/beheer/99/bestanden/verwijderen",
		url.Values{"filename": {"foto.jpg"}}, map[string]string{"albumId": "99"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if deleteRec.Code != http.StatusNotFound {
		t.Fatalf("missing album delete status=%d, want 404", deleteRec.Code)
	}
}

func TestManageUploadForm(t *testing.T) {
	f := newMediaTestFixture(t)
	rec := httptest.NewRecorder()
	f.manage.UploadForm(rec, mediaRequest(http.MethodGet, "/media/beheer/upload", nil, nil, &store.User{ID: 1, UserType: "admin"}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("upload form status = %d: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		"Media-album uploaden (zip)",
		`action="/media/beheer/upload"`,
		`enctype="multipart/form-data"`,
		`name="archive"`,
		`type="file"`,
		`accept=".zip,application/zip"`,
		`name="directory"`,
		`name="name"`,
		"Album uploaden",
		"Maximaal 2 GB",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("upload form does not contain %q", want)
		}
	}
}

func TestManageUploadZipCreatesDirectoryAndAlbum(t *testing.T) {
	f := newMediaTestFixture(t)
	archive := makeHandlerZip(t,
		mediaZipTestEntry{name: "album/foto.jpg", content: "foto-inhoud"},
		mediaZipTestEntry{name: "album/sub/clip.mp4", content: "video-inhoud"},
		mediaZipTestEntry{name: "album/notitie.txt", content: "tekst"},
	)
	req := mediaUploadRequest(t, "", "", "Zomerfeest 2026.zip", archive, &store.User{ID: 1, FirstName: "Beheerder", UserType: "admin"}, nil)
	rec := httptest.NewRecorder()
	f.manage.Upload(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload status = %d, want 303: %s", rec.Code, rec.Body.String())
	}
	if len(f.albums.created) != 1 {
		t.Fatalf("created %d albums, want 1", len(f.albums.created))
	}
	album := f.albums.created[0]
	if album.ID == 0 || album.Name != "Zomerfeest 2026" || album.Directory != "Zomerfeest 2026" {
		t.Fatalf("unexpected uploaded album: %+v", album)
	}
	if album.Thumbnail != "album/foto.jpg" {
		t.Fatalf("thumbnail = %q, want album/foto.jpg", album.Thumbnail)
	}
	if album.Published {
		t.Fatalf("uploaded album should default to concept")
	}
	if !f.enqueuer.has("Zomerfeest 2026") {
		t.Fatalf("uploaded album should enqueue background thumbnail processing")
	}
	if wantLocation := "/media/beheer/" + strconv.FormatUint(uint64(album.ID), 10) + "?saved=1"; rec.Header().Get("Location") != wantLocation {
		t.Fatalf("Location = %q, want %q", rec.Header().Get("Location"), wantLocation)
	}
	for relative, want := range map[string]string{
		"Zomerfeest 2026/album/foto.jpg":     "foto-inhoud",
		"Zomerfeest 2026/album/sub/clip.mp4": "video-inhoud",
		"Zomerfeest 2026/album/notitie.txt":  "tekst",
	} {
		content, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(relative)))
		if err != nil || string(content) != want {
			t.Fatalf("extracted file %q = %q, %v", relative, content, err)
		}
	}
	fileRec := httptest.NewRecorder()
	f.handler.File(fileRec, mediaRequest(http.MethodGet, "/media/bestand/x", nil,
		map[string]string{"albumId": strconv.FormatUint(uint64(album.ID), 10), "filename": "album/sub/clip.mp4"},
		&store.User{ID: 1, UserType: "admin"}, nil))
	if fileRec.Code != http.StatusOK || fileRec.Body.String() != "video-inhoud" {
		t.Fatalf("uploaded file route status=%d body=%q", fileRec.Code, fileRec.Body.String())
	}
	if len(f.activity.entries) != 1 || f.activity.entries[0].EntityType != "media" || f.activity.entries[0].Action != "uploaded" ||
		!strings.Contains(f.activity.entries[0].Summary, "Zomerfeest 2026") || !strings.Contains(f.activity.entries[0].Summary, "2 mediabestanden") {
		t.Fatalf("unexpected upload activity: %+v", f.activity.entries)
	}

	nestedArchive := makeHandlerZip(t, mediaZipTestEntry{name: "gala.png", content: "gala"})
	nestedReq := mediaUploadRequest(t, "2025/Gala", "Galafeest", "willekeurig.zip", nestedArchive, &store.User{ID: 1, UserType: "admin"}, nil, url.Values{"published": {"1"}})
	nestedRec := httptest.NewRecorder()
	f.manage.Upload(nestedRec, nestedReq)
	if nestedRec.Code != http.StatusSeeOther {
		t.Fatalf("nested upload status = %d: %s", nestedRec.Code, nestedRec.Body.String())
	}
	nestedAlbum := f.albums.created[len(f.albums.created)-1]
	if nestedAlbum.Name != "Galafeest" || nestedAlbum.Directory != "2025/Gala" || nestedAlbum.Thumbnail != "gala.png" || !nestedAlbum.Published {
		t.Fatalf("unexpected nested album: %+v", nestedAlbum)
	}
	if content, err := os.ReadFile(filepath.Join(f.root, "2025", "Gala", "gala.png")); err != nil || string(content) != "gala" {
		t.Fatalf("nested extracted file = %q, %v", content, err)
	}
}

func TestManageUploadValidation(t *testing.T) {
	validArchive := makeHandlerZip(t, mediaZipTestEntry{name: "foto.jpg", content: "foto"})
	cases := []struct {
		name        string
		setup       func(t *testing.T, f *mediaTestFixture)
		directory   string
		albumName   string
		filename    string
		archive     []byte
		wantMessage string
	}{
		{
			name:        "missing file",
			directory:   "feest",
			filename:    "",
			archive:     nil,
			wantMessage: "Kies een zip-bestand",
		},
		{
			name:        "non zip extension",
			directory:   "feest",
			filename:    "foto.jpg",
			archive:     validArchive,
			wantMessage: "Upload een zip-bestand",
		},
		{
			name:        "zip name without valid folder",
			directory:   "",
			filename:    ".zip",
			archive:     validArchive,
			wantMessage: "Vul een mapnaam in",
		},
		{
			name:        "invalid target directory",
			directory:   "../buiten",
			filename:    "album.zip",
			archive:     validArchive,
			wantMessage: "geldige naam voor de nieuwe map",
		},
		{
			name:        "invalid zip",
			directory:   "feest",
			filename:    "album.zip",
			archive:     []byte("geen zip"),
			wantMessage: "geen geldig zip-bestand",
		},
		{
			name:        "zip slip",
			directory:   "feest",
			filename:    "album.zip",
			archive:     makeHandlerZip(t, mediaZipTestEntry{name: "../evil.jpg", content: "evil"}),
			wantMessage: "onveilige bestandsnamen",
		},
		{
			name:        "zip without media",
			directory:   "feest",
			filename:    "album.zip",
			archive:     makeHandlerZip(t, mediaZipTestEntry{name: "notitie.txt", content: "tekst"}),
			wantMessage: "geen ondersteunde foto's of video's",
		},
		{
			name:        "too long album name",
			directory:   "feest",
			albumName:   strings.Repeat("x", 256),
			filename:    "album.zip",
			archive:     validArchive,
			wantMessage: "maximaal 255",
		},
		{
			name: "existing directory",
			setup: func(t *testing.T, f *mediaTestFixture) {
				writeMediaFile(t, filepath.Join(f.root, "feest", "bestaand.jpg"), "bestaand", time.Now())
			},
			directory:   "feest",
			filename:    "album.zip",
			archive:     validArchive,
			wantMessage: "De map bestaat al",
		},
		{
			name: "existing album record",
			setup: func(t *testing.T, f *mediaTestFixture) {
				f.albums.albums[9] = store.MediaAlbum{ID: 9, Name: "Bestaand", Directory: "feest"}
			},
			directory:   "feest",
			filename:    "album.zip",
			archive:     validArchive,
			wantMessage: "bestaat al een media-album",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newMediaTestFixture(t)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			req := mediaUploadRequest(t, tc.directory, tc.albumName, tc.filename, tc.archive, &store.User{ID: 1, UserType: "admin"}, nil)
			rec := httptest.NewRecorder()
			f.manage.Upload(rec, req)
			body := html.UnescapeString(rec.Body.String())
			if rec.Code != http.StatusBadRequest || !strings.Contains(body, tc.wantMessage) {
				t.Fatalf("status=%d body=%q, want 400 with %q", rec.Code, body, tc.wantMessage)
			}
			if len(f.albums.created) != 0 || len(f.activity.entries) != 0 {
				t.Fatalf("failed upload must not create album or activity: %+v %+v", f.albums.created, f.activity.entries)
			}
			if tc.name == "zip slip" {
				if _, err := os.Stat(filepath.Join(filepath.Dir(f.root), "evil.jpg")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("zip slip wrote outside media root")
				}
			}
			if tc.name != "existing directory" {
				if _, err := os.Stat(filepath.Join(f.root, "feest")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("failed upload left target directory behind")
				}
			}
			if tc.name == "existing directory" {
				content, err := os.ReadFile(filepath.Join(f.root, "feest", "bestaand.jpg"))
				if err != nil || string(content) != "bestaand" {
					t.Fatalf("existing directory was modified: %q %v", content, err)
				}
			}
		})
	}
}

type handlerTestThumbnailer struct{}

func (handlerTestThumbnailer) Thumbnail(_ context.Context, sourcePath, outputPath string, _ string) error {
	return os.WriteFile(outputPath, []byte("thumb:"+filepath.Base(sourcePath)), 0o644)
}

func (handlerTestThumbnailer) Preview(_ context.Context, sourcePath, outputPath string, _ string) error {
	return os.WriteFile(outputPath, []byte("preview:"+filepath.Base(sourcePath)), 0o644)
}

func TestManifestAndThumbnailsDriveFastAlbumRenderingAndViewer(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID:        7,
		Name:      "Gala 2025",
		Directory: "gala",
		Thumbnail: "foto.jpg",
		Date:      time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
		Published: true,
	})
	writeMediaFile(t, filepath.Join(f.root, "gala", "foto.jpg"), "volledige-foto", time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "gala", "sub", "clip.mp4"), "volledige-video", time.Date(2025, 6, 2, 12, 0, 0, 0, time.UTC))
	if err := f.service.ProcessAlbumIndex(context.Background(), "gala", handlerTestThumbnailer{}); err != nil {
		t.Fatalf("ProcessAlbumIndex: %v", err)
	}
	photoThumb := mediafiles.ThumbnailName("foto.jpg")
	photoPreview := mediafiles.PreviewName("foto.jpg")
	videoThumb := mediafiles.ThumbnailName("sub/clip.mp4")
	photoThumbURL := "/media/thumbnail/7/" + photoThumb
	photoPreviewURL := "/media/thumbnail/7/" + photoPreview
	videoThumbURL := "/media/thumbnail/7/" + videoThumb

	photosRec := httptest.NewRecorder()
	f.handler.Photos(photosRec, mediaRequest(http.MethodGet, "/media/fotos", nil, nil, &store.User{ID: 7}, nil))
	photosBody := photosRec.Body.String()
	if photosRec.Code != http.StatusOK {
		t.Fatalf("photos status=%d", photosRec.Code)
	}
	if !strings.Contains(photosBody, `src="`+photoThumbURL+`"`) || !strings.Contains(photosBody, "1 foto, 1 video") {
		t.Fatalf("photos page should use manifest thumbnail and counts")
	}
	if strings.Contains(photosBody, "/media/bestand/") {
		t.Fatalf("photos overview should not load full media files")
	}
	if f.enqueuer.has("gala") {
		t.Fatalf("album with valid manifest should not need background rescan")
	}

	albumRec := httptest.NewRecorder()
	f.handler.Album(albumRec, mediaRequest(http.MethodGet, "/media/fotos/7", nil, map[string]string{"albumId": "7"}, &store.User{ID: 7}, nil))
	albumBody := albumRec.Body.String()
	if albumRec.Code != http.StatusOK {
		t.Fatalf("album status=%d", albumRec.Code)
	}
	for _, want := range []string{
		`src="` + photoThumbURL + `"`,
		`src="` + videoThumbURL + `"`,
		`hx-get="/media/foto/7/foto.jpg"`,
		`hx-get="/media/foto/7/sub/clip.mp4"`,
		`id="media-viewer"`,
	} {
		if !strings.Contains(albumBody, want) {
			t.Fatalf("album page does not contain %q", want)
		}
	}
	if strings.Contains(albumBody, "/media/bestand/") {
		t.Fatalf("album grid should only load thumbnails, not full files")
	}

	thumbRec := httptest.NewRecorder()
	f.handler.Thumbnail(thumbRec, mediaRequest(http.MethodGet, "/media/thumbnail/7/x", nil,
		map[string]string{"albumId": "7", "thumbnail": photoThumb}, &store.User{ID: 7}, nil))
	if thumbRec.Code != http.StatusOK || thumbRec.Body.String() != "thumb:foto.jpg" {
		t.Fatalf("thumbnail response status=%d body=%q", thumbRec.Code, thumbRec.Body.String())
	}
	if got := thumbRec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("thumbnail Content-Type = %q, want image/jpeg", got)
	}
	if !strings.Contains(thumbRec.Header().Get("Cache-Control"), "max-age=86400") {
		t.Fatalf("thumbnail should be cacheable privately")
	}

	previewRec := httptest.NewRecorder()
	f.handler.Thumbnail(previewRec, mediaRequest(http.MethodGet, "/media/thumbnail/7/x", nil,
		map[string]string{"albumId": "7", "thumbnail": photoPreview}, &store.User{ID: 7}, nil))
	if previewRec.Code != http.StatusOK || previewRec.Body.String() != "preview:foto.jpg" {
		t.Fatalf("preview response status=%d body=%q", previewRec.Code, previewRec.Body.String())
	}
	if got := previewRec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("preview Content-Type = %q, want image/jpeg", got)
	}

	viewerRec := httptest.NewRecorder()
	f.handler.Viewer(viewerRec, mediaRequest(http.MethodGet, "/media/foto/7/x", nil,
		map[string]string{"albumId": "7", "*": "foto.jpg"}, &store.User{ID: 7}, nil))
	viewerBody := viewerRec.Body.String()
	for _, want := range []string{
		`src="` + photoThumbURL + `"`,
		`src="` + photoPreviewURL + `"`,
		`href="/media/bestand/7/foto.jpg"`,
		`opacity-0`,
		`onload="this.classList.remove('opacity-0')"`,
		`onerror="this.remove()"`,
		`data-media-prev`,
		`data-media-next`,
		`hx-get="/media/foto/7/sub/clip.mp4"`,
		"2 / 2",
		`<span class="truncate">foto.jpg</span>`,
	} {
		if !strings.Contains(viewerBody, want) {
			t.Fatalf("photo viewer does not contain %q", want)
		}
	}
	if strings.Contains(viewerBody, `src="/media/bestand/7/foto.jpg"`) {
		t.Fatalf("photo viewer must load the downscaled preview instead of the full-size original")
	}

	videoViewerRec := httptest.NewRecorder()
	f.handler.Viewer(videoViewerRec, mediaRequest(http.MethodGet, "/media/foto/7/x", nil,
		map[string]string{"albumId": "7", "*": "sub/clip.mp4"}, &store.User{ID: 7}, nil))
	videoViewerBody := videoViewerRec.Body.String()
	for _, want := range []string{`poster="` + videoThumbURL + `"`, `<source src="/media/bestand/7/sub/clip.mp4">`} {
		if !strings.Contains(videoViewerBody, want) {
			t.Fatalf("video viewer does not contain %q", want)
		}
	}

	missingThumbRec := httptest.NewRecorder()
	f.handler.Thumbnail(missingThumbRec, mediaRequest(http.MethodGet, "/media/thumbnail/7/x", nil,
		map[string]string{"albumId": "7", "thumbnail": "bestaat-niet.jpg"}, &store.User{ID: 7}, nil))
	if missingThumbRec.Code != http.StatusNotFound {
		t.Fatalf("missing thumbnail status=%d, want 404", missingThumbRec.Code)
	}
}

func TestViewerNavigationWrapsAndShowsPosition(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 7, Name: "Gala", Directory: "gala", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "gala", "a.jpg"), "a", time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "gala", "b.png"), "b", time.Date(2025, 6, 2, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "gala", "c.mp4"), "c", time.Date(2025, 6, 3, 12, 0, 0, 0, time.UTC))

	prevPattern := regexp.MustCompile(`data-media-prev[^>]*hx-get="([^"]+)"`)
	nextPattern := regexp.MustCompile(`data-media-next[^>]*hx-get="([^"]+)"`)
	cases := []struct {
		filename     string
		wantPrev     string
		wantNext     string
		wantPosition string
	}{
		{filename: "c.mp4", wantPrev: "/media/foto/7/a.jpg", wantNext: "/media/foto/7/b.png", wantPosition: "1 / 3"},
		{filename: "b.png", wantPrev: "/media/foto/7/c.mp4", wantNext: "/media/foto/7/a.jpg", wantPosition: "2 / 3"},
		{filename: "a.jpg", wantPrev: "/media/foto/7/b.png", wantNext: "/media/foto/7/c.mp4", wantPosition: "3 / 3"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		f.handler.Viewer(rec, mediaRequest(http.MethodGet, "/media/foto/7/x", nil,
			map[string]string{"albumId": "7", "*": tc.filename}, &store.User{ID: 7}, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("viewer %q status=%d", tc.filename, rec.Code)
		}
		body := rec.Body.String()
		prev := prevPattern.FindStringSubmatch(body)
		if len(prev) != 2 || prev[1] != tc.wantPrev {
			t.Fatalf("viewer %q prev = %v, want %q", tc.filename, prev, tc.wantPrev)
		}
		next := nextPattern.FindStringSubmatch(body)
		if len(next) != 2 || next[1] != tc.wantNext {
			t.Fatalf("viewer %q next = %v, want %q", tc.filename, next, tc.wantNext)
		}
		if !strings.Contains(body, ">"+tc.wantPosition+"</span>") {
			t.Fatalf("viewer %q does not show position %q", tc.filename, tc.wantPosition)
		}
		if !strings.Contains(body, `data-media-close`) {
			t.Fatalf("viewer %q should expose close control", tc.filename)
		}
	}

	single := newMediaTestFixture(t, store.MediaAlbum{ID: 8, Name: "Solo", Directory: "solo", Published: true})
	writeMediaFile(t, filepath.Join(single.root, "solo", "solo.jpg"), "solo", time.Now())
	singleRec := httptest.NewRecorder()
	single.handler.Viewer(singleRec, mediaRequest(http.MethodGet, "/media/foto/8/x", nil,
		map[string]string{"albumId": "8", "*": "solo.jpg"}, &store.User{ID: 7}, nil))
	singleBody := singleRec.Body.String()
	if strings.Contains(singleBody, "data-media-prev") || strings.Contains(singleBody, "data-media-next") {
		t.Fatalf("single-item album should not render previous/next controls")
	}
	if !strings.Contains(singleBody, ">1 / 1</span>") {
		t.Fatalf("single-item viewer should show 1 / 1")
	}
}

func TestPublicationStatusControlsVisibilityAndToggle(t *testing.T) {
	f := newMediaTestFixture(t,
		store.MediaAlbum{ID: 1, Name: "Gepubliceerd Album", Directory: "pub", Published: true},
		store.MediaAlbum{ID: 2, Name: "Concept Album", Directory: "draft", Published: false},
	)
	writeMediaFile(t, filepath.Join(f.root, "pub", "pub.jpg"), "pub", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "draft", "draft.jpg"), "draft", time.Now())
	writeMediaFile(t, filepath.Join(f.root, "draft", "thumbnails", "thumb.jpg"), "thumb", time.Now())
	member := &store.User{ID: 7, UserType: "lid"}
	managerPerm := []string{store.PermissionMediaAlbumsManage}

	memberPhotos := httptest.NewRecorder()
	f.handler.Photos(memberPhotos, mediaRequest(http.MethodGet, "/media/fotos", nil, nil, member, nil))
	memberPhotosBody := memberPhotos.Body.String()
	if !strings.Contains(memberPhotosBody, "Gepubliceerd Album") || strings.Contains(memberPhotosBody, "Concept Album") {
		t.Fatalf("members should only see published albums")
	}

	managerPhotos := httptest.NewRecorder()
	f.handler.Photos(managerPhotos, mediaRequest(http.MethodGet, "/media/fotos", nil, nil, member, managerPerm))
	managerPhotosBody := managerPhotos.Body.String()
	if !strings.Contains(managerPhotosBody, "Gepubliceerd Album") || !strings.Contains(managerPhotosBody, "Concept Album") || !strings.Contains(managerPhotosBody, "Concept") {
		t.Fatalf("album managers should preview drafts with a concept badge")
	}

	memberDraftRec := httptest.NewRecorder()
	f.handler.Album(memberDraftRec, mediaRequest(http.MethodGet, "/media/fotos/2", nil, map[string]string{"albumId": "2"}, member, nil))
	if memberDraftRec.Code != http.StatusNotFound {
		t.Fatalf("members must not open draft albums, got %d", memberDraftRec.Code)
	}
	managerDraftRec := httptest.NewRecorder()
	f.handler.Album(managerDraftRec, mediaRequest(http.MethodGet, "/media/fotos/2", nil, map[string]string{"albumId": "2"}, member, managerPerm))
	managerDraftBody := managerDraftRec.Body.String()
	if managerDraftRec.Code != http.StatusOK || !strings.Contains(managerDraftBody, "Concept — dit album is nog niet gepubliceerd") {
		t.Fatalf("manager draft album status=%d body=%q", managerDraftRec.Code, managerDraftBody)
	}

	// Draft media itself is also protected.
	memberFileRec := httptest.NewRecorder()
	f.handler.File(memberFileRec, mediaRequest(http.MethodGet, "/media/bestand/2/x", nil,
		map[string]string{"albumId": "2", "filename": "draft.jpg"}, member, nil))
	if memberFileRec.Code != http.StatusNotFound {
		t.Fatalf("member file of draft album status=%d, want 404", memberFileRec.Code)
	}
	managerFileRec := httptest.NewRecorder()
	f.handler.File(managerFileRec, mediaRequest(http.MethodGet, "/media/bestand/2/x", nil,
		map[string]string{"albumId": "2", "filename": "draft.jpg"}, member, managerPerm))
	if managerFileRec.Code != http.StatusOK || managerFileRec.Body.String() != "draft" {
		t.Fatalf("manager file of draft album status=%d body=%q", managerFileRec.Code, managerFileRec.Body.String())
	}
	memberThumbRec := httptest.NewRecorder()
	f.handler.Thumbnail(memberThumbRec, mediaRequest(http.MethodGet, "/media/thumbnail/2/x", nil,
		map[string]string{"albumId": "2", "thumbnail": "thumb.jpg"}, member, nil))
	if memberThumbRec.Code != http.StatusNotFound {
		t.Fatalf("member thumbnail of draft album status=%d, want 404", memberThumbRec.Code)
	}
	managerThumbRec := httptest.NewRecorder()
	f.handler.Thumbnail(managerThumbRec, mediaRequest(http.MethodGet, "/media/thumbnail/2/x", nil,
		map[string]string{"albumId": "2", "thumbnail": "thumb.jpg"}, member, managerPerm))
	if managerThumbRec.Code != http.StatusOK || managerThumbRec.Body.String() != "thumb" {
		t.Fatalf("manager thumbnail of draft album status=%d body=%q", managerThumbRec.Code, managerThumbRec.Body.String())
	}
	memberViewerRec := httptest.NewRecorder()
	f.handler.Viewer(memberViewerRec, mediaRequest(http.MethodGet, "/media/foto/2/x", nil,
		map[string]string{"albumId": "2", "*": "draft.jpg"}, member, nil))
	if memberViewerRec.Code != http.StatusNotFound {
		t.Fatalf("member viewer of draft album status=%d, want 404", memberViewerRec.Code)
	}
	managerViewerRec := httptest.NewRecorder()
	f.handler.Viewer(managerViewerRec, mediaRequest(http.MethodGet, "/media/foto/2/x", nil,
		map[string]string{"albumId": "2", "*": "draft.jpg"}, member, managerPerm))
	if managerViewerRec.Code != http.StatusOK {
		t.Fatalf("manager viewer of draft album status=%d", managerViewerRec.Code)
	}

	f.enqueuer.directories = nil
	toggleReq := mediaRequest(http.MethodPost, "/media/beheer/2/publication",
		url.Values{"published": {"1"}, "return": {"edit"}}, map[string]string{"albumId": "2"},
		&store.User{ID: 1, UserType: "admin"}, nil)
	toggleRec := httptest.NewRecorder()
	f.manage.TogglePublication(toggleRec, toggleReq)
	if toggleRec.Code != http.StatusSeeOther || toggleRec.Header().Get("Location") != "/media/beheer/2?saved=1" {
		t.Fatalf("publish toggle status=%d location=%q", toggleRec.Code, toggleRec.Header().Get("Location"))
	}
	if !f.albums.albums[2].Published {
		t.Fatalf("album should be published after toggle")
	}
	if len(f.activity.entries) != 1 || f.activity.entries[0].Action != "published" || !strings.Contains(f.activity.entries[0].Summary, "gepubliceerd") {
		t.Fatalf("unexpected publish activity: %+v", f.activity.entries)
	}
	if f.enqueuer.has("draft") {
		t.Fatalf("publication toggle should not reprocess media")
	}

	unpublishRec := httptest.NewRecorder()
	f.manage.TogglePublication(unpublishRec, mediaRequest(http.MethodPost, "/media/beheer/2/publication",
		url.Values{"published": {"0"}}, map[string]string{"albumId": "2"},
		&store.User{ID: 1, UserType: "admin"}, nil))
	if unpublishRec.Code != http.StatusSeeOther || unpublishRec.Header().Get("Location") != "/media/beheer?saved=1" {
		t.Fatalf("unpublish toggle status=%d location=%q", unpublishRec.Code, unpublishRec.Header().Get("Location"))
	}
	if f.albums.albums[2].Published || f.activity.entries[1].Action != "unpublished" {
		t.Fatalf("album should be draft after toggle: album=%+v activity=%+v", f.albums.albums[2], f.activity.entries)
	}
	if f.enqueuer.has("draft") {
		t.Fatalf("unpublishing should not reprocess media")
	}
}

func TestManageCreateUpdatePersistPublicationAndEnqueueProcessing(t *testing.T) {
	f := newMediaTestFixture(t)
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Now())

	createRec := httptest.NewRecorder()
	f.manage.Create(createRec, mediaRequest(http.MethodPost, "/media/beheer", url.Values{
		"directory": {"feest"}, "name": {"Feest"}, "thumbnail": {"a.jpg"}, "published": {"1"},
	}, nil, &store.User{ID: 1, UserType: "admin"}, nil))
	if createRec.Code != http.StatusSeeOther {
		t.Fatalf("create status=%d body=%q", createRec.Code, createRec.Body.String())
	}
	album := f.albums.created[0]
	if !album.Published {
		t.Fatalf("create should store published status")
	}
	if !f.enqueuer.has("feest") {
		t.Fatalf("create should enqueue background processing")
	}
	f.enqueuer.directories = nil

	updateRec := httptest.NewRecorder()
	f.manage.Update(updateRec, mediaRequest(http.MethodPost, "/media/beheer/1", url.Values{
		"name": {"Aangepast"}, "thumbnail": {"a.jpg"},
	}, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	if updateRec.Code != http.StatusSeeOther {
		t.Fatalf("update status=%d body=%q", updateRec.Code, updateRec.Body.String())
	}
	if f.albums.albums[1].Published {
		t.Fatalf("update without published checkbox should set concept")
	}
	if f.enqueuer.has("feest") {
		t.Fatalf("metadata-only album update should not reprocess thumbnails")
	}

	editRec := httptest.NewRecorder()
	f.manage.Edit(editRec, mediaRequest(http.MethodGet, "/media/beheer/1", nil, map[string]string{"albumId": "1"}, &store.User{ID: 1, UserType: "admin"}, nil))
	editBody := html.UnescapeString(editRec.Body.String())
	for _, want := range []string{`name="published"`, "Gepubliceerd (zichtbaar voor leden)", `action="/media/beheer/1/publication"`, "Publiceren"} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit page does not contain %q", want)
		}
	}

	f.albums.albums[1] = store.MediaAlbum{ID: 1, Name: "Feest", Directory: "feest", Published: true}
	listRec := httptest.NewRecorder()
	f.manage.List(listRec, mediaRequest(http.MethodGet, "/media/beheer?saved=1", nil, nil, &store.User{ID: 1, UserType: "admin"}, nil))
	listBody := html.UnescapeString(listRec.Body.String())
	for _, want := range []string{"Gepubliceerd", "Naar concept zetten", "Album opgeslagen."} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("manage list does not contain %q", want)
		}
	}
}

func TestManageListAndRouteStatusHelpers(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 5, Name: "Album", Directory: "feest"})
	rec := httptest.NewRecorder()
	f.manage.List(rec, mediaRequest(http.MethodGet, "/media/beheer?deleted=1", nil, nil, &store.User{ID: 7, UserType: "lid"}, []string{store.PermissionMediaAlbumsManage}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Album verwijderd.") || !strings.Contains(rec.Body.String(), `href="/leden"`) {
		t.Fatalf("non-admin permitted member list status=%d body=%q", rec.Code, rec.Body.String())
	}
}
