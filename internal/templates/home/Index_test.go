package home

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/menu"
	"sjb_site/internal/templates/templatetest"
)

func TestIndexRendersSjaarschSkeleton(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})

	body := templatetest.Render(t, Index(nil, menuDay))
	for _, want := range []string{
		`id="sjaarsch"`,
		`hx-get="/sjaarsch"`,
		`hx-swap="outerHTML"`,
		`hx-trigger="load"`,
		"Sjaarsch van de dag",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered index", want)
		}
	}
	if strings.Contains(body, "Geen sjaarsch van de dag gevonden") {
		t.Fatalf("did not expect daily sjaarsch result in rendered index")
	}
}

func TestIndexRendersRecentPostsVerticallyWithPreview(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})
	posts := []store.Post{
		{
			ID:        1,
			Title:     "Eerste bericht",
			Content:   "<p>Dit is de <strong>eerste</strong> preview.</p>",
			Image:     "/static/img/promo.jpg",
			Date:      time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
			Published: true,
			Author:    store.User{ID: 7, FirstName: "Emma", LastName: "Smit"},
		},
		{
			ID:        2,
			Title:     "Tweede bericht",
			Content:   "<p>Nog een stukje tekst.</p>",
			Image:     "/static/img/promo.jpg",
			Date:      time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC),
			Published: true,
			Author:    store.User{ID: 8, FirstName: "Daan", LastName: "Visser"},
		},
	}

	body := templatetest.Render(t, Index(&posts, menuDay))
	for _, want := range []string{
		`class="flex flex-col gap-4"`,
		"Eerste bericht",
		"Dit is de eerste preview.",
		"Tweede bericht",
		"Nog een stukje tekst.",
		`href="/post/1"`,
		`href="/post/2"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in recent posts", want)
		}
	}
	if strings.Contains(body, "PostThumbnailCard") || strings.Contains(body, "flex flex-wrap justify-around") {
		t.Fatalf("recent posts should not use the old horizontal card grid")
	}
}

func TestIndexRendersTodayWidgetSkeleton(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})
	body := templatetest.Render(t, Index(nil, menuDay))
	for _, want := range []string{
		`id="vandaag"`,
		`hx-get="/vandaag"`,
		`hx-swap="outerHTML"`,
		`hx-trigger="load"`,
		"Vandaag bij Sint Jansbrug",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered index", want)
		}
	}
}
