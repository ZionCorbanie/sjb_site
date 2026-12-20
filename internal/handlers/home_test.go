package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
