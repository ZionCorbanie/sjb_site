package promo

import (
	"testing"
	"time"

	"sjb_site/internal/store"
)

func mustParseDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatalf("invalid test date %q: %v", value, err)
	}
	return parsed
}

func TestPromoDateRange(t *testing.T) {
	promo := store.Promo{
		StartDate: mustParseDate(t, "2026-12-17"),
		EndDate:   mustParseDate(t, "2026-12-25"),
	}
	if got := promoDateRange(promo); got != "17-12-2026 t/m 25-12-2026" {
		t.Fatalf("unexpected date range %q", got)
	}
}

func TestPromoStatusLabel(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	promo := store.Promo{StartDate: start, EndDate: end}

	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"gepland", start.Add(-time.Second), "Gepland"},
		{"actief aan de start", start, "Actief"},
		{"actief", start.Add(48 * time.Hour), "Actief"},
		{"actief aan het eind", end, "Actief"},
		{"afgelopen", end.Add(time.Second), "Afgelopen"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := promoStatusLabel(promo, tc.now); got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}
}

func TestAdminPromoListSortsByStatusThenStartDate(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	promos := []store.Promo{
		{ID: 1, Title: "Oud", StartDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 2, Title: "Actief oud", StartDate: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)},
		{ID: 3, Title: "Gepland", StartDate: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)},
		{ID: 4, Title: "Actief nieuw", StartDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)},
		{ID: 5, Title: "Actief nieuw 2", StartDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)},
	}

	list := adminPromoList(&promos, now)
	got := make([]uint, len(list))
	for i, promo := range list {
		got[i] = promo.ID
	}
	want := []uint{5, 4, 2, 3, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected order %v, got %v", want, got)
		}
	}

	if len(promos) != 5 || promos[0].ID != 1 {
		t.Fatalf("expected original slice not to be mutated, got %+v", promos)
	}
}

func TestAdminPromoInactiveCountOnlyCountsEnded(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	promos := []store.Promo{
		{ID: 1, StartDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 2, StartDate: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)},
		{ID: 3, StartDate: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)},
	}

	if got := adminPromoInactiveCount(&promos, now); got != 1 {
		t.Fatalf("expected 1 inactive promo, got %d", got)
	}
	if got := adminPromoInactiveCount(nil, now); got != 0 {
		t.Fatalf("expected 0 inactive promos for nil slice, got %d", got)
	}
}
