package pages

import (
	"strings"
	"testing"

	"sjb_site/internal/templates/templatetest"
)

func TestMemberHubLinksToPrintPortalInNewTab(t *testing.T) {
	body := templatetest.Render(t, MemberHubPage())
	for _, want := range []string{
		"Printportaal",
		`href="https://print.sintjansbrug.nl"`,
		`target="_blank"`,
		`rel="noopener noreferrer"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in member hub, got %s", want, body)
		}
	}
	if strings.Contains(body, `href="/leden/print"`) || strings.Contains(body, "<iframe") {
		t.Fatalf("member hub should link directly to the print portal without an intermediate page or iframe")
	}
}
