package pages

import (
	"strings"
	"testing"

	"sjb_site/internal/templates/templatetest"
)

func TestPrintPortalPageEmbedsPrintPortalInIframe(t *testing.T) {
	body := templatetest.Render(t, PrintPortalPage())
	for _, want := range []string{
		"Printportaal",
		"Documenten printen",
		"<iframe",
		`src="https://print.sintjansbrug.nl"`,
		`title="Printportaal Sint Jansbrug"`,
		`href="https://print.sintjansbrug.nl"`,
		`target="_blank"`,
		`rel="noopener noreferrer"`,
		`h-[75vh]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in print portal page, got %s", want, body)
		}
	}
}

func TestMemberHubLinksToPrintPortal(t *testing.T) {
	body := templatetest.Render(t, MemberHubPage())
	for _, want := range []string{
		"Printportaal",
		`href="/leden/print"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in member hub, got %s", want, body)
		}
	}
}
