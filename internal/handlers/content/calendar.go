package content

import (
	"net/http"
	"strconv"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	calendartemplates "sjb_site/internal/templates/calendar"
	"sjb_site/internal/templates/components"
	pagestemplates "sjb_site/internal/templates/pages"

	"github.com/go-chi/chi/v5"
)

type CalendarHandler struct {
	calendarStore store.CalendarStore
}

type CalendarHandlerParams struct {
	CalendarStore store.CalendarStore
}

func NewCalendarHandler(params CalendarHandlerParams) *CalendarHandler {
	return &CalendarHandler{
		calendarStore: params.CalendarStore,
	}
}

func (h *CalendarHandler) Show(w http.ResponseWriter, r *http.Request) {
	handlers.RenderTemplate(w, r, pagestemplates.AgendaPage())
}

func (h *CalendarHandler) Day(w http.ResponseWriter, r *http.Request) {
	day, err := strconv.ParseInt(chi.URLParam(r, "day"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid day parameter", http.StatusBadRequest)
		return
	}

	events, err := h.calendarStore.GetCalendarItems(int(day))
	if err != nil {
		http.Error(w, "Error getting day", http.StatusInternalServerError)
		return
	}

	if events == nil || len(*events) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}

	handlers.RenderTemplate(w, r, calendartemplates.CalendarDay(int(day), events))
}

func (h *CalendarHandler) Popup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "eventId")

	event, err := h.calendarStore.GetCalendarItem(id)
	if err != nil {
		http.Error(w, "Event not found", http.StatusNotFound)
		return
	}

	handlers.RenderTemplate(w, r, components.Popup(event.Title, calendartemplates.CalendarContent(event)))
}
