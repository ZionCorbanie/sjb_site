package content

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/format"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	hometemplates "sjb_site/internal/templates/home"
)

type TodayHandler struct {
	menuStore     store.MenuStore
	calendarStore store.CalendarStore
	now           func() time.Time
}

type TodayHandlerParams struct {
	MenuStore     store.MenuStore
	CalendarStore store.CalendarStore
	Now           func() time.Time
}

func NewTodayHandler(params TodayHandlerParams) *TodayHandler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &TodayHandler{
		menuStore:     params.MenuStore,
		calendarStore: params.CalendarStore,
		now:           now,
	}
}

func greetingFor(now time.Time) string {
	switch hour := now.Hour(); {
	case hour < 12:
		return "Goedemorgen"
	case hour < 18:
		return "Goedemiddag"
	default:
		return "Goedenavond"
	}
}

func openingRangeStatus(now time.Time, startMinutes, endMinutes int) (bool, string) {
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return false, "Gesloten"
	}
	minutes := now.Hour()*60 + now.Minute()
	switch {
	case minutes < startMinutes:
		return false, fmt.Sprintf("Opent om %02d:%02d", startMinutes/60, startMinutes%60)
	case minutes >= endMinutes:
		return false, "Gesloten"
	default:
		return true, "Nu open"
	}
}

func societyStatus(now time.Time) (bool, string) {
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return false, "Gesloten"
	}
	if now.Hour()*60+now.Minute() < 17*60 {
		return false, "Opent om 17:00"
	}
	return true, "Geopend"
}

func openingStatuses(now time.Time) []hometemplates.OpeningStatusView {
	eettafelOpen, eettafelLabel := openingRangeStatus(now, 17*60+45, 19*60+30)
	oeleOpen, oeleLabel := openingRangeStatus(now, 17*60, 21*60)
	societyOpen, societyLabel := societyStatus(now)
	return []hometemplates.OpeningStatusView{
		{Name: "Eettafel", Hours: "Ma–vr 17:45–19:30", StatusLabel: eettafelLabel, Open: eettafelOpen},
		{Name: "Oele", Hours: "Ma–vr 17:00–21:00", StatusLabel: oeleLabel, Open: oeleOpen},
		{Name: "Sociëteit", Hours: "Ma–vr vanaf 17:00", StatusLabel: societyLabel, Open: societyOpen},
	}
}

func eventWhenLabel(event store.CalendarItem, now time.Time) string {
	start := event.StartDate.In(now.Location())
	dateLabel := format.DateShortNL(start)
	todayKey := now.Format("2006-01-02")
	tomorrowKey := now.AddDate(0, 0, 1).Format("2006-01-02")
	switch start.Format("2006-01-02") {
	case todayKey:
		dateLabel = "Vandaag"
	case tomorrowKey:
		dateLabel = "Morgen"
	}
	return fmt.Sprintf("%s %s", dateLabel, start.Format("15:04"))
}

func (h *TodayHandler) Show(w http.ResponseWriter, r *http.Request) {
	sjbNow := h.now()
	menuID := sjbNow.Unix() / (60 * 60 * 24)
	menu := h.menuStore.GetMenu(strconv.FormatInt(menuID, 10))

	events, err := h.calendarStore.GetUpcomingCalendarItems(sjbNow, 3)
	if err != nil {
		http.Error(w, "Error getting upcoming events", http.StatusInternalServerError)
		return
	}
	ids := make([]uint, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	counts, err := h.calendarStore.GetCalendarAttendanceCounts(ids)
	if err != nil {
		http.Error(w, "Error getting event attendance", http.StatusInternalServerError)
		return
	}

	view := hometemplates.TodayView{
		Greeting:  greetingFor(sjbNow),
		DateLabel: format.DateLongNL(sjbNow),
		Openings:  openingStatuses(sjbNow),
	}
	if menu != nil {
		name := strings.TrimSpace(menu.Name)
		if name != "" && name != "Onbekend" && name != "Eettafel gesloten" {
			view.MenuAvailable = true
			view.MenuName = name
			view.MenuBasis = menu.Basis
			view.MenuVlees = menu.Vlees
			view.MenuVega = menu.Vega
			view.MenuToe = menu.Toe
		}
	}
	for _, event := range events {
		item := hometemplates.TodayEventView{
			ID:         event.ID,
			Title:      event.Title,
			When:       eventWhenLabel(event, sjbNow),
			Location:   event.Location,
			GoingCount: counts[event.ID].Going,
			MaybeCount: counts[event.ID].Maybe,
		}
		if event.Group != nil {
			item.GroupLabel = format.GroupName(event.Group)
		}
		view.Events = append(view.Events, item)
	}

	handlers.RenderTemplate(w, r, hometemplates.Today(view))
}
