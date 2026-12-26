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

type recordingPostStore struct {
	stubHomePostStore
	filters []store.PostFilter
	posts   []store.Post
	total   int64
	err     error
}

func (s *recordingPostStore) GetAdminPosts(filter store.PostFilter) (*[]store.Post, int64, error) {
	s.filters = append(s.filters, filter)
	if s.err != nil {
		return nil, 0, s.err
	}
	posts := append([]store.Post(nil), s.posts...)
	return &posts, s.total, nil
}

func postListFixture() []store.Post {
	return []store.Post{{
		ID:        1,
		Title:     "Borrel deze vrijdag",
		Content:   "<p>Kom gezellig langs in de sociëteit.</p>",
		Image:     "/static/img/promo.jpg",
		Date:      time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
		Published: true,
		External:  true,
		Author:    store.User{ID: 7, FirstName: "Emma", LastName: "Smit"},
	}}
}

func postListRequest(target string, user *store.User, htmx bool) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, user))
	}
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	return req
}

func TestPostListSearchesAndRespectsVisibility(t *testing.T) {
	cases := []struct {
		name          string
		user          *store.User
		publishedOnly bool
		externalOnly  bool
	}{
		{"guest", nil, true, true},
		{"member", &store.User{ID: 7, UserType: "lid"}, true, false},
		{"admin", &store.User{ID: 1, UserType: "admin"}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			postStore := &recordingPostStore{posts: postListFixture(), total: 12}
			handler := NewPostHandler(PostHandlerParams{PostStore: postStore})
			rec := httptest.NewRecorder()
			handler.List(rec, postListRequest("/posts?q=+borrel+&page=2", tc.user, false))

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			if len(postStore.filters) != 1 {
				t.Fatalf("expected 1 filter call, got %d", len(postStore.filters))
			}
			filter := postStore.filters[0]
			if filter.Search != "borrel" || !filter.SearchContent || filter.Page != 2 || filter.PerPage != postsPerPage {
				t.Fatalf("unexpected search filter: %+v", filter)
			}
			if filter.PublishedOnly != tc.publishedOnly || filter.ExternalOnly != tc.externalOnly {
				t.Fatalf("visibility filter = publishedOnly:%v externalOnly:%v, want %v/%v", filter.PublishedOnly, filter.ExternalOnly, tc.publishedOnly, tc.externalOnly)
			}
			body := rec.Body.String()
			for _, want := range []string{
				`id="posts-search"`,
				`name="q"`,
				`value="borrel"`,
				`hx-get="/posts"`,
				`hx-target="#posts-list"`,
				"Borrel deze vrijdag",
				"Kom gezellig langs in de sociëteit.",
				"Pagina 3 van 3",
				`/posts?page=1&amp;q=borrel`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("expected %q in posts response", want)
				}
			}
		})
	}
}

func TestPostListHTMXReturnsOnlyResultsPartial(t *testing.T) {
	postStore := &recordingPostStore{posts: postListFixture(), total: 1}
	handler := NewPostHandler(PostHandlerParams{PostStore: postStore})
	rec := httptest.NewRecorder()
	handler.List(rec, postListRequest("/posts?q=borrel", nil, true))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Borrel deze vrijdag") || !strings.Contains(body, "Lees verder") {
		t.Fatalf("expected post results in HTMX response, got %s", body)
	}
	if strings.Contains(body, `id="posts-search"`) || strings.Contains(body, "<!DOCTYPE html>") {
		t.Fatalf("HTMX response should be the results partial without full page/search form")
	}
}

func TestPostListStoreErrorReturns500(t *testing.T) {
	handler := NewPostHandler(PostHandlerParams{PostStore: &recordingPostStore{err: errors.New("db down")}})
	rec := httptest.NewRecorder()
	handler.List(rec, postListRequest("/posts", nil, false))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}
