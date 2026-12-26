package templates

import (
	"strings"
	"testing"

	"sjb_site/internal/templates/templatetest"
)

func TestDocumentHeadDoesNotLoadTurnstileGlobally(t *testing.T) {
	body := strings.ToLower(templatetest.Render(t, documentHead("Test")))
	for _, forbidden := range []string{"challenges.cloudflare.com", "turnstile", "cf-turnstile"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("global document head must not include %q", forbidden)
		}
	}
}
