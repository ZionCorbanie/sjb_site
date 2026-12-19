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
