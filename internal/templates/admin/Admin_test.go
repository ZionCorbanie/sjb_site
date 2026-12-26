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

func TestAdminDashboardPlacesRolesUnderMembersAndGroups(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))
	membersIndex := strings.Index(body, "Leden en groepen")
	rolesIndex := strings.Index(body, `href="/admin/rollen"`)
	afschrijfmapIndex := strings.Index(body, `href="/admin/afschrijfmap"`)
	formsIndex := strings.Index(body, `href="/formulieren/beheer"`)
	contentIndex := strings.Index(body, ">Content</h2>")
	systemIndex := strings.Index(body, "Systeem")
	if membersIndex < 0 || rolesIndex < 0 || afschrijfmapIndex < 0 || formsIndex < 0 || contentIndex < 0 || systemIndex < 0 {
		t.Fatalf("expected Leden en groepen, Rollen beheren, Afschrijfmap beheren, Formulieren beheren, Content and Systeem in admin dashboard")
	}
	if !(membersIndex < rolesIndex && rolesIndex < contentIndex) {
		t.Fatalf("Rollen beheren should be in the Leden en groepen section: members=%d roles=%d content=%d", membersIndex, rolesIndex, contentIndex)
	}
	if !(membersIndex < afschrijfmapIndex && afschrijfmapIndex < contentIndex) {
		t.Fatalf("Afschrijfmap beheren should be in the Leden en groepen section: members=%d afschrijfmap=%d content=%d", membersIndex, afschrijfmapIndex, contentIndex)
	}
	if !(membersIndex < formsIndex && formsIndex < contentIndex) {
		t.Fatalf("Formulieren beheren should be in the Leden en groepen section: members=%d forms=%d content=%d", membersIndex, formsIndex, contentIndex)
	}
	if !(contentIndex < systemIndex) {
		t.Fatalf("Systeem should come after Content: content=%d system=%d", contentIndex, systemIndex)
	}
	if !strings.Contains(body, "Rollen beheren") {
		t.Fatalf("expected Rollen beheren link label")
	}
}

func TestAdminDashboardIncludesDownloadManagementLink(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))
	for _, want := range []string{`href="/admin/downloads"`, "Downloads beheren", "laatste versie"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin dashboard", want)
		}
	}
}

func TestAdminDashboardIncludesAfschrijfmapManagementLink(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))
	for _, want := range []string{`href="/admin/afschrijfmap"`, "Afschrijfmap beheren", "objecten en blokkades"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered admin dashboard", want)
		}
	}
}

func TestAdminDashboardIncludesMusicManagementLink(t *testing.T) {
	body := templatetest.Render(t, Admin(nil, nil, nil, store.AdminStats{}))
	for _, want := range []string{`href="/admin/muziek"`, "Muziek beheren", "afspeelbare muzieknummers"} {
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
