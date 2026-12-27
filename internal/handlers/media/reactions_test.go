package media

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

type reactionKey struct {
	albumID  uint
	filename string
	userID   uint
}

type fakeMediaReactionStore struct {
	reactions map[reactionKey]store.MediaReaction
	nextID    uint
}

func newFakeMediaReactionStore() *fakeMediaReactionStore {
	return &fakeMediaReactionStore{reactions: map[reactionKey]store.MediaReaction{}}
}

func (s *fakeMediaReactionStore) SetReaction(albumID uint, filename string, userID uint, emoji string) error {
	s.nextID++
	s.reactions[reactionKey{albumID, filename, userID}] = store.MediaReaction{
		ID:       s.nextID,
		AlbumID:  albumID,
		Filename: filename,
		UserID:   userID,
		Emoji:    emoji,
	}
	return nil
}

func (s *fakeMediaReactionStore) RemoveReaction(albumID uint, filename string, userID uint) error {
	delete(s.reactions, reactionKey{albumID, filename, userID})
	return nil
}

func (s *fakeMediaReactionStore) GetReactionSummaries(albumID uint, userID uint) (map[string]store.MediaReactionSummary, error) {
	result := map[string]store.MediaReactionSummary{}
	for key, reaction := range s.reactions {
		if key.albumID != albumID {
			continue
		}
		summary := result[key.filename]
		if summary.Counts == nil {
			summary.Counts = map[string]int{}
		}
		summary.Total++
		summary.Counts[reaction.Emoji]++
		if userID != 0 && reaction.UserID == userID {
			summary.UserReaction = reaction.Emoji
		}
		result[key.filename] = summary
	}
	return result, nil
}

func (s *fakeMediaReactionStore) GetAlbumReactionCounts(albumIDs []uint) (map[uint]int, error) {
	wanted := map[uint]bool{}
	for _, id := range albumIDs {
		wanted[id] = true
	}
	result := map[uint]int{}
	for key := range s.reactions {
		if wanted[key.albumID] {
			result[key.albumID]++
		}
	}
	return result, nil
}

func (s *fakeMediaReactionStore) RenameReactionsForFile(albumID uint, oldFilename, newFilename string) error {
	for key, reaction := range s.reactions {
		if key.albumID == albumID && key.filename == oldFilename {
			delete(s.reactions, key)
			key.filename = newFilename
			reaction.Filename = newFilename
			s.reactions[key] = reaction
		}
	}
	return nil
}

func (s *fakeMediaReactionStore) DeleteReactionsForFile(albumID uint, filename string) error {
	for key := range s.reactions {
		if key.albumID == albumID && key.filename == filename {
			delete(s.reactions, key)
		}
	}
	return nil
}

func (s *fakeMediaReactionStore) DeleteReactionsForAlbum(albumID uint) error {
	for key := range s.reactions {
		if key.albumID == albumID {
			delete(s.reactions, key)
		}
	}
	return nil
}

func TestAlbumPutsReactedPhotosFirstAndShowsReactionCounts(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 5, Name: "Feest", Directory: "feest", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "b.jpg"), "b", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))
	f.reactions.SetReaction(5, "b.jpg", 8, "❤️")
	f.reactions.SetReaction(5, "b.jpg", 9, "🔥")

	user := &store.User{ID: 7, UserType: "lid"}
	rec := httptest.NewRecorder()
	f.handler.Album(rec, mediaRequest(http.MethodGet, "/media/fotos/5", nil, map[string]string{"albumId": "5"}, user, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Index(body, "/media/foto/5/b.jpg") < 0 || strings.Index(body, "/media/foto/5/a.jpg") < 0 {
		t.Fatalf("expected both photos in album: %s", body)
	}
	if strings.Index(body, "/media/foto/5/b.jpg") > strings.Index(body, "/media/foto/5/a.jpg") {
		t.Fatalf("reacted photo b.jpg should appear before a.jpg")
	}
	if !strings.Contains(body, "❤️</span> 2") {
		t.Fatalf("expected reaction count on album tile: %s", body)
	}

	overview := httptest.NewRecorder()
	f.handler.Photos(overview, mediaRequest(http.MethodGet, "/media/fotos", nil, nil, user, nil))
	if overview.Code != http.StatusOK {
		t.Fatalf("overview status = %d", overview.Code)
	}
	if !strings.Contains(overview.Body.String(), "2 reacties") {
		t.Fatalf("expected reaction count in album overview: %s", overview.Body.String())
	}
}

func TestReactTogglesEmojiAndReturnsUpdatedBar(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 5, Name: "Feest", Directory: "feest", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	user := &store.User{ID: 7, UserType: "lid"}

	rec := httptest.NewRecorder()
	f.handler.React(rec, mediaRequest(http.MethodPost, "/media/reactie/5", url.Values{"filename": {"a.jpg"}, "emoji": {"❤️"}}, map[string]string{"albumId": "5"}, user, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("react status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `aria-pressed="true"`) || !strings.Contains(rec.Body.String(), "1 reactie") {
		t.Fatalf("unexpected react response: %s", rec.Body.String())
	}
	if len(f.reactions.reactions) != 1 {
		t.Fatalf("reactions = %d, want 1", len(f.reactions.reactions))
	}

	toggleRec := httptest.NewRecorder()
	f.handler.React(toggleRec, mediaRequest(http.MethodPost, "/media/reactie/5", url.Values{"filename": {"a.jpg"}, "emoji": {"❤️"}}, map[string]string{"albumId": "5"}, user, nil))
	if toggleRec.Code != http.StatusOK || len(f.reactions.reactions) != 0 {
		t.Fatalf("same emoji should remove reaction: status=%d reactions=%d", toggleRec.Code, len(f.reactions.reactions))
	}

	invalidRec := httptest.NewRecorder()
	f.handler.React(invalidRec, mediaRequest(http.MethodPost, "/media/reactie/5", url.Values{"filename": {"a.jpg"}, "emoji": {"x"}}, map[string]string{"albumId": "5"}, user, nil))
	if invalidRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid emoji status = %d, want 400", invalidRec.Code)
	}
}

func TestViewerShowsReactionButtons(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{ID: 5, Name: "Feest", Directory: "feest", Published: true})
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	f.reactions.SetReaction(5, "a.jpg", 8, "🔥")
	user := &store.User{ID: 8, UserType: "lid"}

	rec := httptest.NewRecorder()
	f.handler.Viewer(rec, mediaRequest(http.MethodGet, "/media/foto/5/a.jpg", nil, map[string]string{"albumId": "5", "*": "a.jpg"}, user, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"data-media-reactions", `hx-post="/media/reactie/5"`, `name="emoji"`, `aria-pressed="true"`, "1 reactie"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in viewer", want)
		}
	}
}
