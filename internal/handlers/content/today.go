package content

import (
	"fmt"
	"math/rand/v2"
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
	promoStore    store.PromoStore
	now           func() time.Time
}

type TodayHandlerParams struct {
	MenuStore     store.MenuStore
	CalendarStore store.CalendarStore
	PromoStore    store.PromoStore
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
		promoStore:    params.PromoStore,
		now:           now,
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

	events, err := h.calendarStore.GetUpcomingCalendarItems(sjbNow, 5)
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
		DateLabel: format.DateLongNL(sjbNow),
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
	if h.promoStore != nil {
		if promos, err := h.promoStore.GetActivePromos(); err == nil && promos != nil && len(*promos) > 0 {
			promo := (*promos)[rand.IntN(len(*promos))]
			view.Promo = &hometemplates.TodayPromoView{
				ID:    promo.ID,
				Title: promo.Title,
				Image: promo.Image,
			}
		}
	}

	handlers.RenderTemplate(w, r, hometemplates.Today(view))
}
