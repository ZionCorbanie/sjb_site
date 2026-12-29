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

func TestIndexRendersPhotoWidgetInsteadOfQuote(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})

	body := templatetest.Render(t, Index(nil, menuDay))
	for _, want := range []string{
		`id="fotowidget"`,
		`hx-get="/fotowidget"`,
		`hx-trigger="load"`,
		"Foto van de dag",
		`id="media-viewer"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered index", want)
		}
	}
	if strings.Contains(body, "Quote van de week") {
		t.Fatalf("quote widget should be replaced by the photo widget")
	}
}

func TestIndexRendersPromoSkeletonMatchingLoadedWidth(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})
	body := templatetest.Render(t, Index(nil, menuDay))
	for _, want := range []string{
		`id="prikbord"`,
		`md:w-80`,
		`hx-target-error="#prikbord"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in promo skeleton", want)
		}
	}
	if strings.Contains(body, `id="prikbord" class="mb-5 h-80 w-100`) {
		t.Fatalf("promo skeleton should not use the wide w-100 placeholder")
	}
}

func TestIndexRendersRecentPostsWithListCards(t *testing.T) {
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
		`class="flex flex-col gap-5"`,
		`px-5 lg:px-10`,
		`class="flex flex-col md:flex-row"`,
		`md:w-64`,
		"Lees verder",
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
	if strings.Contains(body, `class="flex flex-col gap-4 p-4 sm:flex-row sm:items-start"`) {
		t.Fatalf("recent posts should not use the old preview card")
	}
}

func TestIndexDoesNotShowTodayWidget(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})
	body := templatetest.Render(t, Index(nil, menuDay))
	if strings.Contains(body, `id="vandaag"`) || strings.Contains(body, `hx-get="/vandaag"`) {
		t.Fatalf("homepage should not render the today widget")
	}
}

func TestDefaultSidebarIncludesTodayWidget(t *testing.T) {
	body := templatetest.Render(t, DefaultSidebar())
	for _, want := range []string{
		`id="vandaag"`,
		`hx-get="/vandaag"`,
		`hx-swap="outerHTML"`,
		`hx-trigger="load"`,
		"Vandaag bij SJB",
		`id="poll" class="flex w-full flex-col items-center bg-primary px-2"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in default sidebar", want)
		}
	}
	if strings.Contains(body, `id="poll" class="flex h-full`) {
		t.Fatalf("sidebar poll should not stretch to the full sidebar height")
	}
}

func TestIndexWithUpdatesRendersUpdatesAndEmptyState(t *testing.T) {
	menuDay := menu.MenuDay(&store.Menu{})
	updates := []store.SiteUpdate{
		{Kind: store.UpdateKindPost, Title: "Lustrumnieuws", URL: "/post/9", Date: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)},
		{Kind: store.UpdateKindAlbum, Title: "Feestavond", URL: "/media/fotos/3", Date: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)},
	}
	body := templatetest.Render(t, IndexWithUpdates(nil, menuDay, updates, true))
	for _, want := range []string{
		`id="sinds-laatste-bezoek"`,
		"Sinds je laatste bezoek",
		"Lustrumnieuws",
		`href="/post/9"`,
		"Feestavond",
		`href="/media/fotos/3"`,
		"Nieuw bericht",
		"Nieuw fotoalbum",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered updates widget", want)
		}
	}

	empty := templatetest.Render(t, IndexWithUpdates(nil, menuDay, nil, true))
	if strings.Contains(empty, "sinds-laatste-bezoek") || strings.Contains(empty, "Je bent helemaal bij") {
		t.Fatalf("did not expect updates widget without updates")
	}

	hidden := templatetest.Render(t, Index(nil, menuDay))
	if strings.Contains(hidden, "Sinds je laatste bezoek") {
		t.Fatalf("did not expect updates widget without showUpdates")
	}
}
