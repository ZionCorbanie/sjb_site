package admin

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

	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type agendaAdminCalendarStore struct {
	store.CalendarStore
	items      map[uint]store.CalendarItem
	nextID     uint
	counts     map[uint]store.CalendarAttendanceCounts
	created    []store.CalendarItem
	updated    []store.CalendarItem
	deletedIDs []uint
}

func newAgendaAdminCalendarStore() *agendaAdminCalendarStore {
	return &agendaAdminCalendarStore{
		items:  map[uint]store.CalendarItem{},
		counts: map[uint]store.CalendarAttendanceCounts{},
	}
}

func (s *agendaAdminCalendarStore) CreateCalendarItem(item *store.CalendarItem) error {
	s.nextID++
	item.ID = s.nextID
	s.items[item.ID] = *item
	s.created = append(s.created, *item)
	return nil
}
func (s *agendaAdminCalendarStore) UpdateCalendarItem(item *store.CalendarItem) error {
	if _, ok := s.items[item.ID]; !ok {
		return errors.New("not found")
	}
	s.items[item.ID] = *item
	s.updated = append(s.updated, *item)
	return nil
}
func (s *agendaAdminCalendarStore) DeleteCalendarItem(id uint) error {
	delete(s.items, id)
	s.deletedIDs = append(s.deletedIDs, id)
	return nil
}
func (s *agendaAdminCalendarStore) ListCalendarItems(int) ([]store.CalendarItem, error) {
	items := []store.CalendarItem{}
	for _, item := range s.items {
		items = append(items, item)
	}
	return items, nil
}
func (s *agendaAdminCalendarStore) GetCalendarItemsOverlapping(from, to time.Time) ([]store.CalendarItem, error) {
	items := []store.CalendarItem{}
	for _, item := range s.items {
		end := item.EndDate
		if end.IsZero() || !end.After(item.StartDate) {
			end = item.StartDate.Add(time.Hour)
		}
		if item.StartDate.Before(to) && end.After(from) {
			items = append(items, item)
		}
	}
	return items, nil
}
func (s *agendaAdminCalendarStore) GetCalendarItem(id string) (*store.CalendarItem, error) {
	value, _ := strconv.ParseUint(id, 10, 64)
	item, ok := s.items[uint(value)]
	if !ok {
		return nil, errors.New("not found")
	}
	return &item, nil
}
func (s *agendaAdminCalendarStore) GetCalendarAttendanceCounts(ids []uint) (map[uint]store.CalendarAttendanceCounts, error) {
	result := map[uint]store.CalendarAttendanceCounts{}
	for _, id := range ids {
		if count, ok := s.counts[id]; ok {
			result[id] = count
		}
	}
	return result, nil
}

type agendaAdminGroupStore struct {
	store.GroupStore
	groups []store.Group
}

func (s *agendaAdminGroupStore) GetAllGroups() (*[]store.Group, error) {
	list := append([]store.Group(nil), s.groups...)
	return &list, nil
}
func (s *agendaAdminGroupStore) GetGroup(id string) (*store.Group, error) {
	for _, group := range s.groups {
		if id == strconv.FormatUint(uint64(group.ID), 10) {
			copy := group
			return &copy, nil
		}
	}
	return nil, errors.New("not found")
}

func agendaAdminRequest(method, target string, form url.Values, params map[string]string) *http.Request {
	body := ""
	if form != nil {
		body = form.Encode()
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, newChiRouteContext(params))
	return req.WithContext(ctx)
}

func newChiRouteContext(params map[string]string) *chi.Context {
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	return rctx
}

func TestAdminAgendaCreatesUpdatesAndDeletesEventWithGroup(t *testing.T) {
	calendarStore := newAgendaAdminCalendarStore()
	groupStore := &agendaAdminGroupStore{groups: []store.Group{{ID: 42, Name: "Feestcommissie", GroupType: "commissie"}}}
	activity := &stubAdminActivityStore{}
	handler := NewAgendaHandler(AgendaHandlerParams{CalendarStore: calendarStore, GroupStore: groupStore, ActivityStore: activity})

	form := url.Values{
		"title":       {"  Borrel  "},
		"description": {"Gezellig"},
		"start":       {"2026-12-28T20:00"},
		"end":         {"2026-12-28T23:00"},
		"location":    {"Sociëteit"},
		"group_id":    {"42"},
	}
	rec := httptest.NewRecorder()
	handler.Create(rec, agendaAdminRequest(http.MethodPost, "/admin/agenda", form, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(calendarStore.created) != 1 {
		t.Fatalf("created = %d, want 1", len(calendarStore.created))
	}
	created := calendarStore.created[0]
	if created.Title != "Borrel" || created.GroupID == nil || *created.GroupID != 42 || created.StartDate.Format("2006-01-02T15:04") != "2026-12-28T20:00" {
		t.Fatalf("unexpected created event: %+v", created)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Borrel") || !strings.Contains(body, "Feestcommissie") {
		t.Fatalf("expected created event in admin list: %s", body)
	}

	updateRec := httptest.NewRecorder()
	updateForm := url.Values{
		"title":       {"Feestavond"},
		"description": {"Dansfeest"},
		"start":       {"2026-12-29T21:00"},
		"end":         {"2026-12-30T01:00"},
		"location":    {"Grote zaal"},
		"group_id":    {""},
	}
	handler.Update(updateRec, agendaAdminRequest(http.MethodPost, "/admin/agenda/1", updateForm, map[string]string{"eventId": "1"}))
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d, want 200: %s", updateRec.Code, updateRec.Body.String())
	}
	updated := calendarStore.updated[0]
	if updated.ID != 1 || updated.Title != "Feestavond" || updated.GroupID != nil {
		t.Fatalf("unexpected updated event: %+v", updated)
	}

	deleteRec := httptest.NewRecorder()
	handler.Delete(deleteRec, agendaAdminRequest(http.MethodDelete, "/admin/agenda/1", nil, map[string]string{"eventId": "1"}))
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200: %s", deleteRec.Code, deleteRec.Body.String())
	}
	if len(calendarStore.deletedIDs) != 1 || calendarStore.deletedIDs[0] != 1 {
		t.Fatalf("deleted IDs = %v, want [1]", calendarStore.deletedIDs)
	}
}

func TestAdminAgendaIndexShowsMonthCalendarAndNavigation(t *testing.T) {
	calendarStore := newAgendaAdminCalendarStore()
	calendarStore.items[1] = store.CalendarItem{
		ID: 1, Title: "Borrel", Location: "Sociëteit",
		StartDate: time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local),
		EndDate:   time.Date(2026, 12, 28, 23, 0, 0, 0, time.Local),
	}
	calendarStore.counts[1] = store.CalendarAttendanceCounts{Going: 2, Maybe: 1}
	calendarStore.items[2] = store.CalendarItem{
		ID: 2, Title: "Nieuwjaarsfeest",
		StartDate: time.Date(2027, 1, 1, 20, 0, 0, 0, time.Local),
		EndDate:   time.Date(2027, 1, 2, 1, 0, 0, 0, time.Local),
	}
	groupStore := &agendaAdminGroupStore{groups: []store.Group{{ID: 42, Name: "Feestcommissie", GroupType: "commissie"}}}
	handler := NewAgendaHandler(AgendaHandlerParams{
		CalendarStore: calendarStore,
		GroupStore:    groupStore,
		ActivityStore: &stubAdminActivityStore{},
		Now:           func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local) },
	})

	rec := httptest.NewRecorder()
	handler.Index(rec, agendaAdminRequest(http.MethodGet, "/admin/agenda?jaar=2026&maand=12", nil, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`id="agenda-admin"`,
		"Maandoverzicht",
		"Activiteiten in december 2026",
		"Borrel",
		`hx-get="/admin/agenda/1?jaar=2026&maand=12"`,
		`hx-delete="/admin/agenda/1?jaar=2026&maand=12"`,
		`href="/admin/agenda?jaar=2026&maand=11"`,
		`href="/admin/agenda?jaar=2027&maand=1"`,
		`id="agenda-month-select"`,
		`id="agenda-year"`,
		"Deze maand",
		"2 ja · 1 misschien",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("admin agenda does not contain %q", want)
		}
	}
	january := httptest.NewRecorder()
	handler.Index(january, agendaAdminRequest(http.MethodGet, "/admin/agenda?jaar=2027&maand=1", nil, nil))
	januaryBody := html.UnescapeString(january.Body.String())
	for _, want := range []string{"januari 2027", "Activiteiten in januari 2027", "Nieuwjaarsfeest"} {
		if !strings.Contains(januaryBody, want) {
			t.Fatalf("january admin agenda does not contain %q", want)
		}
	}
}

func TestAdminAgendaRejectsInvalidDatesAndGroups(t *testing.T) {
	calendarStore := newAgendaAdminCalendarStore()
	groupStore := &agendaAdminGroupStore{groups: []store.Group{{ID: 42, Name: "Feestcommissie"}}}
	handler := NewAgendaHandler(AgendaHandlerParams{CalendarStore: calendarStore, GroupStore: groupStore, ActivityStore: &stubAdminActivityStore{}})

	invalidDate := url.Values{
		"title": {"Borrel"}, "start": {"2026-12-28T23:00"}, "end": {"2026-12-28T20:00"},
	}
	rec := httptest.NewRecorder()
	handler.Create(rec, agendaAdminRequest(http.MethodPost, "/admin/agenda", invalidDate, nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Het einde moet na de start liggen") {
		t.Fatalf("unexpected invalid date response: %d %s", rec.Code, rec.Body.String())
	}

	invalidGroup := url.Values{
		"title": {"Borrel"}, "start": {"2026-12-28T20:00"}, "end": {"2026-12-28T23:00"}, "group_id": {"999"},
	}
	rec = httptest.NewRecorder()
	handler.Create(rec, agendaAdminRequest(http.MethodPost, "/admin/agenda", invalidGroup, nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Kies een geldige groep") {
		t.Fatalf("unexpected invalid group response: %d %s", rec.Code, rec.Body.String())
	}
	if len(calendarStore.created) != 0 {
		t.Fatalf("expected no event to be created")
	}

}
