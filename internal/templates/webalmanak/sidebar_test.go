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
		for _, want := range []string{`id="vandaag"`, `hx-get="/vandaag"`, "Vandaag bij Sint Jansbrug"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s sidebar: expected %q in rendered sidebar", name, want)
			}
		}
	}
}
