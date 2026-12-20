package handlers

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

type stubHomeSjaarschStore struct {
	user     *store.User
	jaarclub *store.Group
	err      error
	calls    int
	days     []time.Time
}

func (s *stubHomeSjaarschStore) GetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	s.calls++
	s.days = append(s.days, day)
	if s.err != nil {
		return nil, s.err
	}
	if s.user == nil {
		return nil, nil
	}
	return &store.DailySjaarsch{User: s.user, Jaarclub: s.jaarclub}, nil
}

func (s *stubHomeSjaarschStore) ResetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	return nil, errors.New("not used")
}

func homeTestHandler(sjaarschStore store.SjaarschStore) *HomeHandler {
	return NewHomeHandler(&HomeHandlerParams{
		PostStore:     &stubHomePostStore{},
		MenuStore:     &stubHomeMenuStore{},
		SjaarschStore: sjaarschStore,
	})
}

func TestHomeShowsDailySjaarschForLoggedInUser(t *testing.T) {
	sjaarschStore := &stubHomeSjaarschStore{
		user:     &store.User{ID: 8, Username: "daan.visser", FirstName: "Daan", LastName: "Visser", Image: "/static/uploads/user/daan.jpg"},
		jaarclub: &store.Group{ID: 20, Name: "De Jonge Honden", GroupType: "jaarclub"},
	}
	handler := homeTestHandler(sjaarschStore)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &store.User{ID: 99, FirstName: "Ingelogd", LastName: "Lid", Username: "ingelogd"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if sjaarschStore.calls != 1 {
		t.Fatalf("expected daily sjaarsch lookup once, got %d", sjaarschStore.calls)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Daan Visser") || !strings.Contains(body, `href="/webalmanak/leden/8"`) {
		t.Fatalf("expected daily sjaarsch card for Daan Visser in body")
	}
	if !strings.Contains(body, "Jaarclub: De Jonge Honden") {
		t.Fatalf("expected daily sjaarsch card to mention jaarclub")
	}
	if strings.Contains(body, "JC incest") {
		t.Fatalf("did not expect placeholder quote in daily sjaarsch card")
	}
}

func TestHomeDoesNotSelectDailySjaarschForGuest(t *testing.T) {
	sjaarschStore := &stubHomeSjaarschStore{err: errors.New("should not be called")}
	handler := homeTestHandler(sjaarschStore)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if sjaarschStore.calls != 0 {
		t.Fatalf("expected no daily sjaarsch lookup for guest, got %d", sjaarschStore.calls)
	}
}

func TestHomeReturnsErrorWhenDailySjaarschFails(t *testing.T) {
	sjaarschStore := &stubHomeSjaarschStore{err: errors.New("database down")}
	handler := homeTestHandler(sjaarschStore)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &store.User{ID: 5, Username: "lid"}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}
