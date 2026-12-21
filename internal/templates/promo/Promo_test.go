package promo

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func TestAdminPromosCleanupButtonOnlyWithExpiredPromos(t *testing.T) {
	now := time.Now()
	active := []store.Promo{
		{ID: 1, Title: "Actieve promo", StartDate: now.Add(-24 * time.Hour), EndDate: now.Add(24 * time.Hour)},
	}
	body := templatetest.Render(t, AdminPromos(&active))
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
	body = templatetest.Render(t, AdminPromos(&withExpired))
	if !strings.Contains(body, "Inactieve promo's verwijderen") {
		t.Fatalf("expected inactive cleanup button with expired promos")
	}
	if !strings.Contains(body, "Verlopen promo") || !strings.Contains(body, "Afgelopen") {
		t.Fatalf("expected expired promo and status in rendered admin promos")
	}
}
