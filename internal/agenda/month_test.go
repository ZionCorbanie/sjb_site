package agenda

import (
	"testing"
	"time"

	"sjb_site/internal/store"
)

func TestParseMonthSelection(t *testing.T) {
	fallback := time.Date(2026, time.December, 28, 12, 0, 0, 0, time.Local)
	cases := []struct {
		name      string
		yearRaw   string
		monthRaw  string
		wantYear  int
		wantMonth time.Month
	}{
		{name: "fallback", wantYear: 2026, wantMonth: time.December},
		{name: "separate fields", yearRaw: "2027", monthRaw: "2", wantYear: 2027, wantMonth: time.February},
		{name: "combined month", monthRaw: "2025-07", wantYear: 2025, wantMonth: time.July},
		{name: "invalid keeps fallback", yearRaw: "nope", monthRaw: "13", wantYear: 2026, wantMonth: time.December},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			year, month := ParseMonthSelection(tc.yearRaw, tc.monthRaw, fallback)
			if year != tc.wantYear || month != tc.wantMonth {
				t.Fatalf("ParseMonthSelection(%q, %q) = %d-%d, want %d-%d", tc.yearRaw, tc.monthRaw, year, month, tc.wantYear, tc.wantMonth)
			}
		})
	}
}

func TestMonthGridRangeStartsOnMonday(t *testing.T) {
	start, end := MonthGridRange(2026, time.December, time.Local)
	if start.Format("2006-01-02") != "2026-11-30" || start.Weekday() != time.Monday {
		t.Fatalf("unexpected grid start: %v (%s)", start, start.Weekday())
	}
	if end.Format("2006-01-02") != "2027-01-04" || end.Weekday() != time.Monday {
		t.Fatalf("unexpected grid end: %v (%s)", end, end.Weekday())
	}
	if days := int(end.Sub(start).Hours()/24) % 7; days != 0 {
		t.Fatalf("grid range should contain whole weeks, got %d trailing days", days)
	}
}

func TestEventOverlapsUsesFallbackEnd(t *testing.T) {
	start := time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local)
	event := store.CalendarItem{StartDate: start}
	if !EventOverlaps(event, start, start.Add(30*time.Minute)) {
		t.Fatalf("missing end should fall back to one hour")
	}
	if EventOverlaps(event, start.Add(2*time.Hour), start.Add(3*time.Hour)) {
		t.Fatalf("event should not overlap later range")
	}
}
