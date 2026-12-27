package webalmanak

import (
	"strings"
	"testing"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func TestSidebarsIncludeTodayWidget(t *testing.T) {
	userSidebar := templatetest.Render(t, SidebarUser())
	groups := []store.Group{{ID: 1, Name: "Feestcommissie"}}
	groupSidebar := templatetest.Render(t, SidebarGroup(&groups, "Soortgelijke groepen"))

	for name, body := range map[string]string{"user": userSidebar, "group": groupSidebar} {
		for _, want := range []string{`id="vandaag"`, `hx-get="/vandaag"`, "Vandaag bij SJB"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s sidebar: expected %q in rendered sidebar", name, want)
			}
		}
	}
}

func TestSidebarUserUsesCompactMemberList(t *testing.T) {
	cohort := &store.UserCohort{
		Year: 2026,
		Users: []store.User{
			{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"},
			{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser"},
		},
	}
	body := templatetest.Render(t, SidebarUserWithMembers(cohort.Users))
	for _, want := range []string{
		`id="sidebar-leden"`,
		`hx-post="/webalmanak/leden"`,
		`hx-target="#sidebar-leden"`,
		"compact",
		"max-h-80",
		"Willekeurige leden", "Andere leden",
		"Emma Smit",
		`href="/webalmanak/leden/7"`,
		"Daan Visser",
		`href="/webalmanak/leden/8"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in compact sidebar member list", want)
		}
	}
	if strings.Contains(body, "grid-cols-3") || strings.Contains(body, "data-collapsible") {
		t.Fatalf("sidebar should not render the large directory grid")
	}
}
