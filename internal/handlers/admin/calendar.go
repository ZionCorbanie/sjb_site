package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	agendadomain "sjb_site/internal/agenda"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	admintemplates "sjb_site/internal/templates/admin"
	calendartemplates "sjb_site/internal/templates/calendar"
)

type AgendaHandler struct {
	calendarStore store.CalendarStore
	groupStore    store.GroupStore
	activityStore store.ActivityStore
	now           func() time.Time
}

type AgendaHandlerParams struct {
	CalendarStore store.CalendarStore
	GroupStore    store.GroupStore
	ActivityStore store.ActivityStore
	Now           func() time.Time
}

func NewAgendaHandler(params AgendaHandlerParams) *AgendaHandler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &AgendaHandler{
		calendarStore: params.CalendarStore,
		groupStore:    params.GroupStore,
		activityStore: params.ActivityStore,
		now:           now,
	}
}

func (h *AgendaHandler) loadAgendaView(editing *store.CalendarItem, year int, month time.Month) (admintemplates.AgendaAdminView, error) {
	now := h.now()
	loc := now.Location()
	gridStart, gridEnd := agendadomain.MonthGridRange(year, month, loc)
	events, err := h.calendarStore.GetCalendarItemsOverlapping(gridStart, gridEnd)
	if err != nil {
		return admintemplates.AgendaAdminView{}, err
	}
	monthEvents := calendartemplates.EventsInMonth(events, year, month, loc)
	ids := make([]uint, len(monthEvents))
	for i, event := range monthEvents {
		ids[i] = event.ID
	}
	counts, err := h.calendarStore.GetCalendarAttendanceCounts(ids)
	if err != nil {
		return admintemplates.AgendaAdminView{}, err
	}
	for i := range monthEvents {
		count := counts[monthEvents[i].ID]
		monthEvents[i].GoingCount = count.Going
		monthEvents[i].MaybeCount = count.Maybe
		monthEvents[i].NotGoingCount = count.NotGoing
	}

	groups := []store.Group{}
	if h.groupStore != nil {
		loaded, err := h.groupStore.GetAllGroups()
		if err != nil {
			return admintemplates.AgendaAdminView{}, err
		}
		if loaded != nil {
			groups = *loaded
		}
	}
	return admintemplates.AgendaAdminView{
		Events:   monthEvents,
		Groups:   groups,
		Editing:  editing,
		Calendar: calendartemplates.NewMonthView("/admin/agenda", year, month, now, events, true, "#agenda-admin"),
		Year:     year,
		Month:    int(month),
	}, nil
}

func (h *AgendaHandler) selectedMonth(r *http.Request, fallback time.Time) (int, time.Month) {
	return agendadomain.ParseMonthSelection(r.URL.Query().Get("jaar"), r.URL.Query().Get("maand"), fallback)
}

func (h *AgendaHandler) Index(w http.ResponseWriter, r *http.Request) {
	year, month := h.selectedMonth(r, h.now())
	view, err := h.loadAgendaView(nil, year, month)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, admintemplates.AdminAgenda(view))
		return
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Agenda beheren", admintemplates.AdminAgenda(view))
}

func (h *AgendaHandler) New(w http.ResponseWriter, r *http.Request) {
	year, month := h.selectedMonth(r, h.now())
	view, err := h.loadAgendaView(nil, year, month)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, admintemplates.AdminAgendaEditor(view))
		return
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Agenda beheren", admintemplates.AdminAgenda(view))
}

func (h *AgendaHandler) Edit(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseIDParam(r, "eventId")
	if err != nil {
		http.Error(w, "Ongeldige activiteit", http.StatusBadRequest)
		return
	}
	event, err := h.calendarStore.GetCalendarItem(strconv.FormatUint(uint64(eventID), 10))
	if err != nil {
		http.Error(w, "Activiteit niet gevonden", http.StatusNotFound)
		return
	}
	fallback := h.now()
	if !event.StartDate.IsZero() {
		fallback = event.StartDate
	}
	year, month := h.selectedMonth(r, fallback)
	view, err := h.loadAgendaView(event, year, month)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, admintemplates.AdminAgendaEditor(view))
		return
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Agenda beheren", admintemplates.AdminAgenda(view))
}

func (h *AgendaHandler) parseForm(r *http.Request) (store.CalendarItem, string) {
	if err := r.ParseForm(); err != nil {
		return store.CalendarItem{}, "Het formulier kon niet worden gelezen."
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		return store.CalendarItem{}, "Vul een titel in."
	}
	if utf8.RuneCountInString(title) > 255 {
		return store.CalendarItem{}, "De titel mag maximaal 255 tekens bevatten."
	}
	description := strings.TrimSpace(r.FormValue("description"))
	if utf8.RuneCountInString(description) > 255 {
		return store.CalendarItem{}, "De omschrijving mag maximaal 255 tekens bevatten."
	}
	location := strings.TrimSpace(r.FormValue("location"))
	if utf8.RuneCountInString(location) > 255 {
		return store.CalendarItem{}, "De locatie mag maximaal 255 tekens bevatten."
	}
	startDate, ok := parseAgendaDateTime(r.FormValue("start"))
	if !ok {
		return store.CalendarItem{}, "Kies een geldige startdatum en -tijd."
	}
	endDate, ok := parseAgendaDateTime(r.FormValue("end"))
	if !ok {
		return store.CalendarItem{}, "Kies een geldige einddatum en -tijd."
	}
	if !endDate.After(startDate) {
		return store.CalendarItem{}, "Het einde moet na de start liggen."
	}

	var groupID *uint
	if raw := strings.TrimSpace(r.FormValue("group_id")); raw != "" && raw != "0" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || parsed == 0 {
			return store.CalendarItem{}, "Kies een geldige groep."
		}
		if h.groupStore != nil {
			if _, err := h.groupStore.GetGroup(strconv.FormatUint(parsed, 10)); err != nil {
				return store.CalendarItem{}, "Kies een geldige groep."
			}
		}
		id := uint(parsed)
		groupID = &id
	}

	return store.CalendarItem{
		Title:       title,
		Description: description,
		StartDate:   startDate,
		EndDate:     endDate,
		Location:    location,
		GroupID:     groupID,
	}, ""
}

func parseAgendaDateTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if parsed, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func (h *AgendaHandler) renderAdminAgenda(w http.ResponseWriter, r *http.Request, year int, month time.Month) {
	view, err := h.loadAgendaView(nil, year, month)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, admintemplates.AdminAgenda(view))
		return
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Agenda beheren", admintemplates.AdminAgenda(view))
}

func (h *AgendaHandler) monthForEvent(event store.CalendarItem) (int, time.Month) {
	now := h.now()
	if event.StartDate.IsZero() {
		return now.Year(), now.Month()
	}
	start := event.StartDate.In(now.Location())
	return start.Year(), start.Month()
}

func (h *AgendaHandler) Create(w http.ResponseWriter, r *http.Request) {
	item, message := h.parseForm(r)
	if message != "" {
		renderFormError(w, r, "agenda-form-error", message)
		return
	}
	if err := h.calendarStore.CreateCalendarItem(&item); err != nil {
		http.Error(w, "Error creating agenda item", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "agenda", "created", item.ID, fmt.Sprintf("Activiteit “%s” aangemaakt", item.Title))
	handlers.SendPopup(w, "Activiteit aangemaakt")
	year, month := h.monthForEvent(item)
	h.renderAdminAgenda(w, r, year, month)
}

func (h *AgendaHandler) Update(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseIDParam(r, "eventId")
	if err != nil {
		http.Error(w, "Ongeldige activiteit", http.StatusBadRequest)
		return
	}
	if _, err := h.calendarStore.GetCalendarItem(strconv.FormatUint(uint64(eventID), 10)); err != nil {
		http.Error(w, "Activiteit niet gevonden", http.StatusNotFound)
		return
	}
	item, message := h.parseForm(r)
	if message != "" {
		renderFormError(w, r, "agenda-form-error", message)
		return
	}
	item.ID = eventID
	if err := h.calendarStore.UpdateCalendarItem(&item); err != nil {
		http.Error(w, "Error updating agenda item", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "agenda", "updated", item.ID, fmt.Sprintf("Activiteit “%s” aangepast", item.Title))
	handlers.SendPopup(w, "Activiteit aangepast")
	year, month := h.monthForEvent(item)
	h.renderAdminAgenda(w, r, year, month)
}

func (h *AgendaHandler) Delete(w http.ResponseWriter, r *http.Request) {
	eventID, err := parseIDParam(r, "eventId")
	if err != nil {
		http.Error(w, "Ongeldige activiteit", http.StatusBadRequest)
		return
	}
	item, err := h.calendarStore.GetCalendarItem(strconv.FormatUint(uint64(eventID), 10))
	if err != nil {
		http.Error(w, "Activiteit niet gevonden", http.StatusNotFound)
		return
	}
	fallback := h.now()
	if !item.StartDate.IsZero() {
		fallback = item.StartDate
	}
	year, month := h.selectedMonth(r, fallback)
	if err := h.calendarStore.DeleteCalendarItem(eventID); err != nil {
		http.Error(w, "Error deleting agenda item", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "agenda", "deleted", item.ID, fmt.Sprintf("Activiteit “%s” verwijderd", item.Title))
	handlers.SendPopup(w, "Activiteit verwijderd")
	h.renderAdminAgenda(w, r, year, month)
}
