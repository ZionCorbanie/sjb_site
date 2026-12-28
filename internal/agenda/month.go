package agenda

import (
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/store"
)

// ParseMonthSelection reads a month and year from query parameters. It accepts
// separate jaar/maand values as well as a YYYY-MM month value, falling back to
// the supplied time for missing or invalid parts.
func ParseMonthSelection(rawYear, rawMonth string, fallback time.Time) (int, time.Month) {
	if fallback.IsZero() {
		fallback = time.Now()
	}
	year, month := fallback.Year(), fallback.Month()
	rawMonth = strings.TrimSpace(rawMonth)
	rawYear = strings.TrimSpace(rawYear)

	if strings.Contains(rawMonth, "-") {
		if parsed, err := time.Parse("2006-01", rawMonth); err == nil {
			return parsed.Year(), parsed.Month()
		}
	}
	if value, err := strconv.Atoi(rawMonth); err == nil && value >= 1 && value <= 12 {
		month = time.Month(value)
	}
	if value, err := strconv.Atoi(rawYear); err == nil && value >= 1900 && value <= 2200 {
		year = value
	}
	return year, month
}

// MonthBounds returns the first instant of the month and the first instant of
// the following month.
func MonthBounds(year int, month time.Month, loc *time.Location) (time.Time, time.Time) {
	if loc == nil {
		loc = time.Local
	}
	start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 1, 0)
}

// MonthGridRange returns the Monday-on-or-before start and the exclusive end
// of the calendar grid needed to display the month, including adjacent days.
func MonthGridRange(year int, month time.Month, loc *time.Location) (time.Time, time.Time) {
	start, _ := MonthBounds(year, month, loc)
	offset := (int(start.Weekday()) + 6) % 7 // Monday = 0
	gridStart := start.AddDate(0, 0, -offset)
	daysInMonth := start.AddDate(0, 1, -1).Day()
	weeks := (offset + daysInMonth + 6) / 7
	return gridStart, gridStart.AddDate(0, 0, weeks*7)
}

// EventEnd returns the effective end of a calendar event, falling back to one
// hour after the start when the stored end is missing or invalid.
func EventEnd(event store.CalendarItem) time.Time {
	end := event.EndDate
	if end.IsZero() || !end.After(event.StartDate) {
		return event.StartDate.Add(time.Hour)
	}
	return end
}

// EventOverlaps reports whether an event overlaps the half-open range [from, to).
func EventOverlaps(event store.CalendarItem, from, to time.Time) bool {
	if event.StartDate.IsZero() {
		return false
	}
	return event.StartDate.Before(to) && EventEnd(event).After(from)
}
