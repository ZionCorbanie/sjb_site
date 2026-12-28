package calendar

import (
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

func TestNewMonthViewBuildsMondaySundayGridAndEventDetails(t *testing.T) {
	loc := time.Local
	today := time.Date(2026, 12, 28, 12, 0, 0, 0, loc)
	group := &store.Group{ID: 42, Prefix: "Com", Name: "Feestcommissie", GroupType: "commissie"}
	events := []store.CalendarItem{
		{
			ID:        1,
			Title:     "Borrel",
			Location:  "Sociëteit",
			Group:     group,
			StartDate: time.Date(2026, 12, 28, 20, 0, 0, 0, loc),
			EndDate:   time.Date(2026, 12, 28, 23, 0, 0, 0, loc),
		},
		{
			ID:        2,
			Title:     "Feestavond",
			StartDate: time.Date(2026, 12, 22, 21, 0, 0, 0, loc),
			EndDate:   time.Date(2026, 12, 23, 2, 0, 0, 0, loc),
		},
		{
			ID:        3,
			Title:     "Nieuwjaar",
			StartDate: time.Date(2027, 1, 1, 20, 0, 0, 0, loc),
			EndDate:   time.Date(2027, 1, 1, 22, 0, 0, 0, loc),
		},
	}

	view := NewMonthView("/agenda", 2026, time.December, today, events, false, "#agenda-month")
	if view.Title != "december 2026" {
		t.Fatalf("Title = %q, want december 2026", view.Title)
	}
	if view.PrevURL != "/agenda?jaar=2026&maand=11" || view.NextURL != "/agenda?jaar=2027&maand=1" || view.TodayURL != "/agenda" {
		t.Fatalf("unexpected navigation URLs: prev=%q next=%q today=%q", view.PrevURL, view.NextURL, view.TodayURL)
	}
	if len(view.Weeks) == 0 {
		t.Fatalf("expected calendar weeks")
	}
	for _, week := range view.Weeks {
		if len(week) != 7 {
			t.Fatalf("week has %d days, want 7", len(week))
		}
	}
	if view.Weeks[0][0].Date.Weekday() != time.Monday || view.Weeks[0][0].Date.Day() != 30 || view.Weeks[0][0].InMonth {
		t.Fatalf("grid should start on Monday 30 November: %+v", view.Weeks[0][0])
	}
	if len(view.MonthOptions) != 12 || !view.MonthOptions[11].Selected {
		t.Fatalf("unexpected month options: %+v", view.MonthOptions)
	}

	var todayDay, continuationDay, newYearDay *MonthDayView
	for wi := range view.Weeks {
		for di := range view.Weeks[wi] {
			day := &view.Weeks[wi][di]
			switch day.Date.Format("2006-01-02") {
			case "2026-12-28":
				todayDay = day
			case "2026-12-23":
				continuationDay = day
			case "2027-01-01":
				newYearDay = day
			}
		}
	}
	if todayDay == nil || !todayDay.IsToday || !todayDay.InMonth || len(todayDay.Events) != 1 {
		t.Fatalf("unexpected today cell: %+v", todayDay)
	}
	event := todayDay.Events[0]
	if event.TimeLabel != "20:00" || event.PopupURL != "/agenda/1/popup" || event.AdminEditURL != "/admin/agenda/1?jaar=2026&maand=12" {
		t.Fatalf("unexpected event view: %+v", event)
	}
	for _, want := range []string{"Borrel", "20:00–23:00", "Sociëteit", "Com Feestcommissie"} {
		if !strings.Contains(event.Tooltip, want) {
			t.Fatalf("tooltip %q does not contain %q", event.Tooltip, want)
		}
	}
	if continuationDay == nil || len(continuationDay.Events) != 1 || continuationDay.Events[0].TimeLabel != "Vervolg" {
		t.Fatalf("multi-day event should continue on next day: %+v", continuationDay)
	}
	if newYearDay == nil || newYearDay.InMonth || len(newYearDay.Events) != 1 {
		t.Fatalf("adjacent month day should show its event: %+v", newYearDay)
	}

	monthEvents := EventsInMonth(events, 2026, time.December, loc)
	if len(monthEvents) != 2 || monthEvents[0].ID != 2 || monthEvents[1].ID != 1 {
		t.Fatalf("unexpected December events: %+v", monthEvents)
	}
}
