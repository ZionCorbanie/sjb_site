package beer

import (
	"testing"
	"time"
)

func TestBusinessDateUsesKassadagBoundaryAtTenAmsterdam(t *testing.T) {
	loc := Amsterdam()

	cases := []struct {
		name string
		at   time.Time
		want string
	}{
		{
			name: "just before ten belongs to previous day",
			at:   time.Date(2026, 12, 21, 9, 59, 59, 0, loc),
			want: "2026-12-20",
		},
		{
			name: "at ten belongs to same day",
			at:   time.Date(2026, 12, 21, 10, 0, 0, 0, loc),
			want: "2026-12-21",
		},
		{
			name: "midnight belongs to previous day",
			at:   time.Date(2026, 12, 21, 0, 0, 0, 0, loc),
			want: "2026-12-20",
		},
		{
			name: "late evening belongs to same day",
			at:   time.Date(2026, 12, 21, 23, 59, 0, 0, loc),
			want: "2026-12-21",
		},
		{
			name: "UTC input is converted to Amsterdam time",
			at:   time.Date(2026, 12, 21, 8, 59, 0, 0, time.UTC),
			want: "2026-12-20",
		},
		{
			name: "UTC ten o'clock in winter is 11:00 Amsterdam",
			at:   time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
			want: "2026-12-21",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BusinessDate(tc.at)
			if got.Format(dateLayout) != tc.want {
				t.Fatalf("BusinessDate(%s) = %s, want %s", tc.at, got.Format(dateLayout), tc.want)
			}
			if got.Location() != time.UTC {
				t.Fatalf("expected UTC date-only value, got %v", got.Location())
			}
		})
	}
}

func TestBusinessDateAcrossDSTTransitions(t *testing.T) {
	loc := Amsterdam()

	// Spring forward: 2026-03-29 02:00 CET -> 03:00 CEST.
	beforeTen := time.Date(2026, 3, 29, 9, 30, 0, 0, loc)
	if got := BusinessDate(beforeTen).Format(dateLayout); got != "2026-03-28" {
		t.Fatalf("expected morning before ten on DST day to belong to previous day, got %s", got)
	}
	afterTen := time.Date(2026, 3, 29, 10, 0, 0, 0, loc)
	if got := BusinessDate(afterTen).Format(dateLayout); got != "2026-03-29" {
		t.Fatalf("expected 10:00 on DST day to belong to same day, got %s", got)
	}

	// Fall back: 2026-10-25 03:00 CEST -> 02:00 CET.
	early := time.Date(2026, 10, 25, 1, 30, 0, 0, loc)
	if got := BusinessDate(early).Format(dateLayout); got != "2026-10-24" {
		t.Fatalf("expected early DST fall-back morning to belong to previous day, got %s", got)
	}
	lateMorning := time.Date(2026, 10, 25, 9, 59, 0, 0, loc)
	if got := BusinessDate(lateMorning).Format(dateLayout); got != "2026-10-24" {
		t.Fatalf("expected 09:59 on DST fall-back day to belong to previous day, got %s", got)
	}
}

func TestBusinessDayBoundsHandleDSTDays(t *testing.T) {
	loc := Amsterdam()

	start, end := BusinessDayBounds(time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC))
	if start.In(loc).Format("2006-01-02 15:04 -07:00") != "2026-03-28 10:00 +01:00" {
		t.Fatalf("unexpected spring start: %s", start.In(loc))
	}
	if end.In(loc).Format("2006-01-02 15:04 -07:00") != "2026-03-29 10:00 +02:00" {
		t.Fatalf("unexpected spring end: %s", end.In(loc))
	}
	if got := end.Sub(start); got != 23*time.Hour {
		t.Fatalf("spring kassadag should be 23 hours, got %v", got)
	}

	start, end = BusinessDayBounds(time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC))
	if start.In(loc).Format("2006-01-02 15:04 -07:00") != "2026-10-24 10:00 +02:00" {
		t.Fatalf("unexpected autumn start: %s", start.In(loc))
	}
	if end.In(loc).Format("2006-01-02 15:04 -07:00") != "2026-10-25 10:00 +01:00" {
		t.Fatalf("unexpected autumn end: %s", end.In(loc))
	}
	if got := end.Sub(start); got != 25*time.Hour {
		t.Fatalf("autumn kassadag should be 25 hours, got %v", got)
	}

	// Normal day is exactly 24 hours and starts at 10:00 local time.
	start, end = BusinessDayBounds(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	if start.In(loc).Hour() != 10 || end.In(loc).Hour() != 10 {
		t.Fatalf("expected bounds at 10:00 local, got %s and %s", start.In(loc), end.In(loc))
	}
	if got := end.Sub(start); got != 24*time.Hour {
		t.Fatalf("normal kassadag should be 24 hours, got %v", got)
	}
}

func TestLatestClosedDayAndRecentClosedDays(t *testing.T) {
	loc := Amsterdam()

	beforeTen := time.Date(2026, 12, 21, 9, 59, 0, 0, loc)
	if got := LatestClosedDay(beforeTen).Format(dateLayout); got != "2026-12-19" {
		t.Fatalf("before ten latest closed day = %s, want 2026-12-19", got)
	}
	atTen := time.Date(2026, 12, 21, 10, 0, 0, 0, loc)
	if got := LatestClosedDay(atTen).Format(dateLayout); got != "2026-12-20" {
		t.Fatalf("at ten latest closed day = %s, want 2026-12-20", got)
	}

	days := RecentClosedDays(atTen, 3)
	if len(days) != 3 {
		t.Fatalf("expected 3 days, got %d", len(days))
	}
	want := []string{"2026-12-20", "2026-12-19", "2026-12-18"}
	for i, expected := range want {
		if got := days[i].Format(dateLayout); got != expected {
			t.Fatalf("day %d = %s, want %s", i, got, expected)
		}
	}
	if got := RecentClosedDays(atTen, 0); len(got) != 0 {
		t.Fatalf("expected no days for count 0, got %v", got)
	}
	if got := RecentClosedDays(atTen, -2); len(got) != 0 {
		t.Fatalf("expected no days for negative count, got %v", got)
	}
}

func TestParseInputDateAndDisplayFormat(t *testing.T) {
	dutch, err := ParseInputDate("05-12-2026")
	if err != nil {
		t.Fatalf("ParseInputDate Dutch: %v", err)
	}
	iso, err := ParseInputDate("2026-12-05")
	if err != nil {
		t.Fatalf("ParseInputDate ISO: %v", err)
	}
	if FormatDate(dutch) != "2026-12-05" || !dutch.Equal(iso) {
		t.Fatalf("unexpected parsed dates: dutch=%v iso=%v", dutch, iso)
	}
	if got := FormatDisplayDate(dutch); got != "05-12-2026" {
		t.Fatalf("FormatDisplayDate = %q", got)
	}
	for _, raw := range []string{"", "31-02-2026", "2026/12/05"} {
		if _, err := ParseInputDate(raw); err == nil {
			t.Fatalf("expected ParseInputDate(%q) to fail", raw)
		}
	}
}

func TestParseFormatAndNormalizeDate(t *testing.T) {
	parsed, err := ParseDate("2026-12-21")
	if err != nil {
		t.Fatalf("ParseDate: %v", err)
	}
	if parsed.Location() != time.UTC || parsed.Hour() != 0 || parsed.Minute() != 0 {
		t.Fatalf("expected UTC midnight, got %v", parsed)
	}
	if got := FormatDate(parsed); got != "2026-12-21" {
		t.Fatalf("FormatDate = %q", got)
	}

	for _, raw := range []string{"", "2026-13-01", "21-12-2026", "2026-12-21T00:00:00Z"} {
		if _, err := ParseDate(raw); err == nil {
			t.Fatalf("expected ParseDate(%q) to fail", raw)
		}
	}

	local := time.Date(2026, 12, 21, 15, 30, 0, 0, Amsterdam())
	normalized := NormalizeDate(local)
	if normalized.Location() != time.UTC || normalized.Format("2006-01-02 15:04:05") != "2026-12-21 00:00:00" {
		t.Fatalf("unexpected normalized date %v", normalized)
	}
}

func TestDaysBetweenIsInclusive(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	days := DaysBetween(from, to)
	if len(days) != 3 {
		t.Fatalf("expected 3 days, got %d", len(days))
	}
	for i, want := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
		if got := days[i].Format(dateLayout); got != want {
			t.Fatalf("day %d = %s, want %s", i, got, want)
		}
	}

	single := DaysBetween(from, from)
	if len(single) != 1 || single[0].Format(dateLayout) != "2026-12-01" {
		t.Fatalf("expected single-day range, got %v", single)
	}
	if got := DaysBetween(to, from); len(got) != 0 {
		t.Fatalf("expected reversed range to be empty, got %v", got)
	}
}

func TestCentsFromAmountRoundsToWholeCents(t *testing.T) {
	cases := []struct {
		amount float64
		want   int64
	}{
		{0, 0},
		{1.23, 123},
		{12.5, 1250},
		{-0.05, -5},
		{-4.2, -420},
	}
	for _, tc := range cases {
		if got := centsFromAmount(tc.amount); got != tc.want {
			t.Fatalf("centsFromAmount(%v) = %d, want %d", tc.amount, got, tc.want)
		}
	}
}
