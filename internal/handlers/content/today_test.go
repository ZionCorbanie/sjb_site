package content

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

type todayTestMenuStore struct {
	menu *store.Menu
}

func (s *todayTestMenuStore) GetMenu(string) *store.Menu { return s.menu }
func (s *todayTestMenuStore) GetMenuRange(int, int) (*[]store.Menu, error) {
	menus := []store.Menu{}
	return &menus, nil
}
func (s *todayTestMenuStore) CreateMenu(*store.Menu) error { return nil }

type todayTestCalendarStore struct {
	store.CalendarStore
	events []store.CalendarItem
	counts map[uint]store.CalendarAttendanceCounts
	limit  int
	err    error
}

func (s *todayTestCalendarStore) GetUpcomingCalendarItems(_ time.Time, limit int) ([]store.CalendarItem, error) {
	s.limit = limit
	if s.err != nil {
		return nil, s.err
	}
	return append([]store.CalendarItem(nil), s.events...), nil
}
func (s *todayTestCalendarStore) GetCalendarAttendanceCounts([]uint) (map[uint]store.CalendarAttendanceCounts, error) {
	return s.counts, nil
}

type todayTestPromoStore struct {
	store.PromoStore
	promos []store.Promo
}

func (s *todayTestPromoStore) GetActivePromos() (*[]store.Promo, error) {
	return &s.promos, nil
}

func TestTodayShowsMenuUpcomingEventsAndPromo(t *testing.T) {
	now := time.Date(2026, 12, 28, 17, 15, 0, 0, time.Local) // Monday
	menuStore := &todayTestMenuStore{menu: &store.Menu{
		ID:    1,
		Name:  "Stamppot",
		Basis: "Aardappelen",
		Vlees: "Worst",
		Vega:  "Champignons",
		Toe:   "Appelmoes",
	}}
	calendarStore := &todayTestCalendarStore{
		events: []store.CalendarItem{
			{
				ID:        1,
				Title:     "Borrel",
				StartDate: time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local),
				Location:  "Sociëteit",
				Group:     &store.Group{ID: 42, Name: "Feestcommissie", Prefix: "Com", GroupType: "commissie"},
			},
			{
				ID:        2,
				Title:     "Ledenvergadering",
				StartDate: time.Date(2026, 12, 29, 19, 0, 0, 0, time.Local),
				Location:  "Achterzaal",
			},
		},
		counts: map[uint]store.CalendarAttendanceCounts{
			1: {Going: 2, Maybe: 1},
		},
	}
	promoStore := &todayTestPromoStore{promos: []store.Promo{{
		ID:    7,
		Title: "Lustrumfeest",
		Image: "/static/img/promo.jpg",
	}}}
	handler := NewTodayHandler(TodayHandlerParams{
		MenuStore:     menuStore,
		CalendarStore: calendarStore,
		PromoStore:    promoStore,
		Now:           func() time.Time { return now },
	})

	rec := httptest.NewRecorder()
	handler.Show(rec, httptest.NewRequest(http.MethodGet, "/vandaag", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="vandaag"`,
		"Vandaag bij SJB",
		"maandag 28 december 2026",
		"Stamppot",
		"Aardappelen",
		"Worst",
		"Champignons",
		"Appelmoes",
		"Vandaag 20:00",
		"Morgen 19:00",
		"Borrel",
		"Com Feestcommissie",
		"2 gaan · 1 misschien",
		`hx-get="/agenda/1/popup"`,
		`hx-get="/vandaag"`,
		`hx-trigger="every 5m"`,
		`hx-get="/promo/7"`,
		"Lustrumfeest",
		"/static/img/promo.jpg",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in today widget, got %s", want, body)
		}
	}
	if calendarStore.limit != 5 {
		t.Fatalf("upcoming events limit = %d, want 5", calendarStore.limit)
	}
	if strings.Contains(body, "In het pand") {
		t.Fatalf("today widget should no longer show the opening status section")
	}
}

func TestTodayShowsClosedStateOnWeekend(t *testing.T) {
	now := time.Date(2026, 12, 27, 11, 0, 0, 0, time.Local) // Sunday
	handler := NewTodayHandler(TodayHandlerParams{
		MenuStore:     &todayTestMenuStore{menu: &store.Menu{Name: "Eettafel gesloten"}},
		CalendarStore: &todayTestCalendarStore{},
		Now:           func() time.Time { return now },
	})

	rec := httptest.NewRecorder()
	handler.Show(rec, httptest.NewRequest(http.MethodGet, "/vandaag", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"zondag 27 december 2026",
		"Geen geplande activiteiten.",
		"geen menu bekend",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in weekend today widget, got %s", want, body)
		}
	}
	if strings.Contains(body, "In het pand") {
		t.Fatalf("today widget should no longer show the opening status section")
	}
}

func TestTodayReturns500OnCalendarError(t *testing.T) {
	handler := NewTodayHandler(TodayHandlerParams{
		MenuStore:     &todayTestMenuStore{menu: &store.Menu{}},
		CalendarStore: &todayTestCalendarStore{err: errors.New("database down")},
	})
	rec := httptest.NewRecorder()
	handler.Show(rec, httptest.NewRequest(http.MethodGet, "/vandaag", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}
