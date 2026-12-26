package posts

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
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

func TestPostListViewURLsAndSummary(t *testing.T) {
	view := PostListView{Query: "borrel feest", Page: 1, Total: 12, TotalPages: 3}
	if got := view.PageURL(2); got != "/posts?page=2&q=borrel+feest" {
		t.Fatalf("PageURL(2) = %q", got)
	}
	if got := view.PageURL(0); got != "/posts?q=borrel+feest" {
		t.Fatalf("PageURL(0) = %q", got)
	}
	if got := (PostListView{}).PageURL(0); got != "/posts" {
		t.Fatalf("empty PageURL(0) = %q", got)
	}
	if !view.HasPreviousPage() || !view.HasNextPage() {
		t.Fatalf("expected previous and next page on middle page")
	}
	if view.ResultSummary() != "12 berichten gevonden voor “borrel feest”" {
		t.Fatalf("unexpected summary %q", view.ResultSummary())
	}
	if got := (PostListView{Total: 1}).ResultSummary(); got != "1 bericht" {
		t.Fatalf("unexpected single summary %q", got)
	}
}

func TestPostPreviewStripsHTMLAndCompactsWhitespace(t *testing.T) {
	got := PostPreview("<p>Kom <strong>gezellig</strong>\n  langs &amp; borrel.</p>", 200)
	if got != "Kom gezellig langs & borrel." {
		t.Fatalf("PostPreview() = %q", got)
	}
	if got := PostPreview("<p>Een veel te lang bericht</p>", 10); got != "Een vee..." {
		t.Fatalf("PostPreview truncation = %q", got)
	}
}

func TestPostListPageRendersSearchAndCards(t *testing.T) {
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	view := PostListView{
		Page:       0,
		Total:      6,
		TotalPages: 2,
		Query:      "borrel",
		Posts: []store.Post{{
			ID:        1,
			Title:     "Borrel deze vrijdag",
			Content:   "<p>Kom <strong>gezellig</strong> langs in de sociëteit.</p>",
			Image:     "/static/img/promo.jpg",
			Date:      start,
			Published: true,
			Author:    store.User{ID: 7, FirstName: "Emma", LastName: "Smit"},
		}},
	}
	body := templatetest.Render(t, PostListPage(view))
	for _, want := range []string{
		`id="posts-search"`,
		`name="q"`,
		`value="borrel"`,
		`hx-get="/posts"`,
		`hx-target="#posts-list"`,
		`id="posts-list"`,
		"6 berichten gevonden voor “borrel”",
		"Borrel deze vrijdag",
		"Kom gezellig langs in de sociëteit.",
		"Lees verder",
		`href="/posts?page=1&amp;q=borrel"`,
		"Pagina 1 van 2",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in posts page, got %s", want, body)
		}
	}
	// The HTML markup of the stored post must not be rendered in the preview.
	if strings.Contains(body, "<strong>gezellig</strong>") {
		t.Fatalf("post preview leaked raw HTML")
	}
}

func TestPostListResultsRendersEmptySearchState(t *testing.T) {
	body := templatetest.Render(t, PostListResults(PostListView{Query: "onvindbaar", Total: 0}))
	for _, want := range []string{
		"0 berichten gevonden voor “onvindbaar”",
		"Geen berichten gevonden",
		"Bekijk alle berichten",
		`href="/posts"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty posts results, got %s", want, body)
		}
	}
}
