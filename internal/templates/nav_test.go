package templates

import (
	"bytes"
	"context"
	"html"
	"strings"
	"testing"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
)

func TestWebalmanakNavIncludesBarploegenAndOnderverenigingen(t *testing.T) {
	expected := map[string]string{
		"Barploegen":        "/webalmanak/barploeg",
		"Onderverenigingen": "/webalmanak/ondervereniging",
		"Disputen":          "/webalmanak/dispuut",
	}
	for _, item := range webalmanakDrop {
		if link, ok := expected[item.name]; ok {
			if item.link != link {
				t.Fatalf("expected %q to link to %q, got %q", item.name, link, item.link)
			}
			delete(expected, item.name)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("expected Webalmanak navigation to include %+v", expected)
	}
}

func renderNav(t *testing.T, user *store.User) string {
	t.Helper()
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	var output bytes.Buffer
	if err := nav().Render(ctx, &output); err != nil {
		t.Fatalf("render nav: %v", err)
	}
	return output.String()
}

func TestMobileNavUsesAnimatedDrawerState(t *testing.T) {
	body := renderNav(t, nil)
	for _, want := range []string{
		`data-nav-overlay`,
		`data-nav-drawer`,
		`data-open="false"`,
		`mobile-nav-overlay`,
		`mobile-nav-drawer`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("mobile nav does not contain %q", want)
		}
	}
}

func TestMediaNavIsInternalOnlyAndHasBothSubsections(t *testing.T) {
	public := renderNav(t, nil)
	if strings.Contains(public, `href="/media`) {
		t.Fatalf("public navigation must not expose media routes: %s", public)
	}

	internal := html.UnescapeString(renderNav(t, &store.User{ID: 1, UserType: "lid"}))
	for _, want := range []string{
		`href="/media"`,
		"Foto's (en video's)",
		`href="/media/fotos"`,
		"Muziek",
		`href="/media/muziek"`,
		`href="/leden/woonkaart"`,
		"Woonkaart",
	} {
		if !strings.Contains(internal, want) {
			t.Fatalf("internal navigation does not contain %q", want)
		}
	}
}

func TestPrintPortalLinkIsInternalOnlyAndOpensInNewTab(t *testing.T) {
	public := html.UnescapeString(renderNav(t, nil))
	if strings.Contains(public, `href="https://print.sintjansbrug.nl"`) || strings.Contains(public, "Printportaal") {
		t.Fatalf("public navigation must not expose the print portal: %s", public)
	}

	internal := html.UnescapeString(renderNav(t, &store.User{ID: 1, UserType: "lid"}))
	for _, want := range []string{
		"Printportaal",
		`href="https://print.sintjansbrug.nl"`,
		`target="_blank"`,
		`rel="noopener noreferrer"`,
	} {
		if !strings.Contains(internal, want) {
			t.Fatalf("internal navigation does not contain %q", want)
		}
	}
	if strings.Contains(internal, `href="/leden/print"`) {
		t.Fatalf("internal navigation should link directly to the print portal, not to an intermediate page")
	}
}

func TestNotificationBadgeTargetsItselfAndPopupTargetsPopup(t *testing.T) {
	body := html.UnescapeString(renderNav(t, &store.User{ID: 1, UserType: "lid"}))
	if count := strings.Count(body, `hx-get="/meldingen/teller" hx-target="this"`); count != 3 {
		t.Fatalf("expected 3 notification badge loaders targeting themselves, got %d: %s", count, body)
	}
	if !strings.Contains(body, `id="notification-popup"`) {
		t.Fatalf("expected notification popup container")
	}
	if strings.Count(body, `hx-get="/meldingen/popup" hx-target="#notification-popup"`) != 2 {
		t.Fatalf("expected desktop and mobile notification toggles to target the popup")
	}
}
