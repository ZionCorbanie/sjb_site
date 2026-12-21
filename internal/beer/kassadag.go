package beer

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	KassadagStartHour = 10
	dateLayout        = "2006-01-02"
)

var amsterdamLocation = loadAmsterdam()

func loadAmsterdam() *time.Location {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		return time.FixedZone("Europe/Amsterdam", 60*60)
	}
	return loc
}

// Amsterdam returns the timezone used for kassadagen and presentation.
func Amsterdam() *time.Location {
	return amsterdamLocation
}

// NormalizeDate returns a date-only time at midnight UTC, which is how dates
// are stored in the database.
func NormalizeDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// BusinessDate returns the kassadag a moment belongs to. A kassadag runs from
// 10:00 to 10:00 Europe/Amsterdam, so consumption before 10:00 belongs to the
// previous calendar day.
func BusinessDate(t time.Time) time.Time {
	local := t.In(amsterdamLocation)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if local.Hour() < KassadagStartHour {
		day = day.AddDate(0, 0, -1)
	}
	return day
}

// BusinessDayBounds returns the half-open [start, end) interval for a
// kassadag in Europe/Amsterdam.
func BusinessDayBounds(day time.Time) (time.Time, time.Time) {
	day = NormalizeDate(day)
	start := time.Date(day.Year(), day.Month(), day.Day(), KassadagStartHour, 0, 0, 0, amsterdamLocation)
	return start, start.AddDate(0, 0, 1)
}

// LatestClosedDay returns the most recent kassadag that has ended.
func LatestClosedDay(now time.Time) time.Time {
	return BusinessDate(now).AddDate(0, 0, -1)
}

// RecentClosedDays returns the latest closed kassadag followed by older ones.
func RecentClosedDays(now time.Time, count int) []time.Time {
	if count <= 0 {
		return nil
	}
	latest := LatestClosedDay(now)
	days := make([]time.Time, 0, count)
	for i := 0; i < count; i++ {
		days = append(days, latest.AddDate(0, 0, -i))
	}
	return days
}

// ParseDate parses a YYYY-MM-DD date.
func ParseDate(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, errors.New("datum is leeg")
	}
	parsed, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, err
	}
	return NormalizeDate(parsed), nil
}

// FormatDate formats a date as YYYY-MM-DD.
func FormatDate(t time.Time) string {
	return NormalizeDate(t).Format(dateLayout)
}

// FormatDisplayDate formats a date as DD-MM-YYYY for the Dutch UI.
func FormatDisplayDate(t time.Time) string {
	return NormalizeDate(t).Format("02-01-2006")
}

// ParseInputDate parses date form input in Dutch (DD-MM-YYYY) or ISO
// (YYYY-MM-DD) format.
func ParseInputDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("datum is leeg")
	}
	for _, layout := range []string{"02-01-2006", "2-1-2006", dateLayout} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return NormalizeDate(parsed), nil
		}
	}
	return time.Time{}, fmt.Errorf("ongeldige datum %q", raw)
}

// DaysBetween returns all kassadagen from from through to inclusive.
func DaysBetween(from time.Time, to time.Time) []time.Time {
	from = NormalizeDate(from)
	to = NormalizeDate(to)
	if to.Before(from) {
		return nil
	}
	days := []time.Time{}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		days = append(days, day)
	}
	return days
}

func centsFromAmount(amount float64) int64 {
	if amount >= 0 {
		return int64(amount*100 + 0.5)
	}
	return int64(amount*100 - 0.5)
}
