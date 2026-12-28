package afschrijfmap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	afschrijfdomain "sjb_site/internal/afschrijfmap"
	"sjb_site/internal/mail"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type fakeAfschrijfStore struct {
	resources             map[uint]store.AfschrijfResource
	reservations          map[uint]store.AfschrijfReservation
	reservationResources  map[uint][]uint
	blocks                map[uint]store.AfschrijfBlock
	users                 map[uint]store.User
	nextResourceID        uint
	nextReservationID     uint
	nextBlockID           uint
	createReservationsErr error
}

func newFakeAfschrijfStore() *fakeAfschrijfStore {
	return &fakeAfschrijfStore{
		resources:            map[uint]store.AfschrijfResource{},
		reservations:         map[uint]store.AfschrijfReservation{},
		reservationResources: map[uint][]uint{},
		blocks:               map[uint]store.AfschrijfBlock{},
		users:                map[uint]store.User{},
		nextResourceID:       1,
		nextReservationID:    1,
		nextBlockID:          1,
	}
}

func (s *fakeAfschrijfStore) ListResources() (*[]store.AfschrijfResource, error) {
	resources := make([]store.AfschrijfResource, 0, len(s.resources))
	for _, resource := range s.resources {
		resources = append(resources, resource)
	}
	sort.SliceStable(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
	return &resources, nil
}

func (s *fakeAfschrijfStore) ListActiveResources() (*[]store.AfschrijfResource, error) {
	all, _ := s.ListResources()
	resources := make([]store.AfschrijfResource, 0, len(*all))
	for _, resource := range *all {
		if resource.Active {
			resources = append(resources, resource)
		}
	}
	return &resources, nil
}

func (s *fakeAfschrijfStore) GetResource(id uint) (*store.AfschrijfResource, error) {
	resource, ok := s.resources[id]
	if !ok {
		return nil, nil
	}
	return &resource, nil
}

func (s *fakeAfschrijfStore) CreateResource(resource *store.AfschrijfResource) error {
	if resource.ID == 0 {
		resource.ID = s.nextResourceID
		s.nextResourceID++
	}
	s.resources[resource.ID] = *resource
	return nil
}

func (s *fakeAfschrijfStore) UpdateResource(resource *store.AfschrijfResource) error {
	if _, ok := s.resources[resource.ID]; !ok {
		return errors.New("not found")
	}
	s.resources[resource.ID] = *resource
	return nil
}

func (s *fakeAfschrijfStore) DeleteResource(id uint) error {
	delete(s.resources, id)
	for blockID, block := range s.blocks {
		if block.ResourceID == id {
			delete(s.blocks, blockID)
		}
	}
	for reservationID := range s.reservations {
		remaining := make([]uint, 0, len(s.reservationResources[reservationID]))
		for _, resourceID := range s.reservationResources[reservationID] {
			if resourceID != id {
				remaining = append(remaining, resourceID)
			}
		}
		if len(remaining) == 0 {
			delete(s.reservations, reservationID)
			delete(s.reservationResources, reservationID)
			continue
		}
		s.reservationResources[reservationID] = remaining
	}
	return nil
}

func (s *fakeAfschrijfStore) resourcesForIDs(ids []uint) []store.AfschrijfResource {
	resources := make([]store.AfschrijfResource, 0, len(ids))
	for _, id := range ids {
		if resource, ok := s.resources[id]; ok {
			resources = append(resources, resource)
		}
	}
	sort.SliceStable(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
	return resources
}

func (s *fakeAfschrijfStore) hydrate(reservation store.AfschrijfReservation) store.AfschrijfReservation {
	reservation.Resources = s.resourcesForIDs(s.reservationResources[reservation.ID])
	if reservation.User.ID == 0 {
		if user, ok := s.users[reservation.UserID]; ok {
			reservation.User = user
		}
	}
	return reservation
}

func sortFakeReservations(reservations []store.AfschrijfReservation) {
	sort.SliceStable(reservations, func(i, j int) bool {
		if reservations[i].Date != reservations[j].Date {
			return reservations[i].Date < reservations[j].Date
		}
		if reservations[i].StartSlot != reservations[j].StartSlot {
			return reservations[i].StartSlot < reservations[j].StartSlot
		}
		return reservations[i].ID < reservations[j].ID
	})
}

func (s *fakeAfschrijfStore) ListActiveReservationsBetween(startDate, endDate string) (*[]store.AfschrijfReservation, error) {
	reservations := make([]store.AfschrijfReservation, 0)
	for _, reservation := range s.reservations {
		if reservation.Date < startDate || reservation.Date > endDate {
			continue
		}
		if reservation.Status != store.ReservationStatusPending && reservation.Status != store.ReservationStatusApproved {
			continue
		}
		reservations = append(reservations, s.hydrate(reservation))
	}
	sortFakeReservations(reservations)
	return &reservations, nil
}

func (s *fakeAfschrijfStore) ListReservationsByUser(userID uint) (*[]store.AfschrijfReservation, error) {
	reservations := make([]store.AfschrijfReservation, 0)
	for _, reservation := range s.reservations {
		if reservation.UserID == userID {
			reservations = append(reservations, s.hydrate(reservation))
		}
	}
	sortFakeReservations(reservations)
	return &reservations, nil
}

func (s *fakeAfschrijfStore) ListPendingReservations() (*[]store.AfschrijfReservation, error) {
	reservations := make([]store.AfschrijfReservation, 0)
	for _, reservation := range s.reservations {
		if reservation.Status == store.ReservationStatusPending {
			reservations = append(reservations, s.hydrate(reservation))
		}
	}
	sortFakeReservations(reservations)
	return &reservations, nil
}

func (s *fakeAfschrijfStore) ListApprovedReservationsFrom(date string) (*[]store.AfschrijfReservation, error) {
	reservations := make([]store.AfschrijfReservation, 0)
	for _, reservation := range s.reservations {
		if reservation.Status == store.ReservationStatusApproved && reservation.Date >= date {
			reservations = append(reservations, s.hydrate(reservation))
		}
	}
	sortFakeReservations(reservations)
	return &reservations, nil
}

func (s *fakeAfschrijfStore) GetReservation(id uint) (*store.AfschrijfReservation, error) {
	reservation, ok := s.reservations[id]
	if !ok {
		return nil, nil
	}
	hydrated := s.hydrate(reservation)
	return &hydrated, nil
}

func (s *fakeAfschrijfStore) CreateReservations(reservations []*store.AfschrijfReservation, resourceIDs []uint) error {
	if s.createReservationsErr != nil {
		return s.createReservationsErr
	}
	for _, reservation := range reservations {
		if reservation.ID == 0 {
			reservation.ID = s.nextReservationID
			s.nextReservationID++
		}
		if reservation.User.ID == 0 {
			if user, ok := s.users[reservation.UserID]; ok {
				reservation.User = user
			}
		}
		s.reservations[reservation.ID] = *reservation
		s.reservationResources[reservation.ID] = append([]uint(nil), resourceIDs...)
		reservation.Resources = s.resourcesForIDs(resourceIDs)
	}
	return nil
}

func (s *fakeAfschrijfStore) UpdateReservation(reservation *store.AfschrijfReservation, resourceIDs []uint) error {
	if _, ok := s.reservations[reservation.ID]; !ok {
		return errors.New("not found")
	}
	stored := s.reservations[reservation.ID]
	stored.Grouping = reservation.Grouping
	stored.Title = reservation.Title
	stored.Description = reservation.Description
	stored.Date = reservation.Date
	stored.StartSlot = reservation.StartSlot
	stored.EndSlot = reservation.EndSlot
	s.reservations[reservation.ID] = stored
	s.reservationResources[reservation.ID] = append([]uint(nil), resourceIDs...)
	return nil
}

func (s *fakeAfschrijfStore) UpdateReservationStatus(id uint, status string) error {
	reservation, ok := s.reservations[id]
	if !ok {
		return errors.New("not found")
	}
	reservation.Status = status
	reservation.UpdatedAt = time.Now()
	s.reservations[id] = reservation
	return nil
}

func (s *fakeAfschrijfStore) DeleteStaleReservations(cutoff time.Time) (int64, error) {
	var deleted int64
	for id, reservation := range s.reservations {
		if (reservation.Status == store.ReservationStatusRejected || reservation.Status == store.ReservationStatusCancelled) && reservation.UpdatedAt.Before(cutoff) {
			delete(s.reservations, id)
			delete(s.reservationResources, id)
			deleted++
		}
	}
	return deleted, nil
}

func (s *fakeAfschrijfStore) HasReservationConflict(resourceIDs []uint, date string, startSlot, endSlot int, excludeReservationID uint) (bool, error) {
	if len(resourceIDs) == 0 {
		return false, nil
	}
	for id, reservation := range s.reservations {
		if id == excludeReservationID || reservation.Date != date {
			continue
		}
		if reservation.Status != store.ReservationStatusPending && reservation.Status != store.ReservationStatusApproved {
			continue
		}
		if reservation.StartSlot >= endSlot || reservation.EndSlot <= startSlot {
			continue
		}
		for _, resourceID := range s.reservationResources[id] {
			for _, wanted := range resourceIDs {
				if resourceID == wanted {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

func sortFakeBlocks(blocks []store.AfschrijfBlock) {
	sort.SliceStable(blocks, func(i, j int) bool {
		if blocks[i].Date != blocks[j].Date {
			return blocks[i].Date < blocks[j].Date
		}
		if blocks[i].StartSlot != blocks[j].StartSlot {
			return blocks[i].StartSlot < blocks[j].StartSlot
		}
		if blocks[i].ResourceID != blocks[j].ResourceID {
			return blocks[i].ResourceID < blocks[j].ResourceID
		}
		return blocks[i].ID < blocks[j].ID
	})
}

func (s *fakeAfschrijfStore) ListBlocksBetween(startDate, endDate string) (*[]store.AfschrijfBlock, error) {
	blocks := make([]store.AfschrijfBlock, 0)
	for _, block := range s.blocks {
		if block.Date >= startDate && block.Date <= endDate {
			blocks = append(blocks, block)
		}
	}
	sortFakeBlocks(blocks)
	return &blocks, nil
}

func (s *fakeAfschrijfStore) ListAllBlocks() (*[]store.AfschrijfBlock, error) {
	blocks := make([]store.AfschrijfBlock, 0, len(s.blocks))
	for _, block := range s.blocks {
		blocks = append(blocks, block)
	}
	sortFakeBlocks(blocks)
	return &blocks, nil
}

func (s *fakeAfschrijfStore) GetBlock(id uint) (*store.AfschrijfBlock, error) {
	block, ok := s.blocks[id]
	if !ok {
		return nil, nil
	}
	return &block, nil
}

func (s *fakeAfschrijfStore) CreateBlocks(blocks []*store.AfschrijfBlock) error {
	for _, block := range blocks {
		if block.ID == 0 {
			block.ID = s.nextBlockID
			s.nextBlockID++
		}
		s.blocks[block.ID] = *block
	}
	return nil
}

func (s *fakeAfschrijfStore) DeleteBlock(id uint) error {
	delete(s.blocks, id)
	return nil
}

func (s *fakeAfschrijfStore) DeleteBlockSeries(seriesID string) error {
	if seriesID == "" {
		return nil
	}
	for id, block := range s.blocks {
		if block.SeriesID == seriesID {
			delete(s.blocks, id)
		}
	}
	return nil
}

func (s *fakeAfschrijfStore) HasBlockConflict(resourceIDs []uint, date string, startSlot, endSlot int) (bool, error) {
	for _, block := range s.blocks {
		if block.Date != date || block.StartSlot >= endSlot || block.EndSlot <= startSlot {
			continue
		}
		for _, resourceID := range resourceIDs {
			if block.ResourceID == resourceID {
				return true, nil
			}
		}
	}
	return false, nil
}

type recordingAfschrijfActivity struct {
	entries []store.ActivityLog
}

func (s *recordingAfschrijfActivity) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}

func (s *recordingAfschrijfActivity) GetActivities(store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return &[]store.ActivityLog{}, 0, nil
}

func (s *recordingAfschrijfActivity) GetRecentActivities(int) (*[]store.ActivityLog, error) {
	return &[]store.ActivityLog{}, nil
}

type recordingAfschrijfMailer struct {
	mu       sync.Mutex
	messages []mail.Message
}

func (m *recordingAfschrijfMailer) SendMail(ctx context.Context, message mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, message)
	return nil
}

func (m *recordingAfschrijfMailer) snapshot() []mail.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mail.Message(nil), m.messages...)
}

type afschrijfFixture struct {
	store    *fakeAfschrijfStore
	activity *recordingAfschrijfActivity
	mailer   *recordingAfschrijfMailer
	handler  *Handler
	admin    *store.User
	member   *store.User
	other    *store.User
	now      time.Time
}

func newAfschrijfFixture(t *testing.T) *afschrijfFixture {
	t.Helper()
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, afschrijfdomain.Location())
	fakeStore := newFakeAfschrijfStore()
	admin := &store.User{ID: 1, Email: "admin@sjb.local", FirstName: "Beheerder", LastName: "Sint Jansbrug", Username: "admin", UserType: "admin"}
	member := &store.User{ID: 2, Email: "lid@sjb.local", FirstName: "Jan", LastName: "Jansen", Username: "lid", UserType: "lid"}
	other := &store.User{ID: 3, Email: "ander@sjb.local", FirstName: "Piet", LastName: "Pietersen", Username: "ander", UserType: "lid"}
	fakeStore.users[admin.ID] = *admin
	fakeStore.users[member.ID] = *member
	fakeStore.users[other.ID] = *other
	activity := &recordingAfschrijfActivity{}
	mailer := &recordingAfschrijfMailer{}
	handler := NewHandler(HandlerParams{
		Store:         fakeStore,
		ActivityStore: activity,
		Mailer:        mailer,
		AppBaseURL:    "https://sjb.test",
		Now:           func() time.Time { return now },
		Logger:        slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	})
	fixture := &afschrijfFixture{
		store:    fakeStore,
		activity: activity,
		mailer:   mailer,
		handler:  handler,
		admin:    admin,
		member:   member,
		other:    other,
		now:      now,
	}
	fixture.addResource("Achterzaal", true)
	fixture.addResource("Beamer", true)
	return fixture
}

func (f *afschrijfFixture) addResource(name string, active bool) store.AfschrijfResource {
	resource := store.AfschrijfResource{ID: f.store.nextResourceID, Name: name, Active: active}
	f.store.nextResourceID++
	f.store.resources[resource.ID] = resource
	return resource
}

func (f *afschrijfFixture) waitForMailCount(t *testing.T, want int) []mail.Message {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		messages := f.mailer.snapshot()
		if len(messages) >= want {
			return messages
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d mails, got %d", want, len(messages))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *afschrijfFixture) addReservation(userID uint, title, description, date string, startSlot, endSlot int, status, seriesID string, resourceIDs ...uint) store.AfschrijfReservation {
	reservation := &store.AfschrijfReservation{
		UserID:      userID,
		Grouping:    "Testgroep",
		Title:       title,
		Description: description,
		Date:        date,
		StartSlot:   startSlot,
		EndSlot:     endSlot,
		Status:      status,
		SeriesID:    seriesID,
	}
	_ = f.store.CreateReservations([]*store.AfschrijfReservation{reservation}, resourceIDs)
	stored, _ := f.store.GetReservation(reservation.ID)
	return *stored
}

func (f *afschrijfFixture) addBlock(resourceID uint, date string, startSlot, endSlot int, title, seriesID string) store.AfschrijfBlock {
	block := &store.AfschrijfBlock{
		ResourceID: resourceID,
		Title:      title,
		Date:       date,
		StartSlot:  startSlot,
		EndSlot:    endSlot,
		SeriesID:   seriesID,
	}
	_ = f.store.CreateBlocks([]*store.AfschrijfBlock{block})
	return *block
}

func afschrijfRequest(method, target string, values url.Values, params map[string]string, user *store.User) *http.Request {
	var body *strings.Reader
	if values != nil {
		body = strings.NewReader(values.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if values != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if len(params) > 0 {
		rctx := chi.NewRouteContext()
		for key, value := range params {
			rctx.URLParams.Add(key, value)
		}
		ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	}
	return req.WithContext(ctx)
}

func reservationFormValues(date string, start, end int, resourceIDs []uint, grouping, title, description string) url.Values {
	values := url.Values{
		"datum":        {date},
		"start":        {strconv.Itoa(start)},
		"eind":         {strconv.Itoa(end)},
		"groepering":   {grouping},
		"titel":        {title},
		"beschrijving": {description},
	}
	for _, id := range resourceIDs {
		values.Add("resources", strconv.FormatUint(uint64(id), 10))
	}
	return values
}

func TestDayPageResourcePageAndPopupsShowCalendarDetails(t *testing.T) {
	f := newAfschrijfFixture(t)
	f.addReservation(f.member.ID, "Borrel", "Gezellige avond", "2026-12-25", 24, 32, store.ReservationStatusApproved, "", 1, 2)
	f.addReservation(f.member.ID, "Vergadering", "Overleg", "2026-12-25", 4, 8, store.ReservationStatusPending, "", 1)
	f.addBlock(2, "2026-12-25", 0, 48, "Kapot", "")

	rec := httptest.NewRecorder()
	f.handler.Day(rec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap?datum=2026-12-25", nil, nil, f.member))
	if rec.Code != http.StatusOK {
		t.Fatalf("day page status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Achterzaal",
		"Beamer",
		"Borrel",
		"Vergadering",
		"Jan Jansen",
		"Kapot",
		"Geblokkeerd",
		"Aangevraagd",
		"Goedgekeurd",
		"22:00 – 02:00",
		`data-schedule-grid`,
		`schedule-timeline-backdrop`,
		`data-schedule-toggle`,
		`aria-label="Objecten in-/klappen"`,
		`class="schedule-label-short text-xs font-semibold text-neutral-900 hover:text-red-700" data-schedule-short title="Achterzaal">ACH</a>`,
		`href="/leden/afschrijfmap/object/1?start=2026-12-25"`,
		`hx-get="/leden/afschrijfmap/reservatie/1"`,
		`hx-get="/leden/afschrijfmap/blokkade/1"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("day page does not contain %q", want)
		}
	}
	if !strings.Contains(body, "left: calc(50.0000% + 0.125rem)") || !strings.Contains(body, "width: calc(16.6667% - 0.25rem)") {
		t.Fatalf("day page does not contain positioned block style")
	}
	if strings.Contains(body, "Afschrijfmap beheren") {
		t.Fatalf("regular member should not see admin link on day page")
	}
	if strings.Contains(body, "Oud object") {
		t.Fatalf("inactive resource without reservations should be hidden")
	}

	adminRec := httptest.NewRecorder()
	f.handler.Day(adminRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap?datum=2026-12-25", nil, nil, f.admin))
	if !strings.Contains(adminRec.Body.String(), `href="/admin/afschrijfmap"`) {
		t.Fatalf("admin should see afschrijfmap management link")
	}

	popupRec := httptest.NewRecorder()
	f.handler.ReservationPopup(popupRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/reservatie/1", nil, map[string]string{"reservationId": "1"}, f.member))
	popupBody := popupRec.Body.String()
	for _, want := range []string{"Borrel", "Gezellige avond", "Testgroep", "Jan Jansen", "Achterzaal, Beamer", "Goedgekeurd", "22:00 – 02:00"} {
		if !strings.Contains(popupBody, want) {
			t.Fatalf("reservation popup does not contain %q", want)
		}
	}

	pendingPopup := httptest.NewRecorder()
	f.handler.ReservationPopup(pendingPopup, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/reservatie/2", nil, map[string]string{"reservationId": "2"}, f.member))
	if !strings.Contains(pendingPopup.Body.String(), "/leden/afschrijfmap/mijn/2/bewerken") {
		t.Fatalf("owner should see edit link for pending reservation popup")
	}

	blockPopup := httptest.NewRecorder()
	f.handler.BlockPopup(blockPopup, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/blokkade/1", nil, map[string]string{"blockId": "1"}, f.member))
	for _, want := range []string{"Kapot", "Beamer", "Geblokkeerd", "Hele dag"} {
		if !strings.Contains(blockPopup.Body.String(), want) {
			t.Fatalf("block popup does not contain %q", want)
		}
	}

	resourceRec := httptest.NewRecorder()
	f.handler.Resource(resourceRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/object/1?start=2026-12-25", nil, map[string]string{"resourceId": "1"}, f.member))
	if resourceRec.Code != http.StatusOK {
		t.Fatalf("resource page status=%d body=%q", resourceRec.Code, resourceRec.Body.String())
	}
	resourceBody := resourceRec.Body.String()
	for _, want := range []string{"Achterzaal", "Vandaag", "Borrel", "Vergadering", "25 dec", "7 jan", "Dit object reserveren", "/leden/afschrijfmap/nieuw?datum=2026-12-25&amp;object=1"} {
		if !strings.Contains(resourceBody, want) {
			t.Fatalf("resource page does not contain %q", want)
		}
	}
	if strings.Contains(resourceBody, "Kapot") {
		t.Fatalf("resource page for Achterzaal should not show Beamer block")
	}

	inactive := f.addResource("Oud object", false)
	inactiveRec := httptest.NewRecorder()
	f.handler.Resource(inactiveRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/object/"+strconv.FormatUint(uint64(inactive.ID), 10), nil, map[string]string{"resourceId": strconv.FormatUint(uint64(inactive.ID), 10)}, f.member))
	if !strings.Contains(inactiveRec.Body.String(), "momenteel inactief") {
		t.Fatalf("inactive resource page should show inactive notice")
	}

	for _, tc := range []struct {
		name    string
		target  string
		handler http.HandlerFunc
		params  map[string]string
		status  int
	}{
		{name: "invalid day", target: "/leden/afschrijfmap?datum=foo", handler: f.handler.Day, status: http.StatusBadRequest},
		{name: "missing resource", target: "/leden/afschrijfmap/object/99", handler: f.handler.Resource, params: map[string]string{"resourceId": "99"}, status: http.StatusNotFound},
		{name: "missing reservation popup", target: "/leden/afschrijfmap/reservatie/99", handler: f.handler.ReservationPopup, params: map[string]string{"reservationId": "99"}, status: http.StatusNotFound},
		{name: "missing block popup", target: "/leden/afschrijfmap/blokkade/99", handler: f.handler.BlockPopup, params: map[string]string{"blockId": "99"}, status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, afschrijfRequest(http.MethodGet, tc.target, nil, tc.params, f.member))
			if rec.Code != tc.status {
				t.Fatalf("status=%d, want %d", rec.Code, tc.status)
			}
		})
	}
}

func withHTMX(req *http.Request) *http.Request {
	req.Header.Set("HX-Request", "true")
	return req
}

type blockingAfschrijfMailer struct {
	started chan struct{}
	release chan struct{}
}

func (m *blockingAfschrijfMailer) SendMail(ctx context.Context, message mail.Message) error {
	select {
	case m.started <- struct{}{}:
	default:
	}
	select {
	case <-m.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestAdminApprovalDoesNotWaitForBackgroundMail(t *testing.T) {
	f := newAfschrijfFixture(t)
	reservation := f.addReservation(f.member.ID, "Aanvraag", "", "2026-12-25", 4, 8, store.ReservationStatusPending, "", 1)
	blocking := &blockingAfschrijfMailer{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	handler := NewHandler(HandlerParams{
		Store:         f.store,
		ActivityStore: f.activity,
		Mailer:        blocking,
		AppBaseURL:    "https://sjb.test",
		Now:           func() time.Time { return f.now },
		Logger:        slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	})

	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handler.AdminApproveReservation(rec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/reservaties/1/goedkeuren", nil, map[string]string{"reservationId": strconv.FormatUint(uint64(reservation.ID), 10)}, f.admin))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("approval waited for the mail to be sent")
	}
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/afschrijfmap?goedgekeurd=1" {
		t.Fatalf("approval status=%d location=%q body=%q", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	stored, _ := f.store.GetReservation(reservation.ID)
	if stored.Status != store.ReservationStatusApproved {
		t.Fatalf("reservation status after approval=%q", stored.Status)
	}

	select {
	case <-blocking.started:
	case <-time.After(time.Second):
		t.Fatalf("background mail was not started")
	}
	close(blocking.release)
	handler.WaitForMail()
}

func TestDayAndResourceViewsUseHTMXDateUpdatesAndEmptySlotLinks(t *testing.T) {
	f := newAfschrijfFixture(t)
	f.addReservation(f.member.ID, "Bezet", "", "2026-12-25", 4, 8, store.ReservationStatusPending, "", 1)

	fullDay := httptest.NewRecorder()
	f.handler.Day(fullDay, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap?datum=2026-12-25", nil, nil, f.member))
	if fullDay.Code != http.StatusOK {
		t.Fatalf("day page status=%d", fullDay.Code)
	}
	dayBody := fullDay.Body.String()
	for _, want := range []string{
		`id="afschrijfmap-day-content"`,
		`hx-get="/leden/afschrijfmap"`,
		`hx-target="#afschrijfmap-day-content"`,
		`hx-swap="outerHTML"`,
		`hx-push-url="true"`,
		`hx-trigger="change"`,
		`hx-include="#afschrijfmap-day-form"`,
		`href="/leden/afschrijfmap/nieuw?datum=2026-12-25&amp;start=0&amp;eind=2&amp;object=1"`,
		`href="/leden/afschrijfmap/nieuw?datum=2026-12-25&amp;start=0&amp;eind=2&amp;object=2"`,
		`title="Reserveer van 10:00 tot 11:00"`,
	} {
		if !strings.Contains(dayBody, want) {
			t.Fatalf("day page does not contain %q", want)
		}
	}
	if strings.Contains(dayBody, "start=4&amp;eind=6&amp;object=1") || strings.Contains(dayBody, "start=6&amp;eind=8&amp;object=1") {
		t.Fatalf("occupied hour should not have an empty-slot reservation link")
	}
	if strings.Contains(dayBody, "start=0&amp;eind=1&amp;object=1") {
		t.Fatalf("overview should link whole hours instead of half-hour cells")
	}

	partialDay := httptest.NewRecorder()
	f.handler.Day(partialDay, withHTMX(afschrijfRequest(http.MethodGet, "/leden/afschrijfmap?datum=2026-12-25", nil, nil, f.member)))
	partialBody := partialDay.Body.String()
	if strings.Contains(partialBody, "<!doctype html>") || strings.Contains(partialBody, "<header") {
		t.Fatalf("HTMX day response should be a partial without full layout")
	}
	if !strings.Contains(partialBody, `id="afschrijfmap-day-content"`) || !strings.Contains(partialBody, "Bezet") {
		t.Fatalf("HTMX day response should contain the calendar content")
	}

	fullResource := httptest.NewRecorder()
	f.handler.Resource(fullResource, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/object/1?start=2026-12-25", nil, map[string]string{"resourceId": "1"}, f.member))
	if fullResource.Code != http.StatusOK {
		t.Fatalf("resource page status=%d", fullResource.Code)
	}
	resourceBody := fullResource.Body.String()
	for _, want := range []string{
		`id="afschrijfmap-resource-content"`,
		`hx-target="#afschrijfmap-resource-content"`,
		`hx-get="/leden/afschrijfmap/object/1"`,
		`hx-include="#afschrijfmap-resource-form"`,
		`href="/leden/afschrijfmap/nieuw?datum=2026-12-25&amp;start=0&amp;eind=2&amp;object=1"`,
		`href="/leden/afschrijfmap/nieuw?datum=2026-12-26&amp;start=0&amp;eind=2&amp;object=1"`,
	} {
		if !strings.Contains(resourceBody, want) {
			t.Fatalf("resource page does not contain %q", want)
		}
	}
	if strings.Contains(resourceBody, "datum=2026-12-25&amp;start=4&amp;eind=6&amp;object=1") || strings.Contains(resourceBody, "datum=2026-12-25&amp;start=6&amp;eind=8&amp;object=1") {
		t.Fatalf("occupied resource hour should not have an empty-slot link")
	}

	partialResource := httptest.NewRecorder()
	f.handler.Resource(partialResource, withHTMX(afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/object/1?start=2026-12-25", nil, map[string]string{"resourceId": "1"}, f.member)))
	partialResourceBody := partialResource.Body.String()
	if strings.Contains(partialResourceBody, "<!doctype html>") || strings.Contains(partialResourceBody, "<header") {
		t.Fatalf("HTMX resource response should be a partial without full layout")
	}
	if !strings.Contains(partialResourceBody, `id="afschrijfmap-resource-content"`) || !strings.Contains(partialResourceBody, "Bezet") {
		t.Fatalf("HTMX resource response should contain the calendar content")
	}

	prefill := httptest.NewRecorder()
	f.handler.NewReservation(prefill, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/nieuw?datum=2026-12-26&start=24&eind=25&object=2", nil, nil, f.member))
	if prefill.Code != http.StatusOK {
		t.Fatalf("new reservation prefill status=%d", prefill.Code)
	}
	prefillBody := prefill.Body.String()
	for _, want := range []string{
		`value="2026-12-26"`,
		`<option value="24" selected>22:00</option>`,
		`<option value="25" selected>22:30</option>`,
		`name="resources" value="2" checked`,
		`hx-post="/leden/afschrijfmap/voorbeeld"`,
		`hx-include="#reservation-form"`,
		`id="reservation-preview"`,
		"Jouw afschrijving",
	} {
		if !strings.Contains(prefillBody, want) {
			t.Fatalf("prefilled form does not contain %q", want)
		}
	}
	hourPrefill := httptest.NewRecorder()
	f.handler.NewReservation(hourPrefill, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/nieuw?datum=2026-12-26&start=24&eind=26&object=2", nil, nil, f.member))
	if hourPrefill.Code != http.StatusOK {
		t.Fatalf("new hour reservation prefill status=%d", hourPrefill.Code)
	}
	if body := hourPrefill.Body.String(); !strings.Contains(body, `<option value="26" selected>23:00</option>`) {
		t.Fatalf("hour prefill should respect eind query: %s", body)
	}
}

func TestReservationPreviewShowsExistingScheduleAndBluePreview(t *testing.T) {
	f := newAfschrijfFixture(t)
	existing := f.addReservation(f.member.ID, "Borrel", "", "2026-12-25", 24, 32, store.ReservationStatusApproved, "", 1, 2)
	f.addBlock(2, "2026-12-26", 0, 48, "Pand dicht", "")

	preview := httptest.NewRecorder()
	f.handler.ReservationPreview(preview, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/voorbeeld", url.Values{
		"datum": {"2026-12-25"}, "start": {"28"}, "eind": {"32"}, "resources": {"1", "2"},
	}, nil, f.member))
	if preview.Code != http.StatusOK {
		t.Fatalf("preview status=%d body=%q", preview.Code, preview.Body.String())
	}
	body := preview.Body.String()
	for _, want := range []string{
		`id="reservation-preview"`,
		`border-t border-stone-200 pt-4`,
		"Jouw afschrijving in de planning",
		"vrijdag 25 december 2026",
		"00:00 – 02:00",
		"Achterzaal",
		"Beamer",
		"Borrel",
		"Jan Jansen",
		"z-[5] cursor-default border-2 border-dashed border-blue-600",
		"left: calc(58.3333% + 0.125rem); width: calc(8.3333% - 0.25rem);",
		"Jouw afschrijving",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("preview does not contain %q", want)
		}
	}

	// Editing excludes the reservation itself from the existing schedule.
	editPreview := httptest.NewRecorder()
	f.handler.ReservationPreview(editPreview, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/voorbeeld", url.Values{
		"datum": {"2026-12-25"}, "start": {"28"}, "eind": {"32"}, "resources": {"1"}, "reservation_id": {strconv.FormatUint(uint64(existing.ID), 10)},
	}, nil, f.member))
	if strings.Contains(editPreview.Body.String(), "Borrel") {
		t.Fatalf("edit preview should exclude the reservation being edited")
	}

	emptyPreview := httptest.NewRecorder()
	f.handler.ReservationPreview(emptyPreview, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/voorbeeld", url.Values{
		"datum": {"2026-12-25"}, "start": {"4"}, "eind": {"8"},
	}, nil, f.member))
	if !strings.Contains(emptyPreview.Body.String(), "Kies minimaal één object om een voorbeeld te zien.") {
		t.Fatalf("missing resources should show preview instruction")
	}
}

func TestCreateWeekdayRecurringReservation(t *testing.T) {
	f := newAfschrijfFixture(t)
	values := reservationFormValues("2026-12-25", 15, 19, []uint{1}, "Eettafel", "Eettafel", "")
	values.Set("herhaling", afschrijfdomain.RecurrenceWeekdays)
	values.Set("herhalen_tot", "2026-12-29")
	rec := httptest.NewRecorder()
	f.handler.CreateReservation(rec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw", values, nil, f.admin))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("weekday recurring status=%d body=%q", rec.Code, rec.Body.String())
	}
	reservations, _ := f.store.ListActiveReservationsBetween("2026-12-24", "2026-12-30")
	if len(*reservations) != 3 {
		t.Fatalf("created %d weekday occurrences, want 3: %+v", len(*reservations), *reservations)
	}
	wantDates := []string{"2026-12-25", "2026-12-28", "2026-12-29"}
	seriesID := (*reservations)[0].SeriesID
	if seriesID == "" {
		t.Fatalf("weekday series should have a series id")
	}
	for index, reservation := range *reservations {
		if reservation.Date != wantDates[index] || reservation.Status != store.ReservationStatusPending || reservation.SeriesID != seriesID {
			t.Fatalf("unexpected weekday reservation %d: %+v", index, reservation)
		}
	}
	messages := f.waitForMailCount(t, 1)
	if len(messages) != 1 || !strings.Contains(messages[0].TextBody, "3 momenten") {
		t.Fatalf("weekday series should send one confirmation mail: %+v", messages)
	}

	form := httptest.NewRecorder()
	f.handler.NewReservation(form, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/nieuw", nil, nil, f.member))
	if !strings.Contains(form.Body.String(), `value="weekdays"`) || !strings.Contains(form.Body.String(), "Op weekdagen (ma–vr)") {
		t.Fatalf("reservation form should offer weekday recurrence")
	}
}

func TestCreateReservationValidationConflictsAndConfirmationEmail(t *testing.T) {
	f := newAfschrijfFixture(t)
	inactive := f.addResource("Inactief object", false)

	rec := httptest.NewRecorder()
	f.handler.CreateReservation(rec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw",
		reservationFormValues("2026-12-25", 12, 16, []uint{1, 2}, "Commissie Feest", "Borrel", "Gezellig"), nil, f.member))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/leden/afschrijfmap/mijn?saved=1" {
		t.Fatalf("create reservation status=%d location=%q body=%q", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	reservations, _ := f.store.ListReservationsByUser(f.member.ID)
	if len(*reservations) != 1 {
		t.Fatalf("created %d reservations, want 1", len(*reservations))
	}
	created := (*reservations)[0]
	if created.Status != store.ReservationStatusPending || created.Grouping != "Commissie Feest" || created.Title != "Borrel" || created.Date != "2026-12-25" || created.StartSlot != 12 || created.EndSlot != 16 || len(created.Resources) != 2 {
		t.Fatalf("unexpected created reservation: %+v", created)
	}
	messages := f.waitForMailCount(t, 1)
	if len(messages) != 1 {
		t.Fatalf("expected one confirmation mail, got %d", len(messages))
	}
	message := messages[0]
	if message.To != "lid@sjb.local" || !strings.Contains(message.Subject, "aanvraag ontvangen") || !strings.Contains(message.TextBody, "Borrel") ||
		!strings.Contains(message.TextBody, "Achterzaal, Beamer") || !strings.Contains(message.TextBody, "Aangevraagd") ||
		!strings.Contains(message.TextBody, "https://sjb.test/leden/afschrijfmap/mijn") {
		t.Fatalf("unexpected confirmation mail: %+v", message)
	}

	// Overlapping request conflicts and does not send another email.
	conflictRec := httptest.NewRecorder()
	f.handler.CreateReservation(conflictRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw",
		reservationFormValues("2026-12-25", 14, 18, []uint{2}, "Andere groep", "Overlap", ""), nil, f.other))
	if conflictRec.Code != http.StatusBadRequest || !strings.Contains(conflictRec.Body.String(), "Beamer") || !strings.Contains(conflictRec.Body.String(), "al gereserveerd of aangevraagd") {
		t.Fatalf("conflict response status=%d body=%q", conflictRec.Code, conflictRec.Body.String())
	}
	if len(f.mailer.snapshot()) != 1 {
		t.Fatalf("conflict should not send email")
	}

	f.addBlock(1, "2026-12-26", 0, 48, "Pand dicht", "")
	blockConflictRec := httptest.NewRecorder()
	f.handler.CreateReservation(blockConflictRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw",
		reservationFormValues("2026-12-26", 0, 4, []uint{1}, "Groep", "Geblokkeerd", ""), nil, f.member))
	if blockConflictRec.Code != http.StatusBadRequest || !strings.Contains(blockConflictRec.Body.String(), "Achterzaal") || !strings.Contains(blockConflictRec.Body.String(), "geblokkeerd") {
		t.Fatalf("block conflict response status=%d body=%q", blockConflictRec.Code, blockConflictRec.Body.String())
	}

	validationCases := []struct {
		name   string
		values url.Values
		want   string
	}{
		{name: "empty grouping", values: reservationFormValues("2026-12-27", 4, 6, []uint{1}, "", "Titel", ""), want: "Vul een groepering in."},
		{name: "empty title", values: reservationFormValues("2026-12-27", 4, 6, []uint{1}, "Groep", "", ""), want: "Vul een titel in."},
		{name: "no resources", values: reservationFormValues("2026-12-27", 4, 6, nil, "Groep", "Titel", ""), want: "Kies minimaal één geldig object."},
		{name: "invalid slots", values: reservationFormValues("2026-12-27", 10, 6, []uint{1}, "Groep", "Titel", ""), want: "geldige begintijd en eindtijd"},
		{name: "invalid date", values: reservationFormValues("geen-datum", 4, 6, []uint{1}, "Groep", "Titel", ""), want: "geldige datum"},
	}
	for _, tc := range validationCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.handler.CreateReservation(rec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw", tc.values, nil, f.member))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("status=%d body=%q, want %q", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
	inactiveRec := httptest.NewRecorder()
	f.handler.CreateReservation(inactiveRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw",
		reservationFormValues("2026-12-27", 4, 6, []uint{inactive.ID}, "Groep", "Titel", ""), nil, f.member))
	if inactiveRec.Code != http.StatusBadRequest || !strings.Contains(inactiveRec.Body.String(), "niet meer beschikbaar") {
		t.Fatalf("inactive resource response status=%d body=%q", inactiveRec.Code, inactiveRec.Body.String())
	}

	// Admin-created reservations still go through the normal approval process.
	adminRec := httptest.NewRecorder()
	f.handler.CreateReservation(adminRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw",
		reservationFormValues("2026-12-27", 4, 8, []uint{1}, "Bestuur", "Eettafel", ""), nil, f.admin))
	if adminRec.Code != http.StatusSeeOther {
		t.Fatalf("admin create status=%d body=%q", adminRec.Code, adminRec.Body.String())
	}
	adminReservations, _ := f.store.ListReservationsByUser(f.admin.ID)
	if len(*adminReservations) != 1 || (*adminReservations)[0].Status != store.ReservationStatusPending {
		t.Fatalf("admin reservation should stay pending: %+v", *adminReservations)
	}
	messages = f.waitForMailCount(t, 2)
	if len(messages) < 2 {
		t.Fatalf("expected mail for admin reservation")
	}
	lastMail := messages[1]
	if lastMail.To != "admin@sjb.local" || !strings.Contains(lastMail.Subject, "aanvraag ontvangen") || !strings.Contains(lastMail.TextBody, "wordt door het bestuur beoordeeld") {
		t.Fatalf("unexpected admin confirmation mail: %+v", lastMail)
	}
	if len(f.activity.entries) == 0 || f.activity.entries[0].EntityType != "afschrijfmap" {
		t.Fatalf("expected activity entries for afschrijfmap")
	}
}

func TestCreateRecurringReservation(t *testing.T) {
	f := newAfschrijfFixture(t)
	values := reservationFormValues("2026-12-25", 24, 28, []uint{1}, "Bestuur", "Wekelijkse borrel", "")
	values.Set("herhaling", afschrijfdomain.RecurrenceWeekly)
	values.Set("herhalen_tot", "2027-01-15")
	rec := httptest.NewRecorder()
	f.handler.CreateReservation(rec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw", values, nil, f.admin))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("recurring create status=%d body=%q", rec.Code, rec.Body.String())
	}
	reservations, _ := f.store.ListActiveReservationsBetween("2026-12-01", "2027-02-01")
	if len(*reservations) != 4 {
		t.Fatalf("created %d recurring reservations, want 4: %+v", len(*reservations), *reservations)
	}
	seriesID := (*reservations)[0].SeriesID
	if seriesID == "" {
		t.Fatalf("recurring reservations should have series id")
	}
	for _, reservation := range *reservations {
		if reservation.SeriesID != seriesID || reservation.Status != store.ReservationStatusPending {
			t.Fatalf("unexpected recurring reservation: %+v", reservation)
		}
	}
	messages := f.waitForMailCount(t, 1)
	if len(messages) != 1 || !strings.Contains(messages[0].TextBody, "Reeks van") || !strings.Contains(messages[0].TextBody, "4 momenten") {
		t.Fatalf("recurring confirmation should be one series mail: %+v", messages)
	}

	// A conflict on one occurrence rejects the whole series.
	f.addBlock(2, "2027-01-08", 24, 28, "Kapot", "")
	conflictValues := reservationFormValues("2026-12-25", 24, 28, []uint{2}, "Bestuur", "Wekelijkse borrel 2", "")
	conflictValues.Set("herhaling", afschrijfdomain.RecurrenceWeekly)
	conflictValues.Set("herhalen_tot", "2027-01-15")
	conflictRec := httptest.NewRecorder()
	f.handler.CreateReservation(conflictRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw", conflictValues, nil, f.member))
	if conflictRec.Code != http.StatusBadRequest || !strings.Contains(conflictRec.Body.String(), "geblokkeerd") {
		t.Fatalf("recurring conflict status=%d body=%q", conflictRec.Code, conflictRec.Body.String())
	}
	all, _ := f.store.ListReservationsByUser(f.member.ID)
	if len(*all) != 0 {
		t.Fatalf("conflicting recurring series should not create any reservation: %+v", *all)
	}

	missingUntil := reservationFormValues("2026-12-25", 24, 28, []uint{1}, "Groep", "Reeks", "")
	missingUntil.Set("herhaling", afschrijfdomain.RecurrenceDaily)
	missingRec := httptest.NewRecorder()
	f.handler.CreateReservation(missingRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/nieuw", missingUntil, nil, f.member))
	if missingRec.Code != http.StatusBadRequest || !strings.Contains(missingRec.Body.String(), "einddatum") {
		t.Fatalf("missing until status=%d body=%q", missingRec.Code, missingRec.Body.String())
	}
}

func TestMyReservationsOwnerEditAndCancel(t *testing.T) {
	f := newAfschrijfFixture(t)
	pending := f.addReservation(f.member.ID, "Open aanvraag", "Graag", "2026-12-25", 12, 16, store.ReservationStatusPending, "series-1", 1)
	approved := f.addReservation(f.member.ID, "Goedgekeurd", "", "2026-12-26", 4, 8, store.ReservationStatusApproved, "", 2)
	f.addReservation(f.other.ID, "Andermans aanvraag", "", "2026-12-27", 4, 8, store.ReservationStatusPending, "", 1)

	myRec := httptest.NewRecorder()
	f.handler.MyReservations(myRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/mijn", nil, nil, f.member))
	if myRec.Code != http.StatusOK {
		t.Fatalf("my reservations status=%d body=%q", myRec.Code, myRec.Body.String())
	}
	myBody := myRec.Body.String()
	for _, want := range []string{"Openstaande aanvragen", "Open aanvraag", "Goedgekeurde reserveringen", "Goedgekeurd", fmt.Sprintf("/leden/afschrijfmap/mijn/%d/bewerken", pending.ID), fmt.Sprintf("/leden/afschrijfmap/mijn/%d/annuleren", pending.ID)} {
		if !strings.Contains(myBody, want) {
			t.Fatalf("my reservations page does not contain %q", want)
		}
	}
	if strings.Contains(myBody, "Andermans aanvraag") {
		t.Fatalf("my reservations should not show another member's reservation")
	}
	if strings.Contains(myBody, fmt.Sprintf("/leden/afschrijfmap/mijn/%d/bewerken", approved.ID)) {
		t.Fatalf("approved reservation should not have edit link")
	}

	editRec := httptest.NewRecorder()
	f.handler.EditReservation(editRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/mijn/1/bewerken", nil, map[string]string{"reservationId": "1"}, f.member))
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit reservation status=%d body=%q", editRec.Code, editRec.Body.String())
	}
	editBody := editRec.Body.String()
	for _, want := range []string{"Reservering bewerken", `action="/leden/afschrijfmap/mijn/1"`, `value="Open aanvraag"`, `value="2026-12-25"`, "Achterzaal"} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("edit form does not contain %q", want)
		}
	}
	if strings.Contains(editBody, `name="herhaling"`) || strings.Contains(editBody, `name="herhalen_tot"`) {
		t.Fatalf("edit form should not show recurrence fields")
	}
	if otherRec := httptest.NewRecorder(); true {
		f.handler.EditReservation(otherRec, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/mijn/1/bewerken", nil, map[string]string{"reservationId": "1"}, f.other))
		if otherRec.Code != http.StatusNotFound {
			t.Fatalf("other member edit status=%d, want 404", otherRec.Code)
		}
	}
	if approvedEdit := httptest.NewRecorder(); true {
		f.handler.EditReservation(approvedEdit, afschrijfRequest(http.MethodGet, "/leden/afschrijfmap/mijn/2/bewerken", nil, map[string]string{"reservationId": "2"}, f.member))
		if approvedEdit.Code != http.StatusForbidden {
			t.Fatalf("approved edit status=%d, want 403", approvedEdit.Code)
		}
	}

	updateRec := httptest.NewRecorder()
	f.handler.UpdateReservation(updateRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/mijn/1",
		reservationFormValues("2026-12-28", 4, 8, []uint{1, 2}, "Nieuwe groep", "Aangepast", "Toelichting"), map[string]string{"reservationId": "1"}, f.member))
	if updateRec.Code != http.StatusSeeOther || updateRec.Header().Get("Location") != "/leden/afschrijfmap/mijn?saved=1" {
		t.Fatalf("update status=%d location=%q body=%q", updateRec.Code, updateRec.Header().Get("Location"), updateRec.Body.String())
	}
	updated, _ := f.store.GetReservation(pending.ID)
	if updated.Title != "Aangepast" || updated.Grouping != "Nieuwe groep" || updated.Description != "Toelichting" || updated.Date != "2026-12-28" || updated.StartSlot != 4 || updated.EndSlot != 8 || updated.Status != store.ReservationStatusPending || updated.SeriesID != "series-1" || len(updated.Resources) != 2 {
		t.Fatalf("unexpected updated reservation: %+v", updated)
	}

	f.addReservation(f.other.ID, "Bezet", "", "2026-12-29", 2, 6, store.ReservationStatusApproved, "", 2)
	conflictUpdate := httptest.NewRecorder()
	f.handler.UpdateReservation(conflictUpdate, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/mijn/1",
		reservationFormValues("2026-12-29", 2, 6, []uint{2}, "Groep", "Aangepast", ""), map[string]string{"reservationId": "1"}, f.member))
	if conflictUpdate.Code != http.StatusBadRequest || !strings.Contains(conflictUpdate.Body.String(), "Beamer") {
		t.Fatalf("conflict update status=%d body=%q", conflictUpdate.Code, conflictUpdate.Body.String())
	}
	notUpdated, _ := f.store.GetReservation(pending.ID)
	if notUpdated.Title != "Aangepast" || notUpdated.Date != "2026-12-28" {
		t.Fatalf("conflicting update should not modify reservation: %+v", notUpdated)
	}

	cancelForbidden := httptest.NewRecorder()
	f.handler.CancelReservation(cancelForbidden, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/mijn/1/annuleren", nil, map[string]string{"reservationId": "1"}, f.other))
	if cancelForbidden.Code != http.StatusNotFound {
		t.Fatalf("other member cancel status=%d, want 404", cancelForbidden.Code)
	}
	cancelApproved := httptest.NewRecorder()
	f.handler.CancelReservation(cancelApproved, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/mijn/2/annuleren", nil, map[string]string{"reservationId": "2"}, f.member))
	if cancelApproved.Code != http.StatusForbidden {
		t.Fatalf("approved cancel status=%d, want 403", cancelApproved.Code)
	}

	mailCountBefore := len(f.mailer.snapshot())
	cancelRec := httptest.NewRecorder()
	f.handler.CancelReservation(cancelRec, afschrijfRequest(http.MethodPost, "/leden/afschrijfmap/mijn/1/annuleren", nil, map[string]string{"reservationId": "1"}, f.member))
	if cancelRec.Code != http.StatusSeeOther || cancelRec.Header().Get("Location") != "/leden/afschrijfmap/mijn?geannuleerd=1" {
		t.Fatalf("cancel status=%d location=%q body=%q", cancelRec.Code, cancelRec.Header().Get("Location"), cancelRec.Body.String())
	}
	cancelled, _ := f.store.GetReservation(pending.ID)
	if cancelled.Status != store.ReservationStatusCancelled {
		t.Fatalf("reservation status after cancel=%q", cancelled.Status)
	}
	unchangedApproved, _ := f.store.GetReservation(approved.ID)
	if unchangedApproved.Title != "Goedgekeurd" {
		t.Fatalf("cancelling pending reservation should not touch approved reservation: %+v", unchangedApproved)
	}
	messages := f.waitForMailCount(t, mailCountBefore+1)
	if len(messages) != mailCountBefore+1 || !strings.Contains(messages[len(messages)-1].Subject, "geannuleerd") {
		t.Fatalf("cancellation should send e-mail")
	}
}

func TestAdminApprovalRejectionAndCancellation(t *testing.T) {
	f := newAfschrijfFixture(t)
	first := f.addReservation(f.member.ID, "Eerste aanvraag", "Graag", "2026-12-25", 12, 16, store.ReservationStatusPending, "", 1)
	second := f.addReservation(f.member.ID, "Tweede aanvraag", "", "2026-12-26", 4, 8, store.ReservationStatusPending, "", 2)
	third := f.addReservation(f.member.ID, "Derde aanvraag", "", "2026-12-27", 4, 8, store.ReservationStatusApproved, "", 2)

	indexRec := httptest.NewRecorder()
	f.handler.AdminIndex(indexRec, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap", nil, nil, f.admin))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("admin index status=%d body=%q", indexRec.Code, indexRec.Body.String())
	}
	indexBody := indexRec.Body.String()
	for _, want := range []string{"Openstaande aanvragen", "Eerste aanvraag", "Tweede aanvraag", "Derde aanvraag", "Jan Jansen", "Testgroep", "Graag", fmt.Sprintf("/admin/afschrijfmap/reservaties/%d/goedkeuren", first.ID), fmt.Sprintf("/admin/afschrijfmap/reservaties/%d/afwijzen", first.ID), fmt.Sprintf("/admin/afschrijfmap/reservaties/%d/annuleren", third.ID)} {
		if !strings.Contains(indexBody, want) {
			t.Fatalf("admin index does not contain %q", want)
		}
	}

	approveRec := httptest.NewRecorder()
	f.handler.AdminApproveReservation(approveRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/reservaties/1/goedkeuren", nil, map[string]string{"reservationId": "1"}, f.admin))
	if approveRec.Code != http.StatusSeeOther || approveRec.Header().Get("Location") != "/admin/afschrijfmap?goedgekeurd=1" {
		t.Fatalf("approve status=%d location=%q body=%q", approveRec.Code, approveRec.Header().Get("Location"), approveRec.Body.String())
	}
	firstStored, _ := f.store.GetReservation(first.ID)
	if firstStored.Status != store.ReservationStatusApproved {
		t.Fatalf("approved reservation status=%q", firstStored.Status)
	}
	messages := f.waitForMailCount(t, 1)
	if len(messages) != 1 || !strings.Contains(messages[0].Subject, "goedgekeurd") || !strings.Contains(messages[0].TextBody, "goedgekeurd door het bestuur") {
		t.Fatalf("unexpected approval mail: %+v", messages)
	}

	// A late block prevents approval and redirects with an error notice.
	f.addBlock(2, "2026-12-26", 0, 48, "Kapot", "")
	blockedApprove := httptest.NewRecorder()
	f.handler.AdminApproveReservation(blockedApprove, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/reservaties/2/goedkeuren", nil, map[string]string{"reservationId": "2"}, f.admin))
	if blockedApprove.Code != http.StatusSeeOther || blockedApprove.Header().Get("Location") != "/admin/afschrijfmap?fout=bezet" {
		t.Fatalf("blocked approve status=%d location=%q", blockedApprove.Code, blockedApprove.Header().Get("Location"))
	}
	secondStored, _ := f.store.GetReservation(second.ID)
	if secondStored.Status != store.ReservationStatusPending {
		t.Fatalf("blocked reservation should stay pending: %q", secondStored.Status)
	}
	if len(f.mailer.snapshot()) != 1 {
		t.Fatalf("blocked approval should not send mail")
	}
	errorIndex := httptest.NewRecorder()
	f.handler.AdminIndex(errorIndex, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap?fout=bezet", nil, nil, f.admin))
	if !strings.Contains(errorIndex.Body.String(), "kon niet worden goedgekeurd") {
		t.Fatalf("admin index should show approval error notice")
	}

	rejectRec := httptest.NewRecorder()
	f.handler.AdminRejectReservation(rejectRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/reservaties/2/afwijzen", nil, map[string]string{"reservationId": "2"}, f.admin))
	if rejectRec.Code != http.StatusSeeOther || rejectRec.Header().Get("Location") != "/admin/afschrijfmap?afgewezen=1" {
		t.Fatalf("reject status=%d location=%q", rejectRec.Code, rejectRec.Header().Get("Location"))
	}
	secondStored, _ = f.store.GetReservation(second.ID)
	if secondStored.Status != store.ReservationStatusRejected {
		t.Fatalf("rejected reservation status=%q", secondStored.Status)
	}
	messages = f.waitForMailCount(t, 2)
	if len(messages) < 2 || !strings.Contains(messages[1].Subject, "afgewezen") || !strings.Contains(messages[1].TextBody, "afgewezen door het bestuur") {
		t.Fatalf("unexpected rejection mail: %+v", messages)
	}

	cancelRec := httptest.NewRecorder()
	f.handler.AdminCancelReservation(cancelRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/reservaties/3/annuleren", nil, map[string]string{"reservationId": "3"}, f.admin))
	if cancelRec.Code != http.StatusSeeOther || cancelRec.Header().Get("Location") != "/admin/afschrijfmap?geannuleerd=1" {
		t.Fatalf("admin cancel status=%d location=%q", cancelRec.Code, cancelRec.Header().Get("Location"))
	}
	thirdStored, _ := f.store.GetReservation(third.ID)
	if thirdStored.Status != store.ReservationStatusCancelled {
		t.Fatalf("cancelled reservation status=%q", thirdStored.Status)
	}
	messages = f.waitForMailCount(t, 3)
	if len(messages) < 3 || !strings.Contains(messages[2].Subject, "geannuleerd") {
		t.Fatalf("unexpected admin cancellation mail: %+v", messages)
	}

	missing := httptest.NewRecorder()
	f.handler.AdminApproveReservation(missing, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/reservaties/99/goedkeuren", nil, map[string]string{"reservationId": "99"}, f.admin))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing reservation status=%d, want 404", missing.Code)
	}
}

func TestAdminResourcesCRUD(t *testing.T) {
	f := newAfschrijfFixture(t)
	f.addBlock(1, "2026-12-25", 0, 48, "Kapot", "")
	f.addReservation(f.member.ID, "Reservering", "", "2026-12-25", 4, 8, store.ReservationStatusApproved, "", 1)

	listRec := httptest.NewRecorder()
	f.handler.AdminResources(listRec, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap/objecten?opgeslagen=1", nil, nil, f.admin))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "Achterzaal") || !strings.Contains(listRec.Body.String(), "Object opgeslagen.") {
		t.Fatalf("admin resources status=%d body=%q", listRec.Code, listRec.Body.String())
	}
	newRec := httptest.NewRecorder()
	f.handler.AdminNewResource(newRec, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap/objecten/nieuw", nil, nil, f.admin))
	if newRec.Code != http.StatusOK || !strings.Contains(newRec.Body.String(), "Nieuw object") {
		t.Fatalf("new resource status=%d body=%q", newRec.Code, newRec.Body.String())
	}
	emptyRec := httptest.NewRecorder()
	f.handler.AdminCreateResource(emptyRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/objecten", url.Values{"name": {""}, "active": {"1"}}, nil, f.admin))
	if emptyRec.Code != http.StatusBadRequest || !strings.Contains(emptyRec.Body.String(), "Vul een naam in.") {
		t.Fatalf("empty resource status=%d body=%q", emptyRec.Code, emptyRec.Body.String())
	}
	createRec := httptest.NewRecorder()
	f.handler.AdminCreateResource(createRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/objecten", url.Values{"name": {"Keuken"}, "active": {"1"}}, nil, f.admin))
	if createRec.Code != http.StatusSeeOther || createRec.Header().Get("Location") != "/admin/afschrijfmap/objecten?opgeslagen=1" {
		t.Fatalf("create resource status=%d location=%q body=%q", createRec.Code, createRec.Header().Get("Location"), createRec.Body.String())
	}
	var kitchen store.AfschrijfResource
	for _, resource := range f.store.resources {
		if resource.Name == "Keuken" {
			kitchen = resource
		}
	}
	if kitchen.ID == 0 || !kitchen.Active {
		t.Fatalf("resource not created correctly: %+v", kitchen)
	}

	editRec := httptest.NewRecorder()
	f.handler.AdminEditResource(editRec, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap/objecten/3", nil, map[string]string{"resourceId": "3"}, f.admin))
	if editRec.Code != http.StatusOK || !strings.Contains(editRec.Body.String(), "Object bewerken") {
		t.Fatalf("edit resource status=%d body=%q", editRec.Code, editRec.Body.String())
	}
	updateRec := httptest.NewRecorder()
	f.handler.AdminUpdateResource(updateRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/objecten/3", url.Values{"name": {"Keuken oud"}, "active": {"0"}}, map[string]string{"resourceId": "3"}, f.admin))
	if updateRec.Code != http.StatusSeeOther {
		t.Fatalf("update resource status=%d body=%q", updateRec.Code, updateRec.Body.String())
	}
	updated := f.store.resources[kitchen.ID]
	if updated.Name != "Keuken oud" || updated.Active {
		t.Fatalf("resource not updated: %+v", updated)
	}

	deleteRec := httptest.NewRecorder()
	f.handler.AdminDeleteResource(deleteRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/objecten/1/delete", nil, map[string]string{"resourceId": "1"}, f.admin))
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/admin/afschrijfmap/objecten?verwijderd=1" {
		t.Fatalf("delete resource status=%d location=%q", deleteRec.Code, deleteRec.Header().Get("Location"))
	}
	if _, ok := f.store.resources[1]; ok {
		t.Fatalf("resource should be deleted")
	}
	if len(f.store.blocks) != 0 {
		t.Fatalf("blocks for deleted resource should be removed")
	}
	if len(f.store.reservations) != 0 {
		t.Fatalf("reservation using only deleted resource should be removed")
	}
	missingEdit := httptest.NewRecorder()
	f.handler.AdminEditResource(missingEdit, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap/objecten/99", nil, map[string]string{"resourceId": "99"}, f.admin))
	if missingEdit.Code != http.StatusNotFound {
		t.Fatalf("missing resource edit status=%d, want 404", missingEdit.Code)
	}
}

func TestAdminBlocksCreateRecurringConflictsAndDeleteSeries(t *testing.T) {
	f := newAfschrijfFixture(t)
	f.addReservation(f.member.ID, "Reservering", "", "2026-12-25", 12, 16, store.ReservationStatusPending, "", 1)

	formRec := httptest.NewRecorder()
	f.handler.AdminNewBlock(formRec, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap/blokkades/nieuw", nil, nil, f.admin))
	if formRec.Code != http.StatusOK || !strings.Contains(formRec.Body.String(), "Blokkade toevoegen") || !strings.Contains(formRec.Body.String(), "Achterzaal") || !strings.Contains(formRec.Body.String(), "Hele dag") {
		t.Fatalf("new block form status=%d body=%q", formRec.Code, formRec.Body.String())
	}

	createRec := httptest.NewRecorder()
	f.handler.AdminCreateBlock(createRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades",
		url.Values{"datum": {"2026-12-26"}, "start": {"4"}, "eind": {"8"}, "resources": {"1"}, "titel": {"Kapot"}}, nil, f.admin))
	if createRec.Code != http.StatusSeeOther || createRec.Header().Get("Location") != "/admin/afschrijfmap/blokkades?opgeslagen=1" {
		t.Fatalf("create block status=%d location=%q body=%q", createRec.Code, createRec.Header().Get("Location"), createRec.Body.String())
	}
	if len(f.store.blocks) != 1 {
		t.Fatalf("created %d blocks, want 1", len(f.store.blocks))
	}
	var block store.AfschrijfBlock
	for _, item := range f.store.blocks {
		block = item
	}
	if block.ResourceID != 1 || block.Date != "2026-12-26" || block.StartSlot != 4 || block.EndSlot != 8 || block.Title != "Kapot" || block.SeriesID != "" {
		t.Fatalf("unexpected block: %+v", block)
	}

	// Full-day block ignores selected times and allows an empty title.
	fullDayRec := httptest.NewRecorder()
	f.handler.AdminCreateBlock(fullDayRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades",
		url.Values{"datum": {"2026-12-27"}, "start": {"99"}, "eind": {"99"}, "resources": {"2"}, "hele_dag": {"1"}}, nil, f.admin))
	if fullDayRec.Code != http.StatusSeeOther {
		t.Fatalf("full-day block status=%d body=%q", fullDayRec.Code, fullDayRec.Body.String())
	}
	var fullDay store.AfschrijfBlock
	for _, item := range f.store.blocks {
		if item.Date == "2026-12-27" {
			fullDay = item
		}
	}
	if fullDay.StartSlot != 0 || fullDay.EndSlot != afschrijfdomain.SlotsPerDay || fullDay.Title != "" {
		t.Fatalf("unexpected full-day block: %+v", fullDay)
	}

	reservationConflict := httptest.NewRecorder()
	f.handler.AdminCreateBlock(reservationConflict, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades",
		url.Values{"datum": {"2026-12-25"}, "start": {"14"}, "eind": {"18"}, "resources": {"1"}, "titel": {"Pand dicht"}}, nil, f.admin))
	if reservationConflict.Code != http.StatusBadRequest || !strings.Contains(reservationConflict.Body.String(), "Achterzaal") || !strings.Contains(reservationConflict.Body.String(), "al gereserveerd of aangevraagd") {
		t.Fatalf("reservation conflict block status=%d body=%q", reservationConflict.Code, reservationConflict.Body.String())
	}
	blockConflict := httptest.NewRecorder()
	f.handler.AdminCreateBlock(blockConflict, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades",
		url.Values{"datum": {"2026-12-26"}, "start": {"6"}, "eind": {"10"}, "resources": {"1"}, "titel": {"Dubbel"}}, nil, f.admin))
	if blockConflict.Code != http.StatusBadRequest || !strings.Contains(blockConflict.Body.String(), "Achterzaal") || !strings.Contains(blockConflict.Body.String(), "al geblokkeerd") {
		t.Fatalf("block conflict status=%d body=%q", blockConflict.Code, blockConflict.Body.String())
	}

	// Recurring block series.
	countBefore := len(f.store.blocks)
	seriesRec := httptest.NewRecorder()
	seriesValues := url.Values{"datum": {"2026-12-28"}, "start": {"24"}, "eind": {"28"}, "resources": {"2"}, "titel": {"Wekelijks dicht"}, "herhaling": {afschrijfdomain.RecurrenceWeekly}, "herhalen_tot": {"2027-01-11"}}
	f.handler.AdminCreateBlock(seriesRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades", seriesValues, nil, f.admin))
	if seriesRec.Code != http.StatusSeeOther {
		t.Fatalf("recurring block status=%d body=%q", seriesRec.Code, seriesRec.Body.String())
	}
	if len(f.store.blocks) != countBefore+3 {
		t.Fatalf("recurring block count = %d, want %d", len(f.store.blocks), countBefore+3)
	}
	seriesID := ""
	for _, item := range f.store.blocks {
		if item.Date == "2026-12-28" && item.ResourceID == 2 {
			seriesID = item.SeriesID
		}
	}
	if seriesID == "" {
		t.Fatalf("recurring block should have a series id")
	}
	for _, item := range f.store.blocks {
		if item.Date == "2026-12-28" || item.Date == "2027-01-04" || item.Date == "2027-01-11" {
			if item.ResourceID == 2 && item.Title == "Wekelijks dicht" && item.SeriesID != seriesID {
				t.Fatalf("series blocks should share series id: %+v", item)
			}
		}
	}

	listRec := httptest.NewRecorder()
	f.handler.AdminBlocks(listRec, afschrijfRequest(http.MethodGet, "/admin/afschrijfmap/blokkades?opgeslagen=1", nil, nil, f.admin))
	listBody := listRec.Body.String()
	for _, want := range []string{"Kapot", "Hele dag", "Geblokkeerd", "Wekelijks dicht", "Reeks", "Blokkade opgeslagen.", "/admin/afschrijfmap/blokkades/1/delete", "/reeks/delete"} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("admin blocks list does not contain %q", want)
		}
	}

	// Delete one block and then the whole series.
	deleteRec := httptest.NewRecorder()
	f.handler.AdminDeleteBlock(deleteRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades/1/delete", nil, map[string]string{"blockId": "1"}, f.admin))
	if deleteRec.Code != http.StatusSeeOther || deleteRec.Header().Get("Location") != "/admin/afschrijfmap/blokkades?verwijderd=1" {
		t.Fatalf("delete block status=%d location=%q", deleteRec.Code, deleteRec.Header().Get("Location"))
	}
	if _, ok := f.store.blocks[1]; ok {
		t.Fatalf("block should be deleted")
	}
	var anySeriesBlockID uint
	for id, item := range f.store.blocks {
		if item.SeriesID == seriesID {
			anySeriesBlockID = id
			break
		}
	}
	if anySeriesBlockID == 0 {
		t.Fatalf("expected a series block to remain")
	}
	seriesDeleteRec := httptest.NewRecorder()
	f.handler.AdminDeleteBlockSeries(seriesDeleteRec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades/"+strconv.FormatUint(uint64(anySeriesBlockID), 10)+"/reeks/delete", nil, map[string]string{"blockId": strconv.FormatUint(uint64(anySeriesBlockID), 10)}, f.admin))
	if seriesDeleteRec.Code != http.StatusSeeOther {
		t.Fatalf("delete block series status=%d body=%q", seriesDeleteRec.Code, seriesDeleteRec.Body.String())
	}
	for _, item := range f.store.blocks {
		if item.SeriesID == seriesID {
			t.Fatalf("series blocks should be deleted: %+v", item)
		}
	}

	validationCases := []struct {
		name   string
		values url.Values
		want   string
	}{
		{name: "no resources", values: url.Values{"datum": {"2026-12-29"}, "start": {"4"}, "eind": {"8"}}, want: "Kies minimaal één geldig object."},
		{name: "invalid slots", values: url.Values{"datum": {"2026-12-29"}, "start": {"8"}, "eind": {"4"}, "resources": {"1"}}, want: "geldige begintijd en eindtijd"},
		{name: "long title", values: url.Values{"datum": {"2026-12-29"}, "start": {"4"}, "eind": {"8"}, "resources": {"1"}, "titel": {strings.Repeat("x", 151)}}, want: "maximaal 150"},
		{name: "missing until", values: url.Values{"datum": {"2026-12-29"}, "start": {"4"}, "eind": {"8"}, "resources": {"1"}, "herhaling": {afschrijfdomain.RecurrenceWeekly}}, want: "einddatum"},
	}
	for _, tc := range validationCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.handler.AdminCreateBlock(rec, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades", tc.values, nil, f.admin))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("status=%d body=%q, want %q", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
	missing := httptest.NewRecorder()
	f.handler.AdminDeleteBlock(missing, afschrijfRequest(http.MethodPost, "/admin/afschrijfmap/blokkades/99/delete", nil, map[string]string{"blockId": "99"}, f.admin))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing block delete status=%d, want 404", missing.Code)
	}
}
