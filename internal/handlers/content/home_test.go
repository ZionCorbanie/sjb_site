package content

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
)

type stubHomePostStore struct{}

func (s *stubHomePostStore) CreatePost(post *store.Post) error { return nil }
func (s *stubHomePostStore) GetPost(id string) (*store.Post, error) {
	return nil, errors.New("not found")
}
func (s *stubHomePostStore) GetPostsRange(start int, length int, admin bool, external bool) (*[]store.Post, error) {
	posts := []store.Post{}
	return &posts, nil
}
func (s *stubHomePostStore) GetAdminPosts(filter store.PostFilter) (*[]store.Post, int64, error) {
	posts := []store.Post{}
	return &posts, 0, nil
}
func (s *stubHomePostStore) PatchPost(post store.Post) error { return nil }
func (s *stubHomePostStore) SetPostVisibility(postId string, published bool, external bool) error {
	return nil
}
func (s *stubHomePostStore) DeletePost(postId string) error { return nil }

type stubHomeMenuStore struct{}

func (s *stubHomeMenuStore) GetMenu(id string) *store.Menu {
	return &store.Menu{ID: 1, Name: "Stamppot"}
}
func (s *stubHomeMenuStore) GetMenuRange(start int, length int) (*[]store.Menu, error) {
	menus := []store.Menu{}
	return &menus, nil
}
func (s *stubHomeMenuStore) CreateMenu(menu *store.Menu) error { return nil }

func homeTestHandler() *HomeHandler {
	return NewHomeHandler(&HomeHandlerParams{
		PostStore: &stubHomePostStore{},
		MenuStore: &stubHomeMenuStore{},
	})
}

func TestHomeShowsSjaarschSkeletonForLoggedInUser(t *testing.T) {
	handler := homeTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &store.User{ID: 99, FirstName: "Ingelogd", LastName: "Lid", Username: "ingelogd"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="sjaarsch"`,
		`hx-get="/sjaarsch"`,
		`hx-swap="outerHTML"`,
		`hx-trigger="load"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in homepage body", want)
		}
	}
	if strings.Contains(body, "Sjaarsch van de dag gevonden") {
		t.Fatalf("homepage should only render the skeleton, not the daily sjaarsch result")
	}
}

func TestHomeDoesNotShowSjaarschSkeletonForGuest(t *testing.T) {
	handler := homeTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `hx-get="/sjaarsch"`) {
		t.Fatalf("did not expect sjaarsch skeleton for guest")
	}
}

type stubHomeUpdatesStore struct {
	updates []store.SiteUpdate
	since   time.Time
	limit   int
	calls   int
	err     error
}

func (s *stubHomeUpdatesStore) GetUpdatesSince(since time.Time, limit int) ([]store.SiteUpdate, error) {
	s.calls++
	s.since = since
	s.limit = limit
	if s.err != nil {
		return nil, s.err
	}
	return s.updates, nil
}

type stubHomeLastSeenStore struct {
	userID uint
	at     time.Time
	calls  int
}

func (s *stubHomeLastSeenStore) UpdateLastSeen(userID uint, at time.Time) error {
	s.calls++
	s.userID = userID
	s.at = at
	return nil
}

func TestHomeShowsUpdatesSinceLastVisitAndRecordsVisit(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	lastVisit := now.Add(-48 * time.Hour)
	updatedAt := now.Add(-2 * time.Hour)
	updatesStore := &stubHomeUpdatesStore{updates: []store.SiteUpdate{{
		Kind:  store.UpdateKindPost,
		Title: "Nieuw bericht",
		URL:   "/post/7",
		Date:  updatedAt,
	}}}
	lastSeenStore := &stubHomeLastSeenStore{}
	handler := NewHomeHandler(&HomeHandlerParams{
		PostStore:     &stubHomePostStore{},
		MenuStore:     &stubHomeMenuStore{},
		UpdatesStore:  updatesStore,
		LastSeenStore: lastSeenStore,
		Now:           func() time.Time { return now },
	})
	user := &store.User{ID: 99, FirstName: "Ingelogd", LastName: "Lid", Username: "ingelogd", LastSeenAt: lastVisit}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, user))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected no-store cache header on home page, got %q", rec.Header().Get("Cache-Control"))
	}
	body := rec.Body.String()
	for _, want := range []string{"Sinds je laatste bezoek", "Nieuw bericht", `href="/post/7"`, "Nieuw bericht"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in home body", want)
		}
	}
	if updatesStore.calls != 1 || !updatesStore.since.Equal(lastVisit) || updatesStore.limit != 6 {
		t.Fatalf("unexpected updates query: calls=%d since=%v limit=%d", updatesStore.calls, updatesStore.since, updatesStore.limit)
	}
	if lastSeenStore.calls != 1 || lastSeenStore.userID != 99 || !lastSeenStore.at.Equal(now) {
		t.Fatalf("unexpected last seen update: %+v", lastSeenStore)
	}
}

func TestHomeFirstVisitRecordsVisitWithoutUpdatesWidget(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	updatesStore := &stubHomeUpdatesStore{}
	lastSeenStore := &stubHomeLastSeenStore{}
	handler := NewHomeHandler(&HomeHandlerParams{
		PostStore:     &stubHomePostStore{},
		MenuStore:     &stubHomeMenuStore{},
		UpdatesStore:  updatesStore,
		LastSeenStore: lastSeenStore,
		Now:           func() time.Time { return now },
	})
	user := &store.User{ID: 99, FirstName: "Nieuw", LastName: "Lid", Username: "nieuw.lid"}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, user))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Sinds je laatste bezoek") {
		t.Fatalf("first visit should not show updates widget")
	}
	if updatesStore.calls != 0 {
		t.Fatalf("updates should not be queried on first visit")
	}
	if lastSeenStore.calls != 1 || !lastSeenStore.at.Equal(now) {
		t.Fatalf("expected first visit to be recorded: %+v", lastSeenStore)
	}
}

func TestHomeHidesUpdatesWidgetWhenNothingIsNew(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	updatesStore := &stubHomeUpdatesStore{updates: nil}
	lastSeenStore := &stubHomeLastSeenStore{}
	handler := NewHomeHandler(&HomeHandlerParams{
		PostStore:     &stubHomePostStore{},
		MenuStore:     &stubHomeMenuStore{},
		UpdatesStore:  updatesStore,
		LastSeenStore: lastSeenStore,
		Now:           func() time.Time { return now },
	})
	user := &store.User{ID: 99, FirstName: "Ingelogd", LastName: "Lid", Username: "ingelogd", LastSeenAt: now.Add(-24 * time.Hour)}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, user))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Sinds je laatste bezoek") {
		t.Fatalf("updates widget should be hidden when there are no new items")
	}
	if updatesStore.calls != 1 {
		t.Fatalf("expected updates lookup once, got %d", updatesStore.calls)
	}
	if lastSeenStore.calls != 1 || !lastSeenStore.at.Equal(now) {
		t.Fatalf("expected last seen to be updated: %+v", lastSeenStore)
	}
}
