package calendar

import (
	"fmt"
	"sort"
	"strings"
	"time"

	agendadomain "sjb_site/internal/agenda"
	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

type MonthOptionView struct {
	Value    string
	Label    string
	Selected bool
}

type MonthEventView struct {
	ID           uint
	Title        string
	TimeLabel    string
	Tooltip      string
	PopupURL     string
	AdminEditURL string
}

type MonthDayView struct {
	Date      time.Time
	DateLabel string
	Day       int
	InMonth   bool
	IsToday   bool
	IsWeekend bool
	Events    []MonthEventView
}

type MonthView struct {
	BaseURL         string
	HTMXTarget      string
	IsAdmin         bool
	ShowMonthPicker bool
	Year            int
	Month           time.Month
	Title           string
	PrevURL         string
	NextURL         string
	TodayURL        string
	MonthOptions    []MonthOptionView
	Weeks           [][]MonthDayView
}

func monthURL(baseURL string, year int, month time.Month) string {
	return fmt.Sprintf("%s?jaar=%d&maand=%d", strings.TrimRight(baseURL, "/"), year, int(month))
}

func sortCalendarEvents(events []store.CalendarItem) []store.CalendarItem {
	sorted := append([]store.CalendarItem(nil), events...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].StartDate.Equal(sorted[j].StartDate) {
			return sorted[i].StartDate.Before(sorted[j].StartDate)
		}
		return sorted[i].ID < sorted[j].ID
	})
	return sorted
}

// EventsInMonth filters and sorts events overlapping the given calendar month.
func EventsInMonth(events []store.CalendarItem, year int, month time.Month, loc *time.Location) []store.CalendarItem {
	start, end := agendadomain.MonthBounds(year, month, loc)
	filtered := make([]store.CalendarItem, 0, len(events))
	for _, event := range events {
		if agendadomain.EventOverlaps(event, start, end) {
			filtered = append(filtered, event)
		}
	}
	return sortCalendarEvents(filtered)
}

func sameCalendarDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

func isAllDayEvent(event store.CalendarItem, loc *time.Location) bool {
	start := event.StartDate.In(loc)
	end := agendadomain.EventEnd(event).In(loc)
	return start.Hour() == 0 && start.Minute() == 0 && start.Second() == 0 &&
		end.Hour() == 0 && end.Minute() == 0 && end.Second() == 0 && end.After(start)
}

func monthEventTimeLabel(event store.CalendarItem, day time.Time, loc *time.Location) string {
	if event.StartDate.IsZero() {
		return ""
	}
	if isAllDayEvent(event, loc) {
		return "Hele dag"
	}
	start := event.StartDate.In(loc)
	if sameCalendarDate(start, day.In(loc)) {
		return start.Format("15:04")
	}
	return "Vervolg"
}

func monthEventTooltip(event store.CalendarItem, loc *time.Location) string {
	start := event.StartDate.In(loc)
	end := agendadomain.EventEnd(event).In(loc)
	var when string
	if isAllDayEvent(event, loc) {
		if sameCalendarDate(start, end.Add(-time.Second)) {
			when = format.DateShortNL(start) + " · hele dag"
		} else {
			when = fmt.Sprintf("%s t/m %s", format.DateShortNL(start), format.DateShortNL(end.Add(-time.Second)))
		}
	} else if sameCalendarDate(start, end) {
		when = fmt.Sprintf("%s %s–%s", format.DateShortNL(start), start.Format("15:04"), end.Format("15:04"))
	} else {
		when = fmt.Sprintf("%s %s t/m %s %s", format.DateShortNL(start), start.Format("15:04"), format.DateShortNL(end), end.Format("15:04"))
	}
	parts := []string{strings.TrimSpace(event.Title), when}
	if location := strings.TrimSpace(event.Location); location != "" {
		parts = append(parts, location)
	}
	if event.Group != nil {
		if groupName := strings.TrimSpace(format.GroupName(event.Group)); groupName != "" {
			parts = append(parts, groupName)
		}
	}
	return strings.Join(parts, " — ")
}

func NewMonthView(baseURL string, year int, month time.Month, today time.Time, events []store.CalendarItem, admin bool, htmxTarget string) MonthView {
	if today.IsZero() {
		today = time.Now()
	}
	loc := today.Location()
	start, end := agendadomain.MonthBounds(year, month, loc)
	gridStart, gridEnd := agendadomain.MonthGridRange(year, month, loc)
	sorted := sortCalendarEvents(events)

	weeks := make([][]MonthDayView, 0, 6)
	currentWeek := make([]MonthDayView, 0, 7)
	for day := gridStart; day.Before(gridEnd); day = day.AddDate(0, 0, 1) {
		dayEnd := day.AddDate(0, 0, 1)
		dayEvents := make([]MonthEventView, 0)
		for _, event := range sorted {
			if !agendadomain.EventOverlaps(event, day, dayEnd) {
				continue
			}
			dayEvents = append(dayEvents, MonthEventView{
				ID:           event.ID,
				Title:        event.Title,
				TimeLabel:    monthEventTimeLabel(event, day, loc),
				Tooltip:      monthEventTooltip(event, loc),
				PopupURL:     fmt.Sprintf("/agenda/%d/popup", event.ID),
				AdminEditURL: fmt.Sprintf("/admin/agenda/%d?jaar=%d&maand=%d", event.ID, year, int(month)),
			})
		}
		dayView := MonthDayView{
			Date:      day,
			DateLabel: format.DateLongNL(day),
			Day:       day.Day(),
			InMonth:   !day.Before(start) && day.Before(end),
			IsToday:   sameCalendarDate(day, today.In(loc)),
			IsWeekend: day.Weekday() == time.Saturday || day.Weekday() == time.Sunday,
			Events:    dayEvents,
		}
		currentWeek = append(currentWeek, dayView)
		if len(currentWeek) == 7 {
			weeks = append(weeks, currentWeek)
			currentWeek = make([]MonthDayView, 0, 7)
		}
	}
	if len(currentWeek) > 0 {
		weeks = append(weeks, currentWeek)
	}

	monthOptions := make([]MonthOptionView, 0, 12)
	for m := time.January; m <= time.December; m++ {
		monthOptions = append(monthOptions, MonthOptionView{
			Value:    fmt.Sprintf("%d", int(m)),
			Label:    format.MonthNameNL(m),
			Selected: m == month,
		})
	}

	prev := start.AddDate(0, -1, 0)
	next := start.AddDate(0, 1, 0)
	baseURL = strings.TrimRight(baseURL, "/")
	return MonthView{
		BaseURL:         baseURL,
		HTMXTarget:      htmxTarget,
		IsAdmin:         admin,
		ShowMonthPicker: admin,
		Year:            year,
		Month:           month,
		Title:           format.MonthYearNL(start),
		PrevURL:         monthURL(baseURL, prev.Year(), prev.Month()),
		NextURL:         monthURL(baseURL, next.Year(), next.Month()),
		TodayURL:        baseURL,
		MonthOptions:    monthOptions,
		Weeks:           weeks,
	}
}
