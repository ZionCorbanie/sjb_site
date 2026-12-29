package content

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

type stubPublicSjaarschStore struct {
	daily *store.DailySjaarsch
	err   error
	calls int
	days  []time.Time
}

func (s *stubPublicSjaarschStore) GetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	s.calls++
	s.days = append(s.days, day)
	return s.daily, s.err
}

func (s *stubPublicSjaarschStore) ResetDailySjaarsch(day time.Time) (*store.DailySjaarsch, error) {
	return nil, errors.New("not used")
}

func TestSjaarschShowRendersDailySjaarschWithJaarclub(t *testing.T) {
	sjaarschStore := &stubPublicSjaarschStore{
		daily: &store.DailySjaarsch{
			User: &store.User{
				ID:        8,
				Username:  "daan.visser",
				FirstName: "Daan",
				LastName:  "Visser",
				Image:     "/static/uploads/user/daan.jpg",
			},
			Jaarclub: &store.Group{ID: 20, Name: "De Jonge Honden", Prefix: "J.C.", GroupType: "jaarclub"},
		},
	}
	handler := NewSjaarschHandler(SjaarschHandlerParams{SjaarschStore: sjaarschStore})

	req := httptest.NewRequest(http.MethodGet, "/sjaarsch", nil)
	rec := httptest.NewRecorder()
	handler.Show(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if sjaarschStore.calls != 1 {
		t.Fatalf("expected daily sjaarsch lookup once, got %d", sjaarschStore.calls)
	}
	if len(sjaarschStore.days) != 1 || time.Since(sjaarschStore.days[0]) > time.Minute {
		t.Fatalf("expected lookup for current day, got %v", sjaarschStore.days)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="sjaarsch"`,
		"Sjaarsch van de dag",
		"Daan Visser",
		"J.C. De Jonge Honden",
		`href="/webalmanak/leden/8"`,
		"/static/uploads/user/daan.jpg",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in sjaarsch response", want)
		}
	}
}

func TestSjaarschShowRendersEmptyState(t *testing.T) {
	handler := NewSjaarschHandler(SjaarschHandlerParams{SjaarschStore: &stubPublicSjaarschStore{}})

	req := httptest.NewRequest(http.MethodGet, "/sjaarsch", nil)
	rec := httptest.NewRecorder()
	handler.Show(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Geen sjaarsch van de dag gevonden") {
		t.Fatalf("expected empty state in sjaarsch response")
	}
	if !strings.Contains(rec.Body.String(), `class="text-xl font-semibold tracking-tight text-red-700"`) {
		t.Fatalf("expected empty sjaarsch heading to match loaded state styling: %s", rec.Body.String())
	}
}

func TestSjaarschShowReturns500OnStoreError(t *testing.T) {
	handler := NewSjaarschHandler(SjaarschHandlerParams{
		SjaarschStore: &stubPublicSjaarschStore{err: errors.New("database down")},
	})

	req := httptest.NewRequest(http.MethodGet, "/sjaarsch", nil)
	rec := httptest.NewRecorder()
	handler.Show(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	for _, want := range []string{"Sjaarsch kon niet worden geladen.", `hx-get="/sjaarsch"`, `id="sjaarsch"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("expected %q in sjaarsch error response, got %s", want, rec.Body.String())
		}
	}
}
