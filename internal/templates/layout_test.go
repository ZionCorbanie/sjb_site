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

func TestDocumentHeadDefersGlobalScriptsAndSkipsPageSpecificBundles(t *testing.T) {
	body := templatetest.Render(t, documentHead("Test"))
	for _, script := range []string{
		"/static/script/htmx.min.js",
		"/static/script/response-targets.min.js",
		"/static/script/ui.js",
		"/static/script/popup.js",
		"/static/script/sweetalert2.min.js",
		"/static/script/alert.js",
		"/static/script/afschrijfmap.js",
	} {
		if !strings.Contains(body, `src="`+script+`" defer`) {
			t.Fatalf("expected deferred script %q in document head, got %s", script, body)
		}
	}
	for _, pageSpecific := range []string{
		"/static/script/prikbord.js",
		"/static/script/music.js",
		"/static/script/leaflet.js",
		"/static/script/woonkaart.js",
	} {
		if strings.Contains(body, pageSpecific) {
			t.Fatalf("page-specific script %q should not be loaded globally", pageSpecific)
		}
	}
}
