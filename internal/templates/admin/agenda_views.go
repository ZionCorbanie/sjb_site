package admin

import (
	"fmt"
	"time"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
	calendartemplates "sjb_site/internal/templates/calendar"
)

type AgendaAdminView struct {
	Events   []store.CalendarItem
	Groups   []store.Group
	Editing  *store.CalendarItem
	Calendar calendartemplates.MonthView
	Year     int
	Month    int
}

func agendaFormDate(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format("2006-01-02T15:04")
}

func agendaEventWhen(event store.CalendarItem) string {
	if event.StartDate.IsZero() {
		return ""
	}
	if event.EndDate.IsZero() {
		return event.StartDate.Format("02-01-2006 15:04")
	}
	if event.StartDate.Format("2006-01-02") == event.EndDate.Format("2006-01-02") {
		return fmt.Sprintf("%s %s–%s", event.StartDate.Format("02-01-2006"), event.StartDate.Format("15:04"), event.EndDate.Format("15:04"))
	}
	return fmt.Sprintf("%s t/m %s", event.StartDate.Format("02-01-2006 15:04"), event.EndDate.Format("02-01-2006 15:04"))
}

func agendaGroupLabel(event store.CalendarItem) string {
	if event.Group == nil {
		return ""
	}
	return format.GroupName(event.Group)
}
