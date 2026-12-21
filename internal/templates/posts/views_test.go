package posts

import (
	"testing"

	"sjb_site/internal/store"
)

func TestAdminPostsPageURLPreservesFilters(t *testing.T) {
	view := AdminPostListView{
		Query:    "borrel feest",
		Date:     "2026-12-15",
		DateMode: "before",
		Sort:     "oldest",
		Page:     2,
	}

	got := adminPostsPageURL(view, 2)
	want := "/admin/posts?date=2026-12-15&date_mode=before&page=2&q=borrel+feest&sort=oldest"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	if got := adminPostsPageURL(AdminPostListView{}, 1); got != "/admin/posts" {
		t.Fatalf("expected clean URL for defaults, got %q", got)
	}

	if got := adminPostActionURL("/admin/posts/3/status", view); got != "/admin/posts/3/status?date=2026-12-15&date_mode=before&page=2&q=borrel+feest&sort=oldest" {
		t.Fatalf("unexpected action URL %q", got)
	}
}

func TestAdminPostStatusLabel(t *testing.T) {
	cases := []struct {
		name  string
		post  store.Post
		label string
	}{
		{"concept", store.Post{}, "Concept"},
		{"leden", store.Post{Published: true}, "Alleen leden"},
		{"publiek", store.Post{Published: true, External: true}, "Publiek"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := adminPostStatusLabel(tc.post); got != tc.label {
				t.Fatalf("expected %q, got %q", tc.label, got)
			}
		})
	}
}
