package menu

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func TestMenuDayKeepsControlsPinnedForLoadedAndEmptyMenus(t *testing.T) {
	date := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	loaded := templatetest.Render(t, MenuDay(&store.Menu{
		ID:    1,
		Date:  date,
		Name:  "Stamppot",
		Basis: "Aardappel",
		Vlees: "Worst",
		Vega:  "Gehakt",
		Toe:   "Vla",
	}))
	empty := templatetest.Render(t, MenuDay(&store.Menu{
		ID:   2,
		Date: date,
		Name: "Eettafel gesloten",
	}))

	const controls = `class="mx-2 mb-3 mt-auto flex w-full items-center justify-center"`
	for name, body := range map[string]string{"loaded": loaded, "empty": empty} {
		if !strings.Contains(body, controls) {
			t.Fatalf("%s menu should pin the day controls with the same layout: %s", name, body)
		}
		if !strings.Contains(body, `hx-target-error="#menu"`) {
			t.Fatalf("%s menu should route error responses back to the menu widget", name)
		}
	}
	if !strings.Contains(empty, "Geen menu beschikbaar.") {
		t.Fatalf("expected empty menu message: %s", empty)
	}
}

func TestMenuErrorRendersSameCardShell(t *testing.T) {
	body := templatetest.Render(t, MenuError("Ongeldig menu."))
	for _, want := range []string{`id="menu"`, "Menu: ", "Onbekend", "Ongeldig menu.", "Weekmenu bekijken"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in menu error state, got %s", want, body)
		}
	}
}
