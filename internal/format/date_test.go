package format

import (
	"testing"
	"time"
)

func TestDutchDateLabels(t *testing.T) {
	friday := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC)
	sunday := time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		date  time.Time
		short string
		long  string
		day   string
	}{
		{"friday", friday, "vr 25 dec", "vrijdag 25 december 2026", "vr 25"},
		{"sunday", sunday, "zo 20 dec", "zondag 20 december 2026", "zo 20"},
		{"new year", time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), "vr 1 jan", "vrijdag 1 januari 2027", "vr 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DateShortNL(tc.date); got != tc.short {
				t.Fatalf("DateShortNL() = %q, want %q", got, tc.short)
			}
			if got := DateLongNL(tc.date); got != tc.long {
				t.Fatalf("DateLongNL() = %q, want %q", got, tc.long)
			}
			if got := DateCompactNL(tc.date); got != tc.day {
				t.Fatalf("DateCompactNL() = %q, want %q", got, tc.day)
			}
		})
	}
}

func TestDutchMonthLabels(t *testing.T) {
	december := time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC)
	if got := MonthNameNL(december.Month()); got != "december" {
		t.Fatalf("MonthNameNL() = %q, want december", got)
	}
	if got := MonthYearNL(december); got != "december 2026" {
		t.Fatalf("MonthYearNL() = %q, want december 2026", got)
	}
	if got := MonthNameNL(time.Month(13)); got != "" {
		t.Fatalf("MonthNameNL(invalid) = %q, want empty", got)
	}
}
