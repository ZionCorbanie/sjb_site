package admin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

type stubSjaarschStore struct {
	user       *store.User
	jaarclub   *store.Group
	err        error
	resetCalls []time.Time
	getCalls   []time.Time
}

func (s *stubSjaarschStore) GetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	s.getCalls = append(s.getCalls, day)
	return s.daily()
}

func (s *stubSjaarschStore) ResetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	s.resetCalls = append(s.resetCalls, day)
	return s.daily()
}

func (s *stubSjaarschStore) daily() (*store.DailySjaarsch, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.user == nil {
		return nil, nil
	}
	return &store.DailySjaarsch{User: s.user, Jaarclub: s.jaarclub}, nil
}

func TestSjaarschResetShufflesLogsAndShowsPopup(t *testing.T) {
	sjaarschStore := &stubSjaarschStore{user: &store.User{ID: 8, FirstName: "Daan", LastName: "Visser"}}
	activityStore := &stubAdminActivityStore{}
	handler := NewSjaarschHandler(SjaarschHandlerParams{SjaarschStore: sjaarschStore, ActivityStore: activityStore})

	req := httptest.NewRequest(http.MethodPost, "/admin/sjaarsch/reset", nil)
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Reset(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(sjaarschStore.resetCalls) != 1 {
		t.Fatalf("expected reset to be called once, got %d", len(sjaarschStore.resetCalls))
	}
	if len(sjaarschStore.getCalls) != 0 {
		t.Fatalf("expected only reset to be called, got %d daily calls", len(sjaarschStore.getCalls))
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Sjaarsch van de dag is nu Daan Visser") {
		t.Fatalf("expected popup trigger with new sjaarsch, got %q", trigger)
	}
	if len(activityStore.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %d", len(activityStore.entries))
	}
	entry := activityStore.entries[0]
	if entry.EntityType != "sjaarsch" || entry.Action != "reset" || entry.EntityID != 8 {
		t.Fatalf("unexpected activity metadata: %+v", entry)
	}
	if entry.ActorID != 4 || entry.ActorName != "Sanne Bakker" {
		t.Fatalf("unexpected activity actor: %+v", entry)
	}
	if !strings.Contains(entry.Summary, "Daan Visser") {
		t.Fatalf("expected summary to contain selected sjaarsch, got %q", entry.Summary)
	}
}

func TestSjaarschResetHandlesEmptyPool(t *testing.T) {
	sjaarschStore := &stubSjaarschStore{}
	activityStore := &stubAdminActivityStore{}
	handler := NewSjaarschHandler(SjaarschHandlerParams{SjaarschStore: sjaarschStore, ActivityStore: activityStore})

	req := httptest.NewRequest(http.MethodPost, "/admin/sjaarsch/reset", nil)
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Reset(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "geen sjaarschen") {
		t.Fatalf("expected empty-pool popup trigger, got %q", trigger)
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].EntityType != "sjaarsch" || activityStore.entries[0].Action != "reset" {
		t.Fatalf("expected reset activity entry, got %+v", activityStore.entries)
	}
}

func TestSjaarschResetStoreErrorReturns500WithoutLogging(t *testing.T) {
	sjaarschStore := &stubSjaarschStore{err: errors.New("database down")}
	activityStore := &stubAdminActivityStore{}
	handler := NewSjaarschHandler(SjaarschHandlerParams{SjaarschStore: sjaarschStore, ActivityStore: activityStore})

	req := httptest.NewRequest(http.MethodPost, "/admin/sjaarsch/reset", nil)
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Reset(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if len(activityStore.entries) != 0 {
		t.Fatalf("expected no activity log on failure, got %+v", activityStore.entries)
	}
	if rec.Header().Get("HX-Trigger") != "" {
		t.Fatalf("expected no popup trigger on failure, got %q", rec.Header().Get("HX-Trigger"))
	}
}
