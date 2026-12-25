package admin

import (
	"strings"
	"testing"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func TestAdminDashboardIncludesPasAndBeerLink(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))

	for _, want := range []string{
		`href="/admin/pas"`,
		"Pas en BEER",
		"Beheer debiteurnummers, kassa-accounts en synchronisatie.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin dashboard", want)
		}
	}
}

func TestAdminDashboardIncludesSjaarschResetButton(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))

	for _, want := range []string{
		"Sjaarsch van de dag",
		"Opnieuw schudden",
		`hx-post="/admin/sjaarsch/reset"`,
		`hx-swap="none"`,
		"opnieuw wilt schudden",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin dashboard", want)
		}
	}
	if strings.Contains(body, `hx-post="/admin/sjaarsch/reset" hx-target`) {
		t.Fatalf("reset should not swap a target")
	}
}

func TestAdminDashboardIncludesTestMailButton(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))

	for _, want := range []string{
		"Testmail versturen",
		"Testmail sturen",
		"itb@sintjansbrug.nl",
		`hx-post="/admin/testmail"`,
		`hx-swap="none"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin dashboard", want)
		}
	}
}

func TestAdminDashboardIncludesMediaAlbumLink(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))

	for _, want := range []string{
		`href="/media/beheer"`,
		"Media-albums beheren",
		`href="/media/bromtol/beheer"`,
		"Bromtols beheren",
		"mediaopslag",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin dashboard", want)
		}
	}
}
