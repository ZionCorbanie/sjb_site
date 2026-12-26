package music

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

type fakeMusicStore struct {
	sections       map[uint]store.MusicSection
	tracks         map[uint]store.MusicTrack
	nextSectionID  uint
	nextTrackID    uint
	createTrackErr error
}

func newFakeMusicStore() *fakeMusicStore {
	return &fakeMusicStore{
		sections:      map[uint]store.MusicSection{},
		tracks:        map[uint]store.MusicTrack{},
		nextSectionID: 1,
		nextTrackID:   1,
	}
}

func (s *fakeMusicStore) ListMusicSections() (*[]store.MusicSection, error) {
	items := make([]store.MusicSection, 0, len(s.sections))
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

func (s *fakeMusicStore) GetMusicSection(id uint) (*store.MusicSection, error) {
	item, ok := s.sections[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (s *fakeMusicStore) CreateMusicSection(section *store.MusicSection) error {
	if section.ID == 0 {
		section.ID = s.nextSectionID
		s.nextSectionID++
	}
	s.sections[section.ID] = *section
	return nil
}

func (s *fakeMusicStore) UpdateMusicSection(section *store.MusicSection) error {
	if _, ok := s.sections[section.ID]; !ok {
		return errors.New("not found")
	}
	s.sections[section.ID] = *section
	return nil
}

func (s *fakeMusicStore) DeleteMusicSection(id uint) error {
	for trackID, track := range s.tracks {
		if track.SectionID == id {
			delete(s.tracks, trackID)
		}
	}
	delete(s.sections, id)
	return nil
}

func (s *fakeMusicStore) ListMusicTracks() (*[]store.MusicTrack, error) {
	items := make([]store.MusicTrack, 0, len(s.tracks))
	for _, item := range s.tracks {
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

func (s *fakeMusicStore) GetMusicTrack(id uint) (*store.MusicTrack, error) {
	item, ok := s.tracks[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (s *fakeMusicStore) CreateMusicTrack(track *store.MusicTrack) error {
	if s.createTrackErr != nil {
		return s.createTrackErr
	}
	if track.ID == 0 {
		track.ID = s.nextTrackID
		s.nextTrackID++
	}
	s.tracks[track.ID] = *track
	return nil
}

func (s *fakeMusicStore) UpdateMusicTrack(track *store.MusicTrack) error {
	if _, ok := s.tracks[track.ID]; !ok {
		return errors.New("not found")
	}
	s.tracks[track.ID] = *track
	return nil
}

func (s *fakeMusicStore) DeleteMusicTrack(id uint) error {
	delete(s.tracks, id)
	return nil
}

type recordingMusicActivity struct {
	entries []store.ActivityLog
}

func (s *recordingMusicActivity) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}

func (s *recordingMusicActivity) GetActivities(store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return &[]store.ActivityLog{}, 0, nil
}

func (s *recordingMusicActivity) GetRecentActivities(int) (*[]store.ActivityLog, error) {
	return &[]store.ActivityLog{}, nil
}

type musicTestFixture struct {
	root     string
	service  *mediafiles.Service
	store    *fakeMusicStore
	activity *recordingMusicActivity
	handler  *Handler
	manage   *ManageHandler
}

func newMusicTestFixture(t *testing.T) *musicTestFixture {
	t.Helper()
	root := t.TempDir()
	service, err := mediafiles.NewService(root)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	fakeStore := newFakeMusicStore()
	activity := &recordingMusicActivity{}
	return &musicTestFixture{
		root:     root,
		service:  service,
		store:    fakeStore,
		activity: activity,
		handler: NewHandler(HandlerParams{
			MusicStore: fakeStore,
			Files:      service,
		}),
		manage: NewManageHandler(ManageHandlerParams{
			MusicStore:    fakeStore,
			Files:         service,
			ActivityStore: activity,
		}),
	}
}

func (f *musicTestFixture) addTrack(t *testing.T, sectionID uint, name, originalName, content string, position int) store.MusicTrack {
	t.Helper()
	filename, size, err := f.service.SaveMusicFile(originalName, strings.NewReader(content), mediafiles.MaxMusicFileBytes)
	if err != nil {
		t.Fatalf("SaveMusicFile: %v", err)
	}
	track := store.MusicTrack{
		ID:           f.store.nextTrackID,
		SectionID:    sectionID,
		Name:         name,
		Filename:     filename,
		OriginalName: originalName,
		Size:         size,
		Position:     position,
		UpdatedAt:    time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC),
	}
	f.store.nextTrackID++
	f.store.tracks[track.ID] = track
	return track
}

func musicRequest(method, target string, values url.Values, params map[string]string, user *store.User) *http.Request {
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

func musicMultipartRequest(t *testing.T, target string, fields map[string]string, filename string, content []byte, params map[string]string, user *store.User) *http.Request {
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

func TestMusicPublicPageListsSectionsAndServesSeekableAudio(t *testing.T) {
	f := newMusicTestFixture(t)
	f.store.sections[1] = store.MusicSection{ID: 1, Title: "Borrelnummers", Description: "Lekker meezingen", Position: 1}
	f.store.sections[2] = store.MusicSection{ID: 2, Title: "Live-opnames", Position: 2}
	f.store.sections[3] = store.MusicSection{ID: 3, Title: "Leeg", Position: 3}
	first := f.addTrack(t, 1, "Mooi Liedje", "mooi-liedje.mp3", "mp3-content", 1)
	second := f.addTrack(t, 1, "", "live-opname.flac", "flac-content", 2)
	third := f.addTrack(t, 2, "Intro", "intro.wav", "wav-content", 1)
	member := &store.User{ID: 7, UserType: "lid"}

	rec := httptest.NewRecorder()
	f.handler.Index(rec, musicRequest(http.MethodGet, "/media/muziek", nil, nil, member))
	if rec.Code != http.StatusOK {
		t.Fatalf("music page status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Borrelnummers",
		"Lekker meezingen",
		"Live-opnames",
		"Nog geen muziek in deze kop.",
		"Mooi Liedje",
		"live-opname.flac",
		"Intro",
		"MP3",
		"FLAC",
		"WAV",
		"04-03-2026",
		`data-music-album`,
		`data-album-title="Borrelnummers"`,
		`data-play-album`,
		"Album afspelen",
		`data-music-track`,
		`data-track-id="1"`,
		`data-track-name="Mooi Liedje"`,
		`data-track-url="/media/muziek/bestand/1"`,
		`href="/media/muziek/bestand/1/download"`,
		`material-symbols-light--download-outline`,
		`data-track-album="Borrelnummers"`,
		`data-track-kind="MP3"`,
		`data-play-track`,
		`id="music-player-audio"`,
		`id="music-player-bar"`,
		`preload="metadata"`,
		`data-player-toggle`,
		`data-player-icon-play`,
		`data-player-icon-pause`,
		`material-symbols-light--play-arrow-rounded`,
		`material-symbols-light--pause-rounded`,
		`material-symbols-light--skip-previous-rounded`,
		`material-symbols-light--skip-next-rounded`,
		`material-symbols-light--close-rounded`,
		`data-player-prev`,
		`data-player-next`,
		`data-player-seek`,
		`data-player-current`,
		`data-player-duration`,
		`data-player-close`,
		`/static/script/music.js`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("music page does not contain %q", want)
		}
	}
	if strings.Count(body, "<audio") != 1 || strings.Contains(body, "<audio controls") {
		t.Fatalf("music page should have one shared audio element instead of a player per track")
	}
	if strings.Contains(body, "Muziek beheren") {
		t.Fatalf("regular member should not see music management link")
	}
	if strings.Index(body, "Mooi Liedje") > strings.Index(body, "live-opname.flac") || strings.Index(body, "Borrelnummers") > strings.Index(body, "Live-opnames") {
		t.Fatalf("music page should follow configured order")
	}

	adminRec := httptest.NewRecorder()
	f.handler.Index(adminRec, musicRequest(http.MethodGet, "/media/muziek", nil, nil, &store.User{ID: 1, UserType: "admin"}))
	if !strings.Contains(adminRec.Body.String(), "Muziek beheren") || !strings.Contains(adminRec.Body.String(), `href="/admin/muziek"`) {
		t.Fatalf("admin should see music management link")
	}

	docRec := httptest.NewRecorder()
	f.handler.File(docRec, musicRequest(http.MethodGet, "/media/muziek/bestand/1", nil, map[string]string{"trackId": strconv.FormatUint(uint64(first.ID), 10)}, member))
	if docRec.Code != http.StatusOK || docRec.Body.String() != "mp3-content" {
		t.Fatalf("audio file status=%d body=%q", docRec.Code, docRec.Body.String())
	}
	if got := docRec.Header().Get("Content-Type"); got != "audio/mpeg" {
		t.Fatalf("Content-Type = %q, want audio/mpeg", got)
	}
	if got := docRec.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
	if got := docRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := docRec.Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("inline audio response should not force a download, got Content-Disposition %q", got)
	}

	downloadRec := httptest.NewRecorder()
	f.handler.Download(downloadRec, musicRequest(http.MethodGet, "/media/muziek/bestand/1/download", nil, map[string]string{"trackId": "1"}, member))
	if downloadRec.Code != http.StatusOK || downloadRec.Body.String() != "mp3-content" {
		t.Fatalf("music download status=%d body=%q", downloadRec.Code, downloadRec.Body.String())
	}
	if got := downloadRec.Header().Get("Content-Type"); got != "audio/mpeg" {
		t.Fatalf("download Content-Type = %q, want audio/mpeg", got)
	}
	if got := downloadRec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment;") || !strings.Contains(got, "mooi-liedje.mp3") {
		t.Fatalf("download Content-Disposition = %q, want attachment with filename", got)
	}
	if got := downloadRec.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("download Cache-Control = %q, want no-cache", got)
	}

	rangeReq := musicRequest(http.MethodGet, "/media/muziek/bestand/1", nil, map[string]string{"trackId": "1"}, member)
	rangeReq.Header.Set("Range", "bytes=0-3")
	rangeRec := httptest.NewRecorder()
	f.handler.File(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent || rangeRec.Body.String() != "mp3-" || !strings.HasPrefix(rangeRec.Header().Get("Content-Range"), "bytes 0-3/") {
		t.Fatalf("range request status=%d body=%q content-range=%q", rangeRec.Code, rangeRec.Body.String(), rangeRec.Header().Get("Content-Range"))
	}

	for _, tc := range []struct {
		track    store.MusicTrack
		wantType string
		wantBody string
	}{
		{track: second, wantType: "audio/flac", wantBody: "flac-content"},
		{track: third, wantType: "audio/wav", wantBody: "wav-content"},
	} {
		fileRec := httptest.NewRecorder()
		f.handler.File(fileRec, musicRequest(http.MethodGet, "/media/muziek/bestand/x", nil, map[string]string{"trackId": strconv.FormatUint(uint64(tc.track.ID), 10)}, member))
		if fileRec.Code != http.StatusOK || fileRec.Body.String() != tc.wantBody {
			t.Fatalf("track %d status=%d body=%q", tc.track.ID, fileRec.Code, fileRec.Body.String())
		}
		if got := fileRec.Header().Get("Content-Type"); got != tc.wantType {
			t.Fatalf("track %d Content-Type = %q, want %q", tc.track.ID, got, tc.wantType)
		}
	}

	for _, tc := range []struct {
		id string
	}{
		{id: "99"},
		{id: "abc"},
	} {
		miss := httptest.NewRecorder()
		f.handler.File(miss, musicRequest(http.MethodGet, "/media/muziek/bestand/x", nil, map[string]string{"trackId": tc.id}, member))
		if miss.Code != http.StatusNotFound {
			t.Fatalf("file id %q status=%d, want 404", tc.id, miss.Code)
		}
	}

	empty := newMusicTestFixture(t)
	emptyRec := httptest.NewRecorder()
	empty.handler.Index(emptyRec, musicRequest(http.MethodGet, "/media/muziek", nil, nil, member))
	if !strings.Contains(emptyRec.Body.String(), "Nog geen muziek") {
		t.Fatalf("empty music page should show empty state")
	}
}

func TestMusicManagementCreatesSectionsTracksAndReplacesAudio(t *testing.T) {
	f := newMusicTestFixture(t)
	admin := &store.User{ID: 1, FirstName: "Bestuurder", UserType: "admin"}

	newSectionRec := httptest.NewRecorder()
	f.manage.NewSection(newSectionRec, musicRequest(http.MethodGet, "/admin/muziek/koppen/nieuw", nil, nil, admin))
	if newSectionRec.Code != http.StatusOK || !strings.Contains(newSectionRec.Body.String(), "Nieuwe muziekkop") {
		t.Fatalf("new section form status=%d body=%q", newSectionRec.Code, newSectionRec.Body.String())
	}
	if strings.Contains(newSectionRec.Body.String(), `name="position"`) {
		t.Fatalf("new section form should not have a position field")
	}
	createSectionRec := httptest.NewRecorder()
	f.manage.CreateSection(createSectionRec, musicRequest(http.MethodPost, "/admin/muziek/koppen",
		url.Values{"title": {"Borrelnummers"}, "description": {"Lekker meezingen"}}, nil, admin))
	if createSectionRec.Code != http.StatusSeeOther || createSectionRec.Header().Get("Location") != "/admin/muziek?saved=1" {
		t.Fatalf("create section status=%d location=%q body=%q", createSectionRec.Code, createSectionRec.Header().Get("Location"), createSectionRec.Body.String())
	}
	if len(f.store.sections) != 1 || f.store.sections[1].Title != "Borrelnummers" || f.store.sections[1].Position != 1 {
		t.Fatalf("unexpected created section: %+v", f.store.sections)
	}
	createSecondRec := httptest.NewRecorder()
	f.manage.CreateSection(createSecondRec, musicRequest(http.MethodPost, "/admin/muziek/koppen",
		url.Values{"title": {"Live-opnames"}}, nil, admin))
	if createSecondRec.Code != http.StatusSeeOther || f.store.sections[2].Position != 2 {
		t.Fatalf("second section not appended: %+v", f.store.sections[2])
	}

	newTrackRec := httptest.NewRecorder()
	f.manage.NewTrack(newTrackRec, musicRequest(http.MethodGet, "/admin/muziek/koppen/1/nummers/nieuw", nil, map[string]string{"sectionId": "1"}, admin))
	if newTrackRec.Code != http.StatusOK {
		t.Fatalf("new track form status=%d body=%q", newTrackRec.Code, newTrackRec.Body.String())
	}
	newTrackBody := newTrackRec.Body.String()
	for _, want := range []string{"Muziek toevoegen", "Borrelnummers", "bestandsnaam", `name="name"`, "Ondersteunde audio: MP3"} {
		if !strings.Contains(newTrackBody, want) {
			t.Fatalf("new track form does not contain %q", want)
		}
	}

	createTrackRec := httptest.NewRecorder()
	f.manage.CreateTrack(createTrackRec, musicMultipartRequest(t, "/admin/muziek/koppen/1/nummers",
		map[string]string{"name": "Mooi Liedje"}, "Mooi Liedje.mp3", []byte("mp3-v1"), map[string]string{"sectionId": "1"}, admin))
	if createTrackRec.Code != http.StatusSeeOther || createTrackRec.Header().Get("Location") != "/admin/muziek?saved=1" {
		t.Fatalf("create track status=%d location=%q body=%q", createTrackRec.Code, createTrackRec.Header().Get("Location"), createTrackRec.Body.String())
	}
	if len(f.store.tracks) != 1 {
		t.Fatalf("created %d tracks, want 1", len(f.store.tracks))
	}
	created := f.store.tracks[1]
	if created.SectionID != 1 || created.Name != "Mooi Liedje" || created.OriginalName != "Mooi Liedje.mp3" || created.Size != int64(len("mp3-v1")) || created.Position != 1 {
		t.Fatalf("unexpected created track: %+v", created)
	}
	if !strings.HasPrefix(created.Filename, "mooi-liedje-") || !strings.HasSuffix(created.Filename, ".mp3") {
		t.Fatalf("unexpected stored filename %q", created.Filename)
	}
	oldPath := filepath.Join(f.root, mediafiles.MusicDirectory, created.Filename)
	if content, err := os.ReadFile(oldPath); err != nil || string(content) != "mp3-v1" {
		t.Fatalf("stored music = %q err=%v", content, err)
	}

	secondRec := httptest.NewRecorder()
	f.manage.CreateTrack(secondRec, musicMultipartRequest(t, "/admin/muziek/koppen/1/nummers",
		nil, "Live.flac", []byte("flac"), map[string]string{"sectionId": "1"}, admin))
	if secondRec.Code != http.StatusSeeOther || f.store.tracks[2].Position != 2 || f.store.tracks[2].Name != "" {
		t.Fatalf("second track not created correctly: %+v", f.store.tracks[2])
	}
	thirdRec := httptest.NewRecorder()
	f.manage.CreateTrack(thirdRec, musicMultipartRequest(t, "/admin/muziek/koppen/2/nummers",
		map[string]string{"name": "Intro"}, "Intro.wav", []byte("wav"), map[string]string{"sectionId": "2"}, admin))
	if thirdRec.Code != http.StatusSeeOther || f.store.tracks[3].SectionID != 2 || f.store.tracks[3].Position != 1 {
		t.Fatalf("third track not created correctly: %+v", f.store.tracks[3])
	}

	indexRec := httptest.NewRecorder()
	f.manage.Index(indexRec, musicRequest(http.MethodGet, "/admin/muziek?saved=1", nil, nil, admin))
	indexBody := indexRec.Body.String()
	for _, want := range []string{
		"Muziek opgeslagen.",
		"Borrelnummers",
		"Live-opnames",
		"Mooi Liedje",
		"Live.flac",
		`href="/admin/muziek/nummers/1"`,
		`href="/admin/muziek/koppen/1/nummers/nieuw"`,
		`href="/media/muziek/bestand/1"`,
		`action="/admin/muziek/koppen/1/omlaag"`,
		`action="/admin/muziek/koppen/2/omhoog"`,
		`action="/admin/muziek/nummers/2/omhoog"`,
		`action="/admin/muziek/nummers/1/omlaag"`,
	} {
		if !strings.Contains(indexBody, want) {
			t.Fatalf("admin music index does not contain %q", want)
		}
	}

	editRec := httptest.NewRecorder()
	f.manage.EditTrack(editRec, musicRequest(http.MethodGet, "/admin/muziek/nummers/1", nil, map[string]string{"trackId": "1"}, admin))
	editBody := editRec.Body.String()
	for _, want := range []string{"Muziek bewerken", "Mooi Liedje.mp3", "Beluister huidig bestand", `action="/admin/muziek/nummers/1"`, `name="name"`, `value="Mooi Liedje"`, "Laat leeg om het huidige bestand te behouden"} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit track form does not contain %q", want)
		}
	}

	renameRec := httptest.NewRecorder()
	f.manage.UpdateTrack(renameRec, musicMultipartRequest(t, "/admin/muziek/nummers/1",
		map[string]string{"name": "Nieuwe naam"}, "", nil, map[string]string{"trackId": "1"}, admin))
	if renameRec.Code != http.StatusSeeOther {
		t.Fatalf("rename track status=%d body=%q", renameRec.Code, renameRec.Body.String())
	}
	renamed := f.store.tracks[1]
	if renamed.Name != "Nieuwe naam" || renamed.Filename != created.Filename || renamed.OriginalName != "Mooi Liedje.mp3" {
		t.Fatalf("name update should keep file: %+v", renamed)
	}

	replaceRec := httptest.NewRecorder()
	f.manage.UpdateTrack(replaceRec, musicMultipartRequest(t, "/admin/muziek/nummers/1",
		map[string]string{"name": "Nieuwe naam 2"}, "Nieuw.mp3", []byte("new-audio"), map[string]string{"trackId": "1"}, admin))
	if replaceRec.Code != http.StatusSeeOther {
		t.Fatalf("replace track status=%d body=%q", replaceRec.Code, replaceRec.Body.String())
	}
	replaced := f.store.tracks[1]
	if replaced.Filename == created.Filename || replaced.OriginalName != "Nieuw.mp3" || replaced.Size != int64(len("new-audio")) || replaced.Name != "Nieuwe naam 2" {
		t.Fatalf("replacement did not update track correctly: %+v", replaced)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old music file should be removed after replacement, err=%v", err)
	}
	newPath := filepath.Join(f.root, mediafiles.MusicDirectory, replaced.Filename)
	if content, err := os.ReadFile(newPath); err != nil || string(content) != "new-audio" {
		t.Fatalf("replacement file = %q err=%v", content, err)
	}

	invalidRec := httptest.NewRecorder()
	f.manage.UpdateTrack(invalidRec, musicMultipartRequest(t, "/admin/muziek/nummers/1",
		map[string]string{"name": "Nieuwe naam 2"}, "script.exe", []byte("kwaad"), map[string]string{"trackId": "1"}, admin))
	if invalidRec.Code != http.StatusBadRequest || !strings.Contains(invalidRec.Body.String(), "ondersteund audiobestand") {
		t.Fatalf("invalid replacement status=%d body=%q", invalidRec.Code, invalidRec.Body.String())
	}
	if f.store.tracks[1].Filename != replaced.Filename {
		t.Fatalf("invalid replacement must keep existing file")
	}

	clearRec := httptest.NewRecorder()
	f.manage.UpdateTrack(clearRec, musicMultipartRequest(t, "/admin/muziek/nummers/1",
		map[string]string{"name": "   "}, "", nil, map[string]string{"trackId": "1"}, admin))
	if clearRec.Code != http.StatusSeeOther {
		t.Fatalf("clear name status=%d body=%q", clearRec.Code, clearRec.Body.String())
	}
	if f.store.tracks[1].Name != "" || f.store.tracks[1].Filename != replaced.Filename {
		t.Fatalf("clearing name should fall back to filename: %+v", f.store.tracks[1])
	}

	for _, entry := range f.activity.entries {
		if entry.EntityType != "music" {
			t.Fatalf("unexpected activity entity type: %+v", entry)
		}
	}

	deleteRec := httptest.NewRecorder()
	f.manage.DeleteTrack(deleteRec, musicRequest(http.MethodPost, "/admin/muziek/nummers/1/delete", nil, map[string]string{"trackId": "1"}, admin))
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/admin/muziek?deleted=1" {
		t.Fatalf("delete track status=%d location=%q", deleteRec.Code, deleteRec.Header().Get("Location"))
	}
	if _, exists := f.store.tracks[1]; exists {
		t.Fatalf("track should be deleted from store")
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("music file should be deleted, err=%v", err)
	}
}

func TestMusicManagementReordersSectionsAndTracks(t *testing.T) {
	f := newMusicTestFixture(t)
	admin := &store.User{ID: 1, UserType: "admin"}
	f.store.sections[1] = store.MusicSection{ID: 1, Title: "A", Position: 1}
	f.store.sections[2] = store.MusicSection{ID: 2, Title: "B", Position: 2}
	f.store.sections[3] = store.MusicSection{ID: 3, Title: "C", Position: 3}
	f.addTrack(t, 1, "A1", "a1.mp3", "a", 1)
	f.addTrack(t, 1, "A2", "a2.mp3", "b", 2)
	f.addTrack(t, 1, "A3", "a3.mp3", "c", 3)
	f.addTrack(t, 2, "B1", "b1.mp3", "d", 1)

	sectionTitles := func() []string {
		items, _ := f.store.ListMusicSections()
		titles := make([]string, 0, len(*items))
		for _, item := range *items {
			titles = append(titles, item.Title)
		}
		return titles
	}
	trackIDs := func(sectionID uint) []uint {
		items, _ := f.store.ListMusicTracks()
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
	f.manage.MoveSectionDown(moveDown, musicRequest(http.MethodPost, "/admin/muziek/koppen/1/omlaag", nil, map[string]string{"sectionId": "1"}, admin))
	if moveDown.Code != http.StatusSeeOther {
		t.Fatalf("move section down status=%d body=%q", moveDown.Code, moveDown.Body.String())
	}
	if got := strings.Join(sectionTitles(), ","); got != "B,A,C" {
		t.Fatalf("sections after moving A down = %s, want B,A,C", got)
	}
	moveUp := httptest.NewRecorder()
	f.manage.MoveSectionUp(moveUp, musicRequest(http.MethodPost, "/admin/muziek/koppen/3/omhoog", nil, map[string]string{"sectionId": "3"}, admin))
	if moveUp.Code != http.StatusSeeOther {
		t.Fatalf("move section up status=%d body=%q", moveUp.Code, moveUp.Body.String())
	}
	if got := strings.Join(sectionTitles(), ","); got != "B,C,A" {
		t.Fatalf("sections after moving C up = %s, want B,C,A", got)
	}
	boundary := httptest.NewRecorder()
	f.manage.MoveSectionUp(boundary, musicRequest(http.MethodPost, "/admin/muziek/koppen/2/omhoog", nil, map[string]string{"sectionId": "2"}, admin))
	if boundary.Code != http.StatusSeeOther || boundary.Header().Get("Location") != "/admin/muziek" {
		t.Fatalf("boundary move status=%d location=%q", boundary.Code, boundary.Header().Get("Location"))
	}
	if got := strings.Join(sectionTitles(), ","); got != "B,C,A" {
		t.Fatalf("boundary section move should not change order: %s", got)
	}

	moveTrackUp := httptest.NewRecorder()
	f.manage.MoveTrackUp(moveTrackUp, musicRequest(http.MethodPost, "/admin/muziek/nummers/3/omhoog", nil, map[string]string{"trackId": "3"}, admin))
	if moveTrackUp.Code != http.StatusSeeOther {
		t.Fatalf("move track up status=%d body=%q", moveTrackUp.Code, moveTrackUp.Body.String())
	}
	requireIDs("section 1 tracks after moving A3 up", trackIDs(1), 1, 3, 2)
	moveTrackDown := httptest.NewRecorder()
	f.manage.MoveTrackDown(moveTrackDown, musicRequest(http.MethodPost, "/admin/muziek/nummers/1/omlaag", nil, map[string]string{"trackId": "1"}, admin))
	if moveTrackDown.Code != http.StatusSeeOther {
		t.Fatalf("move track down status=%d body=%q", moveTrackDown.Code, moveTrackDown.Body.String())
	}
	requireIDs("section 1 tracks after moving A1 down", trackIDs(1), 3, 1, 2)
	requireIDs("section 2 tracks remain untouched", trackIDs(2), 4)
	if f.store.tracks[3].Position != 1 || f.store.tracks[1].Position != 2 || f.store.tracks[2].Position != 3 {
		t.Fatalf("track positions not normalised: %+v", f.store.tracks)
	}
	trackBoundary := httptest.NewRecorder()
	f.manage.MoveTrackUp(trackBoundary, musicRequest(http.MethodPost, "/admin/muziek/nummers/3/omhoog", nil, map[string]string{"trackId": "3"}, admin))
	if trackBoundary.Code != http.StatusSeeOther || trackBoundary.Header().Get("Location") != "/admin/muziek" {
		t.Fatalf("boundary track move status=%d location=%q", trackBoundary.Code, trackBoundary.Header().Get("Location"))
	}
	requireIDs("boundary track move should not change order", trackIDs(1), 3, 1, 2)
}

func TestMusicManagementValidationAndCascadeCleanup(t *testing.T) {
	f := newMusicTestFixture(t)
	admin := &store.User{ID: 1, UserType: "admin"}

	badSection := httptest.NewRecorder()
	f.manage.CreateSection(badSection, musicRequest(http.MethodPost, "/admin/muziek/koppen",
		url.Values{"title": {""}}, nil, admin))
	if badSection.Code != http.StatusBadRequest || !strings.Contains(badSection.Body.String(), "Vul een titel") {
		t.Fatalf("invalid section status=%d body=%q", badSection.Code, badSection.Body.String())
	}
	longTitle := httptest.NewRecorder()
	f.manage.CreateSection(longTitle, musicRequest(http.MethodPost, "/admin/muziek/koppen",
		url.Values{"title": {strings.Repeat("x", 256)}}, nil, admin))
	if longTitle.Code != http.StatusBadRequest || !strings.Contains(longTitle.Body.String(), "maximaal 255") {
		t.Fatalf("long section title status=%d body=%q", longTitle.Code, longTitle.Body.String())
	}

	f.store.sections[1] = store.MusicSection{ID: 1, Title: "Borrelnummers", Position: 1}
	track := f.addTrack(t, 1, "Liedje", "Liedje.mp3", "mp3", 1)
	trackPath := filepath.Join(f.root, mediafiles.MusicDirectory, track.Filename)

	missingFile := httptest.NewRecorder()
	f.manage.CreateTrack(missingFile, musicMultipartRequest(t, "/admin/muziek/koppen/1/nummers",
		nil, "", nil, map[string]string{"sectionId": "1"}, admin))
	if missingFile.Code != http.StatusBadRequest || !strings.Contains(missingFile.Body.String(), "Kies een audiobestand") {
		t.Fatalf("missing audio status=%d body=%q", missingFile.Code, missingFile.Body.String())
	}
	invalidFile := httptest.NewRecorder()
	f.manage.CreateTrack(invalidFile, musicMultipartRequest(t, "/admin/muziek/koppen/1/nummers",
		nil, "script.exe", []byte("kwaad"), map[string]string{"sectionId": "1"}, admin))
	if invalidFile.Code != http.StatusBadRequest || !strings.Contains(invalidFile.Body.String(), "ondersteund audiobestand") {
		t.Fatalf("invalid audio status=%d body=%q", invalidFile.Code, invalidFile.Body.String())
	}
	longName := httptest.NewRecorder()
	f.manage.CreateTrack(longName, musicMultipartRequest(t, "/admin/muziek/koppen/1/nummers",
		map[string]string{"name": strings.Repeat("x", 256)}, "test.mp3", []byte("mp3"), map[string]string{"sectionId": "1"}, admin))
	if longName.Code != http.StatusBadRequest || !strings.Contains(longName.Body.String(), "maximaal 255") {
		t.Fatalf("long track name status=%d body=%q", longName.Code, longName.Body.String())
	}
	if len(f.store.tracks) != 1 {
		t.Fatalf("invalid uploads should not create tracks, got %d", len(f.store.tracks))
	}

	f.store.createTrackErr = errors.New("db kapot")
	failRec := httptest.NewRecorder()
	f.manage.CreateTrack(failRec, musicMultipartRequest(t, "/admin/muziek/koppen/1/nummers",
		nil, "mislukt.mp3", []byte("mp3"), map[string]string{"sectionId": "1"}, admin))
	if failRec.Code != http.StatusInternalServerError {
		t.Fatalf("DB failure status=%d body=%q", failRec.Code, failRec.Body.String())
	}
	entries, err := os.ReadDir(filepath.Join(f.root, mediafiles.MusicDirectory))
	if err != nil {
		t.Fatalf("read music dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "mislukt-") {
			t.Fatalf("failed upload left a file behind: %s", entry.Name())
		}
	}
	f.store.createTrackErr = nil

	sectionDeleteRec := httptest.NewRecorder()
	f.manage.DeleteSection(sectionDeleteRec, musicRequest(http.MethodPost, "/admin/muziek/koppen/1/delete", nil, map[string]string{"sectionId": "1"}, admin))
	if sectionDeleteRec.Code != http.StatusSeeOther || sectionDeleteRec.Header().Get("Location") != "/admin/muziek?deleted=1" {
		t.Fatalf("delete section status=%d location=%q", sectionDeleteRec.Code, sectionDeleteRec.Header().Get("Location"))
	}
	if len(f.store.sections) != 0 || len(f.store.tracks) != 0 {
		t.Fatalf("section delete should cascade to tracks")
	}
	if _, err := os.Stat(trackPath); !os.IsNotExist(err) {
		t.Fatalf("section delete should remove music file, err=%v", err)
	}

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		params  map[string]string
	}{
		{name: "edit section", handler: f.manage.EditSection, params: map[string]string{"sectionId": "99"}},
		{name: "move section", handler: f.manage.MoveSectionUp, params: map[string]string{"sectionId": "99"}},
		{name: "edit track", handler: f.manage.EditTrack, params: map[string]string{"trackId": "99"}},
		{name: "move track", handler: f.manage.MoveTrackUp, params: map[string]string{"trackId": "99"}},
		{name: "invalid track", handler: f.manage.EditTrack, params: map[string]string{"trackId": "abc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, musicRequest(http.MethodGet, "/admin/muziek/x", nil, tc.params, admin))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d, want 404", rec.Code)
			}
		})
	}
}
