package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	admintemplates "sjb_site/internal/templates/admin"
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

func (h *AgendaHandler) loadAgendaView(editing *store.CalendarItem) (admintemplates.AgendaAdminView, error) {
	events, err := h.calendarStore.ListCalendarItems(100)
	if err != nil {
		return admintemplates.AgendaAdminView{}, err
	}
	ids := make([]uint, len(events))
	for i, event := range events {
		ids[i] = event.ID
	}
	counts, err := h.calendarStore.GetCalendarAttendanceCounts(ids)
	if err != nil {
		return admintemplates.AgendaAdminView{}, err
	}
	for i := range events {
		count := counts[events[i].ID]
		events[i].GoingCount = count.Going
		events[i].MaybeCount = count.Maybe
		events[i].NotGoingCount = count.NotGoing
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
	return admintemplates.AgendaAdminView{Events: events, Groups: groups, Editing: editing}, nil
}

func (h *AgendaHandler) Index(w http.ResponseWriter, r *http.Request) {
	view, err := h.loadAgendaView(nil)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Agenda beheren", admintemplates.AdminAgenda(view))
}

func (h *AgendaHandler) New(w http.ResponseWriter, r *http.Request) {
	view, err := h.loadAgendaView(nil)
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
	view, err := h.loadAgendaView(event)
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

func (h *AgendaHandler) renderAdminAgenda(w http.ResponseWriter, r *http.Request) {
	view, err := h.loadAgendaView(nil)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, admintemplates.AdminAgenda(view))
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
	h.renderAdminAgenda(w, r)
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
	h.renderAdminAgenda(w, r)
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
	if err := h.calendarStore.DeleteCalendarItem(eventID); err != nil {
		http.Error(w, "Error deleting agenda item", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "agenda", "deleted", item.ID, fmt.Sprintf("Activiteit “%s” verwijderd", item.Title))
	handlers.SendPopup(w, "Activiteit verwijderd")
	h.renderAdminAgenda(w, r)
}
