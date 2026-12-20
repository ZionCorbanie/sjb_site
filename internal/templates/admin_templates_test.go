package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"

	"github.com/a-h/templ"
)

func renderTemplateComponent(t *testing.T, component templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := component.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render component: %v", err)
	}
	return buf.String()
}

func TestAdminPollsEmptyState(t *testing.T) {
	body := renderTemplateComponent(t, AdminPolls(nil))

	if !strings.Contains(body, "Polls beheren") {
		t.Fatalf("expected page header in rendered admin polls")
	}
	if !strings.Contains(body, "Nog geen polls aangemaakt.") {
		t.Fatalf("expected empty state in rendered admin polls")
	}
	if !strings.Contains(body, `hx-post="/admin/poll"`) {
		t.Fatalf("expected create form in rendered admin polls")
	}
}

func TestAdminPromosCleanupButtonOnlyWithExpiredPromos(t *testing.T) {
	now := time.Now()
	active := []store.Promo{
		{ID: 1, Title: "Actieve promo", StartDate: now.Add(-24 * time.Hour), EndDate: now.Add(24 * time.Hour)},
	}
	body := renderTemplateComponent(t, AdminPromos(&active))
	if strings.Contains(body, "Inactieve promo's verwijderen") {
		t.Fatalf("did not expect inactive cleanup button without expired promos")
	}
	if !strings.Contains(body, "Actieve promo") {
		t.Fatalf("expected active promo in rendered admin promos")
	}

	withExpired := append(active, store.Promo{
		ID:        2,
		Title:     "Verlopen promo",
		StartDate: now.Add(-72 * time.Hour),
		EndDate:   now.Add(-24 * time.Hour),
	})
	body = renderTemplateComponent(t, AdminPromos(&withExpired))
	if !strings.Contains(body, "Inactieve promo's verwijderen") {
		t.Fatalf("expected inactive cleanup button with expired promos")
	}
	if !strings.Contains(body, "Verlopen promo") || !strings.Contains(body, "Afgelopen") {
		t.Fatalf("expected expired promo and status in rendered admin promos")
	}
}

func TestAdminDashboardIncludesSjaarschResetButton(t *testing.T) {
	body := renderTemplateComponent(t, Admin(nil, nil, nil, store.AdminStats{}))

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

func TestIndexRendersDailySjaarschAndEmptyState(t *testing.T) {
	sjaarsch := &store.User{
		ID:        8,
		Username:  "daan.visser",
		FirstName: "Daan",
		LastName:  "Visser",
		Image:     "/static/uploads/user/daan.jpg",
	}
	jaarclub := &store.Group{ID: 20, Name: "De Jonge Honden", GroupType: "jaarclub"}
	menu := MenuDay(&store.Menu{})

	body := renderTemplateComponent(t, Index(sjaarsch, jaarclub, nil, menu))
	for _, want := range []string{
		"Sjaarsch van de dag",
		"Daan Visser",
		"Jaarclub: De Jonge Honden",
		`href="/webalmanak/leden/8"`,
		"/static/uploads/user/daan.jpg",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered index", want)
		}
	}
	if strings.Contains(body, "JC incest") {
		t.Fatalf("did not expect JC incest placeholder in rendered index")
	}

	usernameOnly := &store.User{ID: 9, Username: "alleen.username"}
	body = renderTemplateComponent(t, Index(usernameOnly, nil, nil, menu))
	if !strings.Contains(body, "alleen.username") || !strings.Contains(body, "/static/img/placeholder-150x150.png") {
		t.Fatalf("expected username and placeholder image fallback in rendered index")
	}
	if strings.Contains(body, "Jaarclub:") {
		t.Fatalf("did not expect jaarclub label when member has no jaarclub")
	}

	emptyBody := renderTemplateComponent(t, Index(nil, nil, nil, menu))
	if !strings.Contains(emptyBody, "Geen sjaarsch van de dag gevonden") {
		t.Fatalf("expected empty state in rendered index")
	}
	if strings.Contains(emptyBody, `/webalmanak/leden/`) {
		t.Fatalf("did not expect profile link for empty daily sjaarsch")
	}
}
