package pages

import (
	"strings"
	"testing"

	"sjb_site/internal/templates/templatetest"
)

func TestMemberWebshopPageShowsUnderConstructionMessage(t *testing.T) {
	body := templatetest.Render(t, MemberWebshopPage())
	for _, want := range []string{
		"Webshop in aanbouw",
		"De webshop wordt later toegevoegd.",
		"Terug naar het ledenportaal",
		`href="/leden"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in webshop page, got %s", want, body)
		}
	}
	for _, forbidden := range []string{
		"Zo bestel je",
		"Verenigingsshirt en polo",
		"Bestelrondes",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("webshop page should not show old shop content %q", forbidden)
		}
	}
}
