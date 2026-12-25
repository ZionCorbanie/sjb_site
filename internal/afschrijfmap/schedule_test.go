package afschrijfmap

import (
	"testing"
	"time"
)

func TestOperationalDateUsesTenAmBoundary(t *testing.T) {
	location := Location()
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{name: "before ten belongs to previous day", now: time.Date(2026, 12, 25, 9, 59, 0, 0, location), want: "2026-12-24"},
		{name: "at ten starts new day", now: time.Date(2026, 12, 25, 10, 0, 0, 0, location), want: "2026-12-25"},
		{name: "late evening is same day", now: time.Date(2026, 12, 25, 23, 30, 0, 0, location), want: "2026-12-25"},
		{name: "after midnight still previous borrelavond", now: time.Date(2026, 12, 26, 1, 30, 0, 0, location), want: "2026-12-25"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CurrentOperationalDate(tc.now); got != tc.want {
				t.Fatalf("CurrentOperationalDate() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSlotLabelsWrapAtTenInTheMorning(t *testing.T) {
	checks := map[int]string{
		0:  "10:00",
		2:  "11:00",
		14: "17:00",
		28: "00:00",
		30: "01:00",
		24: "22:00",
		48: "10:00",
	}
	for slot, want := range checks {
		if got := SlotLabel(slot); got != want {
			t.Fatalf("SlotLabel(%d) = %q, want %q", slot, got, want)
		}
	}
	if got := SlotRangeLabel(24, 32); got != "22:00 – 02:00" {
		t.Fatalf("SlotRangeLabel(24, 32) = %q", got)
	}
}

func TestValidateSlotRange(t *testing.T) {
	for _, tc := range []struct {
		start, end int
		ok         bool
	}{
		{0, 1, true},
		{47, 48, true},
		{0, 48, true},
		{0, 0, false},
		{2, 1, false},
		{-1, 2, false},
		{48, 49, false},
		{48, 48, false},
	} {
		err := ValidateSlotRange(tc.start, tc.end)
		if tc.ok && err != nil {
			t.Fatalf("ValidateSlotRange(%d,%d) unexpected error: %v", tc.start, tc.end, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("ValidateSlotRange(%d,%d) expected error", tc.start, tc.end)
		}
	}
}

func TestRecurrenceDates(t *testing.T) {
	weekly, err := RecurrenceDates("2026-12-25", RecurrenceWeekly, "2027-01-15")
	if err != nil {
		t.Fatalf("weekly recurrence: %v", err)
	}
	wantWeekly := []string{"2026-12-25", "2027-01-01", "2027-01-08", "2027-01-15"}
	if len(weekly) != len(wantWeekly) {
		t.Fatalf("weekly dates = %v, want %v", weekly, wantWeekly)
	}
	for i := range wantWeekly {
		if weekly[i] != wantWeekly[i] {
			t.Fatalf("weekly dates = %v, want %v", weekly, wantWeekly)
		}
	}

	single, err := RecurrenceDates("2026-12-25", RecurrenceNone, "")
	if err != nil || len(single) != 1 || single[0] != "2026-12-25" {
		t.Fatalf("single dates = %v err=%v", single, err)
	}
	weekdays, err := RecurrenceDates("2026-12-25", RecurrenceWeekdays, "2026-12-29")
	if err != nil {
		t.Fatalf("weekday recurrence: %v", err)
	}
	wantWeekdays := []string{"2026-12-25", "2026-12-28", "2026-12-29"}
	if len(weekdays) != len(wantWeekdays) {
		t.Fatalf("weekday dates = %v, want %v", weekdays, wantWeekdays)
	}
	for i := range wantWeekdays {
		if weekdays[i] != wantWeekdays[i] {
			t.Fatalf("weekday dates = %v, want %v", weekdays, wantWeekdays)
		}
	}
	if _, err := RecurrenceDates("2026-12-25", RecurrenceWeekly, ""); err == nil {
		t.Fatalf("expected error without until date")
	}
	if _, err := RecurrenceDates("2026-12-25", RecurrenceDaily, "2028-01-01"); err == nil {
		t.Fatalf("expected error for period longer than a year")
	}
}
