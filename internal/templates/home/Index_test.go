package home

import (
	"strings"
	"testing"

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
