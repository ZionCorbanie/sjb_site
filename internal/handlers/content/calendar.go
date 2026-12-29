package content

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	agendadomain "sjb_site/internal/agenda"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	calendartemplates "sjb_site/internal/templates/calendar"
	"sjb_site/internal/templates/components"
	pagestemplates "sjb_site/internal/templates/pages"

	"github.com/go-chi/chi/v5"
)

type CalendarHandler struct {
	calendarStore store.CalendarStore
	activityStore store.ActivityStore
	now           func() time.Time
}

type CalendarHandlerParams struct {
	CalendarStore store.CalendarStore
	ActivityStore store.ActivityStore
	Now           func() time.Time
}

func NewCalendarHandler(params CalendarHandlerParams) *CalendarHandler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &CalendarHandler{
		calendarStore: params.CalendarStore,
		activityStore: params.ActivityStore,
		now:           now,
	}
}

func (h *CalendarHandler) loadMonthView(r *http.Request) (calendartemplates.MonthView, error) {
	now := h.now()
	year, month := agendadomain.ParseMonthSelection(r.URL.Query().Get("jaar"), r.URL.Query().Get("maand"), now)
	gridStart, gridEnd := agendadomain.MonthGridRange(year, month, now.Location())
	events, err := h.calendarStore.GetCalendarItemsOverlapping(gridStart, gridEnd)
	if err != nil {
		return calendartemplates.MonthView{}, err
	}
	return calendartemplates.NewMonthView("/agenda", year, month, now, events, false, "#agenda-month"), nil
}

func (h *CalendarHandler) Show(w http.ResponseWriter, r *http.Request) {
	view, err := h.loadMonthView(r)
	if err != nil {
		http.Error(w, "Error getting agenda", http.StatusInternalServerError)
		return
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, calendartemplates.MonthCalendar(view))
		return
	}
	handlers.RenderTemplate(w, r, pagestemplates.AgendaPage(view))
}

func (h *CalendarHandler) Day(w http.ResponseWriter, r *http.Request) {
	day, err := strconv.ParseInt(chi.URLParam(r, "day"), 10, 64)
	if err != nil || day < 0 {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, calendartemplates.CalendarDayError("Ongeldige agendadag."))
		return
	}

	events, err := h.calendarStore.GetCalendarItems(int(day))
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, calendartemplates.CalendarDayError("Agenda kon niet worden geladen."))
		return
	}

	if events == nil || len(*events) == 0 {
		if day == 0 {
			handlers.RenderTemplate(w, r, calendartemplates.CalendarDayEmpty())
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	if err := h.decorateAttendance(events); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, calendartemplates.CalendarDayError("Agenda kon niet worden geladen."))
		return
	}

	handlers.RenderTemplate(w, r, calendartemplates.CalendarDay(int(day), events))
}

func (h *CalendarHandler) decorateAttendance(events *[]store.CalendarItem) error {
	ids := make([]uint, 0, len(*events))
	for _, event := range *events {
		ids = append(ids, event.ID)
	}
	counts, err := h.calendarStore.GetCalendarAttendanceCounts(ids)
	if err != nil {
		return err
	}
	for i := range *events {
		count := counts[(*events)[i].ID]
		(*events)[i].GoingCount = count.Going
		(*events)[i].MaybeCount = count.Maybe
		(*events)[i].NotGoingCount = count.NotGoing
	}
	return nil
}

func attendanceView(eventID uint, attendances *[]store.CalendarAttendance, userID uint) calendartemplates.AttendanceView {
	view := calendartemplates.AttendanceView{EventID: eventID}
	if attendances == nil {
		return view
	}
	for _, attendance := range *attendances {
		switch attendance.Status {
		case store.AttendanceGoing:
			view.Counts.Going++
		case store.AttendanceMaybe:
			view.Counts.Maybe++
		case store.AttendanceNotGoing:
			view.Counts.NotGoing++
		}
		if userID != 0 && attendance.UserID == userID {
			view.CurrentStatus = attendance.Status
		}
	}
	return view
}

func (h *CalendarHandler) loadAttendanceView(eventID uint, userID uint) (calendartemplates.AttendanceView, error) {
	attendances, err := h.calendarStore.GetCalendarAttendances(eventID)
	if err != nil {
		return calendartemplates.AttendanceView{}, err
	}
	return attendanceView(eventID, attendances, userID), nil
}

func (h *CalendarHandler) Popup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "eventId")

	event, err := h.calendarStore.GetCalendarItem(id)
	if err != nil {
		http.Error(w, "Event not found", http.StatusNotFound)
		return
	}

	userID := uint(0)
	if user := middleware.GetUser(r.Context()); user != nil {
		userID = user.ID
	}
	view, err := h.loadAttendanceView(event.ID, userID)
	if err != nil {
		http.Error(w, "Error getting attendance", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, components.Popup(event.Title, calendartemplates.CalendarPopup(event, view)))
}

func (h *CalendarHandler) EventICS(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventId")
	event, err := h.calendarStore.GetCalendarItem(eventID)
	if err != nil || event == nil {
		http.Error(w, "Event not found", http.StatusNotFound)
		return
	}
	now := h.now()
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", agendadomain.EventICSFilename(event.ID)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(agendadomain.EventICS(*event, now))
}

func (h *CalendarHandler) ExportICS(w http.ResponseWriter, r *http.Request) {
	now := h.now()
	events, err := h.calendarStore.GetUpcomingCalendarItems(now, 200)
	if err != nil {
		http.Error(w, "Error getting upcoming events", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", agendadomain.AgendaICSFilename()))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(agendadomain.AgendaICS(events, now))
}

func (h *CalendarHandler) SetAttendance(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	eventID, err := parsePositiveUint(chi.URLParam(r, "eventId"))
	if err != nil {
		http.Error(w, "Invalid event id", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}
	status := strings.TrimSpace(r.FormValue("status"))
	if !store.ValidAttendanceStatus(status) {
		http.Error(w, "Invalid attendance status", http.StatusBadRequest)
		return
	}
	if _, err := h.calendarStore.GetCalendarItem(strconv.FormatUint(uint64(eventID), 10)); err != nil {
		http.Error(w, "Event not found", http.StatusNotFound)
		return
	}
	if err := h.calendarStore.SetCalendarAttendance(eventID, user.ID, status); err != nil {
		http.Error(w, "Error saving attendance", http.StatusInternalServerError)
		return
	}
	view, err := h.loadAttendanceView(eventID, user.ID)
	if err != nil {
		http.Error(w, "Error getting attendance", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, calendartemplates.CalendarAttendanceSection(view))
}

func (h *CalendarHandler) Comments(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventId")
	comments, err := h.calendarStore.GetCalendarComments(eventID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, calendartemplates.CalendarComments(eventID, comments))
}

func (h *CalendarHandler) CreateComment(w http.ResponseWriter, r *http.Request) {
	eventID, err := parsePositiveUint(chi.URLParam(r, "eventId"))
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, calendartemplates.CalendarCommentError("Ongeldige activiteit"))
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	if _, err := h.calendarStore.GetCalendarItem(strconv.FormatUint(uint64(eventID), 10)); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusNotFound, calendartemplates.CalendarCommentError("Activiteit niet gevonden"))
		return
	}
	if err := r.ParseForm(); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, calendartemplates.CalendarCommentError("Ongeldig formulier"))
		return
	}
	content := strings.TrimSpace(r.FormValue("content"))
	if content == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, calendartemplates.CalendarCommentError("Reactie mag niet leeg zijn"))
		return
	}
	if utf8.RuneCountInString(content) > 512 {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, calendartemplates.CalendarCommentError("Reactie mag maximaal 512 tekens bevatten."))
		return
	}
	comment := &store.CalendarComment{
		CalendarItemID: eventID,
		AuthorID:       user.ID,
		Author:         *user,
		Content:        content,
		Date:           h.now(),
	}
	if err := h.calendarStore.CreateCalendarComment(comment); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, calendartemplates.CalendarCommentError("Reactie opslaan mislukt"))
		return
	}
	eventIDString := strconv.FormatUint(uint64(eventID), 10)
	comments, err := h.calendarStore.GetCalendarComments(eventIDString)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, calendartemplates.CalendarComments(eventIDString, comments))
}

func (h *CalendarHandler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	eventID, err := parsePositiveUint(chi.URLParam(r, "eventId"))
	if err != nil {
		http.Error(w, "Invalid event id", http.StatusBadRequest)
		return
	}
	commentID := chi.URLParam(r, "commentId")
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	comment, err := h.calendarStore.GetCalendarComment(commentID)
	if err != nil {
		http.Error(w, "Comment not found", http.StatusNotFound)
		return
	}
	if comment.CalendarItemID != eventID {
		http.Error(w, "Comment not found", http.StatusNotFound)
		return
	}
	if comment.Author.ID != user.ID && !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err := h.calendarStore.DeleteCalendarComment(commentID); err != nil {
		http.Error(w, "Error deleting comment", http.StatusInternalServerError)
		return
	}
	if middleware.IsAdmin(r.Context()) && h.activityStore != nil {
		author := strings.TrimSpace(comment.Author.FirstName + " " + comment.Author.LastName)
		if author == "" {
			author = comment.Author.Username
		}
		handlers.RecordActivity(h.activityStore, r, "agenda", "comment_deleted", eventID, fmt.Sprintf("Reactie van “%s” verwijderd: “%s”", author, strings.TrimSpace(comment.Content)))
	}
	eventIDString := strconv.FormatUint(uint64(eventID), 10)
	comments, err := h.calendarStore.GetCalendarComments(eventIDString)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, calendartemplates.CalendarComments(eventIDString, comments))
}

func parsePositiveUint(raw string) (uint, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || value == 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return uint(value), nil
}
