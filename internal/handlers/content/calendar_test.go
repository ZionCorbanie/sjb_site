package content

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type calendarTestStore struct {
	events        map[uint]store.CalendarItem
	attendance    map[uint]map[uint]store.CalendarAttendance
	comments      []store.CalendarComment
	nextCommentID uint
	reminders     map[string]bool
}

func newCalendarTestStore(events ...store.CalendarItem) *calendarTestStore {
	s := &calendarTestStore{
		events:     map[uint]store.CalendarItem{},
		attendance: map[uint]map[uint]store.CalendarAttendance{},
		reminders:  map[string]bool{},
	}
	for _, event := range events {
		s.events[event.ID] = event
	}
	return s
}

func (s *calendarTestStore) CreateCalendarItem(item *store.CalendarItem) error {
	if item.ID == 0 {
		item.ID = uint(len(s.events) + 1)
	}
	s.events[item.ID] = *item
	return nil
}
func (s *calendarTestStore) UpdateCalendarItem(item *store.CalendarItem) error {
	if _, ok := s.events[item.ID]; !ok {
		return errors.New("not found")
	}
	s.events[item.ID] = *item
	return nil
}
func (s *calendarTestStore) DeleteCalendarItem(id uint) error {
	delete(s.events, id)
	delete(s.attendance, id)
	return nil
}
func (s *calendarTestStore) ListCalendarItems(int) ([]store.CalendarItem, error) {
	items := make([]store.CalendarItem, 0, len(s.events))
	for _, event := range s.events {
		items = append(items, event)
	}
	return items, nil
}
func (s *calendarTestStore) GetCalendarItems(int) (*[]store.CalendarItem, error) {
	items := make([]store.CalendarItem, 0, len(s.events))
	for _, event := range s.events {
		items = append(items, event)
	}
	return &items, nil
}
func (s *calendarTestStore) GetCalendarItem(id string) (*store.CalendarItem, error) {
	value, _ := strconv.ParseUint(id, 10, 64)
	event, ok := s.events[uint(value)]
	if !ok {
		return nil, errors.New("not found")
	}
	return &event, nil
}
func (s *calendarTestStore) GetUpcomingCalendarItems(from time.Time, limit int) ([]store.CalendarItem, error) {
	items := []store.CalendarItem{}
	for _, event := range s.events {
		if !event.StartDate.Before(from) {
			items = append(items, event)
		}
	}
	return items, nil
}
func (s *calendarTestStore) GetCalendarItemsOverlapping(from, to time.Time) ([]store.CalendarItem, error) {
	items := []store.CalendarItem{}
	for _, event := range s.events {
		end := event.EndDate
		if end.IsZero() || !end.After(event.StartDate) {
			end = event.StartDate.Add(time.Hour)
		}
		if event.StartDate.Before(to) && end.After(from) {
			items = append(items, event)
		}
	}
	return items, nil
}
func (s *calendarTestStore) GetCalendarItemsStartingBetween(from, to time.Time) ([]store.CalendarItem, error) {
	items := []store.CalendarItem{}
	for _, event := range s.events {
		if event.StartDate.After(from) && !event.StartDate.After(to) {
			items = append(items, event)
		}
	}
	return items, nil
}
func (s *calendarTestStore) SetCalendarAttendance(eventID, userID uint, status string) error {
	if s.attendance[eventID] == nil {
		s.attendance[eventID] = map[uint]store.CalendarAttendance{}
	}
	s.attendance[eventID][userID] = store.CalendarAttendance{
		CalendarItemID: eventID,
		UserID:         userID,
		Status:         status,
		User:           store.User{ID: userID, FirstName: "Lid", LastName: strconv.FormatUint(uint64(userID), 10)},
	}
	return nil
}
func (s *calendarTestStore) GetCalendarAttendances(eventID uint) (*[]store.CalendarAttendance, error) {
	items := []store.CalendarAttendance{}
	for _, attendance := range s.attendance[eventID] {
		items = append(items, attendance)
	}
	return &items, nil
}
func (s *calendarTestStore) GetCalendarAttendanceCounts(eventIDs []uint) (map[uint]store.CalendarAttendanceCounts, error) {
	counts := map[uint]store.CalendarAttendanceCounts{}
	for _, id := range eventIDs {
		var c store.CalendarAttendanceCounts
		for _, attendance := range s.attendance[id] {
			switch attendance.Status {
			case store.AttendanceGoing:
				c.Going++
			case store.AttendanceMaybe:
				c.Maybe++
			case store.AttendanceNotGoing:
				c.NotGoing++
			}
		}
		counts[id] = c
	}
	return counts, nil
}
func (s *calendarTestStore) GetCalendarAttendees(eventID uint) ([]store.User, error) {
	users := []store.User{}
	for _, attendance := range s.attendance[eventID] {
		if attendance.Status == store.AttendanceGoing || attendance.Status == store.AttendanceMaybe {
			users = append(users, attendance.User)
		}
	}
	return users, nil
}
func (s *calendarTestStore) CreateCalendarComment(comment *store.CalendarComment) error {
	s.nextCommentID++
	comment.ID = s.nextCommentID
	s.comments = append(s.comments, *comment)
	return nil
}
func (s *calendarTestStore) GetCalendarComments(eventID string) (*[]store.CalendarComment, error) {
	items := []store.CalendarComment{}
	for _, comment := range s.comments {
		if strconv.FormatUint(uint64(comment.CalendarItemID), 10) == eventID {
			items = append(items, comment)
		}
	}
	return &items, nil
}
func (s *calendarTestStore) GetCalendarComment(commentID string) (*store.CalendarComment, error) {
	for _, comment := range s.comments {
		if strconv.FormatUint(uint64(comment.ID), 10) == commentID {
			copied := comment
			return &copied, nil
		}
	}
	return nil, errors.New("not found")
}
func (s *calendarTestStore) DeleteCalendarComment(commentID string) error {
	value, _ := strconv.ParseUint(commentID, 10, 64)
	kept := []store.CalendarComment{}
	found := false
	for _, comment := range s.comments {
		if comment.ID == uint(value) {
			found = true
			continue
		}
		kept = append(kept, comment)
	}
	if !found {
		return errors.New("not found")
	}
	s.comments = kept
	return nil
}
func (s *calendarTestStore) HasCalendarReminder(eventID, userID uint, kind string) (bool, error) {
	return s.reminders[strconv.FormatUint(uint64(eventID), 10)+":"+strconv.FormatUint(uint64(userID), 10)+":"+kind], nil
}
func (s *calendarTestStore) RecordCalendarReminder(reminder *store.CalendarReminder) error {
	s.reminders[strconv.FormatUint(uint64(reminder.CalendarItemID), 10)+":"+strconv.FormatUint(uint64(reminder.UserID), 10)+":"+reminder.Kind] = true
	return nil
}

func calendarRequest(method, target string, form url.Values, params map[string]string, user *store.User) *http.Request {
	var body string
	if form != nil {
		body = form.Encode()
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	ctx := req.Context()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	return req.WithContext(ctx)
}

func TestCalendarShowRendersMonthlyCalendarAndNavigation(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	eventStore := newCalendarTestStore(
		store.CalendarItem{
			ID:        5,
			Title:     "Borrel",
			StartDate: time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local),
			EndDate:   time.Date(2026, 12, 28, 23, 0, 0, 0, time.Local),
		},
		store.CalendarItem{
			ID:        6,
			Title:     "Nieuwjaarsfeest",
			StartDate: time.Date(2027, 1, 1, 20, 0, 0, 0, time.Local),
			EndDate:   time.Date(2027, 1, 2, 1, 0, 0, 0, time.Local),
		},
	)
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: eventStore, Now: func() time.Time { return now }})

	rec := httptest.NewRecorder()
	handler.Show(rec, calendarRequest(http.MethodGet, "/agenda?jaar=2026&maand=12", nil, nil, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`id="agenda-month"`,
		"december 2026",
		">ma<",
		">zo<",
		"Borrel",
		"Nieuwjaarsfeest",
		`hx-get="/agenda/5/popup"`,
		`href="/agenda?jaar=2026&maand=11"`,
		`href="/agenda?jaar=2027&maand=1"`,
		"Download agenda (.ics)",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("agenda page does not contain %q", want)
		}
	}
	for _, forbidden := range []string{"Maandoverzicht", "Klik op een activiteit voor meer informatie", `id="agenda-month-select"`, `id="agenda-year"`, "Deze maand"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("agenda page should not contain %q", forbidden)
		}
	}
	if strings.Index(body, "Download agenda (.ics)") < strings.Index(body, `id="agenda-month"`) {
		t.Fatalf("ICS download card should appear below the calendar")
	}

	january := httptest.NewRecorder()
	handler.Show(january, calendarRequest(http.MethodGet, "/agenda?jaar=2027&maand=1", nil, nil, nil))
	januaryBody := html.UnescapeString(january.Body.String())
	if !strings.Contains(januaryBody, "januari 2027") || !strings.Contains(januaryBody, "Nieuwjaarsfeest") {
		t.Fatalf("january agenda page missing month content: %s", januaryBody)
	}

	partialReq := calendarRequest(http.MethodGet, "/agenda?jaar=2026&maand=12", nil, nil, nil)
	partialReq.Header.Set("HX-Request", "true")
	partial := httptest.NewRecorder()
	handler.Show(partial, partialReq)
	partialBody := partial.Body.String()
	if !strings.Contains(partialBody, `id="agenda-month"`) || !strings.Contains(partialBody, "Borrel") || strings.Contains(partialBody, "<!doctype html>") {
		t.Fatalf("HTMX agenda response should be the month calendar fragment: %s", partialBody)
	}
}

func TestCalendarPopupShowsGroupAttendanceAndComments(t *testing.T) {
	group := &store.Group{ID: 42, Name: "Feestcommissie", GroupType: "commissie"}
	start := time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local)
	eventStore := newCalendarTestStore(store.CalendarItem{
		ID:          5,
		Title:       "Borrel",
		Description: "Gezellige borrel",
		StartDate:   start,
		EndDate:     start.Add(3 * time.Hour),
		Location:    "Sociëteit",
		Group:       group,
	})
	eventStore.attendance[5] = map[uint]store.CalendarAttendance{
		7: {CalendarItemID: 5, UserID: 7, Status: store.AttendanceGoing, User: store.User{ID: 7, FirstName: "Emma", LastName: "Smit"}},
		8: {CalendarItemID: 5, UserID: 8, Status: store.AttendanceMaybe, User: store.User{ID: 8, FirstName: "Daan", LastName: "Visser"}},
	}
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: eventStore})
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit"}

	rec := httptest.NewRecorder()
	handler.Popup(rec, calendarRequest(http.MethodGet, "/agenda/5/popup", nil, map[string]string{"eventId": "5"}, user))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Borrel",
		"Gezellige borrel",
		"Sociëteit",
		"/webalmanak/groep/42",
		"Ben je erbij?",
		"Voeg toe aan agenda",
		`href="/agenda/5/agenda.ics"`,
		`hx-post="/agenda/5/aanwezigheid"`,
		`value="going"`,
		`aria-pressed="true"`,
		`value="maybe"`,
		`hx-post="/agenda/5/reacties"`,
		`hx-get="/agenda/5/reacties"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in calendar popup, got %s", want, body)
		}
	}
	if !strings.Contains(body, "1 gaan · 1 misschien") {
		t.Fatalf("expected attendance counts in popup: %s", body)
	}
	for _, unwanted := range []string{"Emma Smit", "Daan Visser"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("did not expect attendee name %q in calendar popup", unwanted)
		}
	}
}

func TestCalendarSetAttendanceUpdatesStatus(t *testing.T) {
	eventStore := newCalendarTestStore(store.CalendarItem{ID: 5, Title: "Borrel"})
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: eventStore})
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit"}

	rec := httptest.NewRecorder()
	handler.SetAttendance(rec, calendarRequest(http.MethodPost, "/agenda/5/aanwezigheid",
		url.Values{"status": {store.AttendanceMaybe}}, map[string]string{"eventId": "5"}, user))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := eventStore.attendance[5][7].Status; got != store.AttendanceMaybe {
		t.Fatalf("stored status = %q, want maybe", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, "1 misschien") || !strings.Contains(body, `aria-pressed="true"`) {
		t.Fatalf("unexpected attendance response: %s", body)
	}

	badRec := httptest.NewRecorder()
	handler.SetAttendance(badRec, calendarRequest(http.MethodPost, "/agenda/5/aanwezigheid",
		url.Values{"status": {"unknown"}}, map[string]string{"eventId": "5"}, user))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status code = %d, want 400", badRec.Code)
	}

	missingUserRec := httptest.NewRecorder()
	handler.SetAttendance(missingUserRec, calendarRequest(http.MethodPost, "/agenda/5/aanwezigheid",
		url.Values{"status": {store.AttendanceGoing}}, map[string]string{"eventId": "5"}, nil))
	if missingUserRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status code = %d, want 401", missingUserRec.Code)
	}
}

func TestCalendarCreateAndDeleteComment(t *testing.T) {
	eventStore := newCalendarTestStore(store.CalendarItem{ID: 5, Title: "Borrel"})
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: eventStore})
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}

	createRec := httptest.NewRecorder()
	handler.CreateComment(createRec, calendarRequest(http.MethodPost, "/agenda/5/reacties",
		url.Values{"content": {"  Wie komt er?  "}}, map[string]string{"eventId": "5"}, user))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status = %d, want 200: %s", createRec.Code, createRec.Body.String())
	}
	if len(eventStore.comments) != 1 || eventStore.comments[0].Content != "Wie komt er?" || eventStore.comments[0].AuthorID != 7 {
		t.Fatalf("unexpected comments: %+v", eventStore.comments)
	}
	if body := createRec.Body.String(); !strings.Contains(body, "Wie komt er?") || !strings.Contains(body, "Emma Smit") {
		t.Fatalf("unexpected create response: %s", body)
	}

	emptyRec := httptest.NewRecorder()
	handler.CreateComment(emptyRec, calendarRequest(http.MethodPost, "/agenda/5/reacties",
		url.Values{"content": {"   "}}, map[string]string{"eventId": "5"}, user))
	if emptyRec.Code != http.StatusBadRequest || !strings.Contains(emptyRec.Body.String(), "Reactie mag niet leeg zijn") {
		t.Fatalf("unexpected empty comment response: %d %s", emptyRec.Code, emptyRec.Body.String())
	}

	other := &store.User{ID: 8, FirstName: "Daan", LastName: "Visser"}
	forbiddenRec := httptest.NewRecorder()
	handler.DeleteComment(forbiddenRec, calendarRequest(http.MethodDelete, "/agenda/5/reacties/1",
		nil, map[string]string{"eventId": "5", "commentId": "1"}, other))
	if forbiddenRec.Code != http.StatusForbidden {
		t.Fatalf("other user delete status = %d, want 403", forbiddenRec.Code)
	}

	deleteRec := httptest.NewRecorder()
	handler.DeleteComment(deleteRec, calendarRequest(http.MethodDelete, "/agenda/5/reacties/1",
		nil, map[string]string{"eventId": "5", "commentId": "1"}, user))
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200: %s", deleteRec.Code, deleteRec.Body.String())
	}
	if len(eventStore.comments) != 0 {
		t.Fatalf("comments = %d, want 0 after delete", len(eventStore.comments))
	}
	if !strings.Contains(deleteRec.Body.String(), "Nog geen reacties.") {
		t.Fatalf("expected empty comments state after delete: %s", deleteRec.Body.String())
	}
}

func TestCalendarDayShowsGroupAndAttendanceCounts(t *testing.T) {
	group := &store.Group{ID: 42, Name: "Feestcommissie", GroupType: "commissie"}
	eventStore := newCalendarTestStore(store.CalendarItem{
		ID:        5,
		Title:     "Borrel",
		StartDate: time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local),
		EndDate:   time.Date(2026, 12, 28, 23, 0, 0, 0, time.Local),
		Location:  "Sociëteit",
		Group:     group,
	})
	eventStore.attendance[5] = map[uint]store.CalendarAttendance{
		1: {CalendarItemID: 5, UserID: 1, Status: store.AttendanceGoing},
		2: {CalendarItemID: 5, UserID: 2, Status: store.AttendanceMaybe},
		3: {CalendarItemID: 5, UserID: 3, Status: store.AttendanceMaybe},
	}
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: eventStore})

	rec := httptest.NewRecorder()
	handler.Day(rec, calendarRequest(http.MethodGet, "/agenda/0", nil, map[string]string{"day": "0"}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Borrel",
		"Sociëteit",
		"Feestcommissie",
		"1 gaan · 2 misschien",
		`hx-get="/agenda/5/popup"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in calendar day, got %s", want, body)
		}
	}
}

func TestCalendarDayReturnsStyledErrorsAndEmptyState(t *testing.T) {
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: newCalendarTestStore()})

	invalid := httptest.NewRecorder()
	handler.Day(invalid, calendarRequest(http.MethodGet, "/agenda/abc", nil, map[string]string{"day": "abc"}, nil))
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), "Ongeldige agendadag.") {
		t.Fatalf("invalid day status=%d body=%s", invalid.Code, invalid.Body.String())
	}

	empty := httptest.NewRecorder()
	handler.Day(empty, calendarRequest(http.MethodGet, "/agenda/0", nil, map[string]string{"day": "0"}, nil))
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), "Geen geplande activiteiten.") || !strings.Contains(empty.Body.String(), "event-busy-outline") {
		t.Fatalf("empty agenda status=%d body=%s", empty.Code, empty.Body.String())
	}
}

func TestCalendarEventICSAndAgendaExport(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 12, 29, 20, 0, 0, 0, time.Local)
	eventStore := newCalendarTestStore(
		store.CalendarItem{ID: 5, Title: "Borrel", Description: "Gezellig", Location: "Sociëteit", StartDate: start, EndDate: start.Add(2 * time.Hour)},
		store.CalendarItem{ID: 6, Title: "Feest", StartDate: start.Add(24 * time.Hour), EndDate: start.Add(28 * time.Hour)},
	)
	handler := NewCalendarHandler(CalendarHandlerParams{CalendarStore: eventStore, Now: func() time.Time { return now }})

	eventRec := httptest.NewRecorder()
	handler.EventICS(eventRec, calendarRequest(http.MethodGet, "/agenda/5/agenda.ics", nil, map[string]string{"eventId": "5"}, nil))
	if eventRec.Code != http.StatusOK {
		t.Fatalf("event ICS status = %d, want 200", eventRec.Code)
	}
	if ct := eventRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/calendar") {
		t.Fatalf("unexpected Content-Type %q", ct)
	}
	if cd := eventRec.Header().Get("Content-Disposition"); !strings.Contains(cd, "sint-jansbrug-agenda-5.ics") {
		t.Fatalf("unexpected Content-Disposition %q", cd)
	}
	eventBody := eventRec.Body.String()
	for _, want := range []string{"BEGIN:VCALENDAR", "UID:sjb-event-5@sintjansbrug.nl", "SUMMARY:Borrel", "LOCATION:Sociëteit", "DTSTAMP:20261228T120000Z"} {
		if !strings.Contains(eventBody, want) {
			t.Fatalf("expected %q in event ICS: %s", want, eventBody)
		}
	}

	exportRec := httptest.NewRecorder()
	handler.ExportICS(exportRec, calendarRequest(http.MethodGet, "/agenda/export.ics", nil, nil, nil))
	if exportRec.Code != http.StatusOK {
		t.Fatalf("export ICS status = %d, want 200", exportRec.Code)
	}
	if cd := exportRec.Header().Get("Content-Disposition"); !strings.Contains(cd, "sint-jansbrug-agenda.ics") {
		t.Fatalf("unexpected export Content-Disposition %q", cd)
	}
	exportBody := exportRec.Body.String()
	if strings.Count(exportBody, "BEGIN:VEVENT") != 2 || !strings.Contains(exportBody, "X-WR-CALNAME:Sint Jansbrug agenda") {
		t.Fatalf("unexpected export ICS: %s", exportBody)
	}
}
