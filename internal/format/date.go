package format

import (
	"fmt"
	"time"
)

var (
	dutchWeekdaysShort = [...]string{"zo", "ma", "di", "wo", "do", "vr", "za"}
	dutchWeekdaysLong  = [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}
	dutchMonthsShort   = [...]string{"", "jan", "feb", "mrt", "apr", "mei", "jun", "jul", "aug", "sep", "okt", "nov", "dec"}
	dutchMonthsLong    = [...]string{"", "januari", "februari", "maart", "april", "mei", "juni", "juli", "augustus", "september", "oktober", "november", "december"}
)

// DateShortNL formats a date as "vr 25 dec".
func DateShortNL(t time.Time) string {
	return fmt.Sprintf("%s %d %s", dutchWeekdaysShort[t.Weekday()], t.Day(), dutchMonthsShort[t.Month()])
}

// DateLongNL formats a date as "vrijdag 25 december 2026".
func DateLongNL(t time.Time) string {
	return fmt.Sprintf("%s %d %s %d", dutchWeekdaysLong[t.Weekday()], t.Day(), dutchMonthsLong[t.Month()], t.Year())
}

// MonthNameNL returns the Dutch name of a month, for example "december".
func MonthNameNL(month time.Month) string {
	if month < time.January || month > time.December {
		return ""
	}
	return dutchMonthsLong[month]
}

// MonthYearNL formats a date as "december 2026".
func MonthYearNL(t time.Time) string {
	return fmt.Sprintf("%s %d", MonthNameNL(t.Month()), t.Year())
}

// DateCompactNL formats a date as "vr 25".
func DateCompactNL(t time.Time) string {
	return fmt.Sprintf("%s %d", dutchWeekdaysShort[t.Weekday()], t.Day())
}
