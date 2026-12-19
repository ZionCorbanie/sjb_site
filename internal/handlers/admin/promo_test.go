package admin

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
)

type stubPromoStore struct {
	promos    []store.Promo
	saved     []store.Promo
	deleted   []string
	saveErr   error
	getAllErr error
}

func (s *stubPromoStore) SavePromo(promo *store.Promo) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.saved = append(s.saved, *promo)
	if promo.ID == 0 {
		promo.ID = uint(len(s.promos) + 1)
		s.promos = append(s.promos, *promo)
		return nil
	}
	for i := range s.promos {
		if s.promos[i].ID == promo.ID {
			s.promos[i] = *promo
			return nil
		}
	}
	s.promos = append(s.promos, *promo)
	return nil
}

func (s *stubPromoStore) GetActivePromos() (*[]store.Promo, error) {
	return &s.promos, nil
}

func (s *stubPromoStore) GetAllPromos() (*[]store.Promo, error) {
	if s.getAllErr != nil {
		return nil, s.getAllErr
	}
	list := append([]store.Promo(nil), s.promos...)
	return &list, nil
}

func (s *stubPromoStore) GetPromo(promoId string) (*store.Promo, error) {
	for i := range s.promos {
		if promoId == strconv.FormatUint(uint64(s.promos[i].ID), 10) {
			promo := s.promos[i]
			return &promo, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubPromoStore) PatchPromo(promo store.Promo) error {
	return nil
}

func (s *stubPromoStore) DeletePromo(promoId string) error {
	s.deleted = append(s.deleted, promoId)
	return nil
}

func (s *stubPromoStore) DeleteInactivePromos() error {
	now := time.Now()
	kept := make([]store.Promo, 0, len(s.promos))
	for _, promo := range s.promos {
		if !now.After(promo.EndDate) {
			kept = append(kept, promo)
		}
	}
	s.promos = kept
	return nil
}

type stubAdminActivityStore struct {
	entries []store.ActivityLog
}

func (s *stubAdminActivityStore) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}

func (s *stubAdminActivityStore) GetActivities(filter store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return nil, 0, nil
}

func (s *stubAdminActivityStore) GetRecentActivities(limit int) (*[]store.ActivityLog, error) {
	return nil, nil
}

func promoFormRequest(t *testing.T, method, target string, fields map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(method, target, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("HX-Request", "true")
	return req
}

func TestPromoNewHTMXReturnsEditorPartial(t *testing.T) {
	promoStore := &stubPromoStore{}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore, ActivityStore: &stubAdminActivityStore{}})

	req := httptest.NewRequest(http.MethodGet, "/admin/promo", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	handler.New(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Nieuwe promo") || !strings.Contains(body, `hx-post="/admin/promo"`) {
		t.Fatalf("expected promo editor partial, got %q", body)
	}
	if strings.Contains(body, "<!DOCTYPE html>") {
		t.Fatalf("expected partial without document layout")
	}
}

func TestPromoPutValidatesForm(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]string
		want   string
	}{
		{
			name:   "missing title and content",
			fields: map[string]string{"title": "", "content": "", "startDate": "2026-12-20", "endDate": "2026-12-25"},
			want:   "Vul een titel en bericht in.",
		},
		{
			name:   "missing dates",
			fields: map[string]string{"title": "Feest", "content": "Kom gezellig langs", "startDate": "", "endDate": "2026-12-25"},
			want:   "Kies een geldige start- en einddatum.",
		},
		{
			name:   "end before start",
			fields: map[string]string{"title": "Feest", "content": "Kom gezellig langs", "startDate": "2026-12-25", "endDate": "2026-12-20"},
			want:   "De einddatum mag niet voor de startdatum liggen.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			promoStore := &stubPromoStore{}
			handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore, ActivityStore: &stubAdminActivityStore{}})

			rec := httptest.NewRecorder()
			handler.Put(rec, promoFormRequest(t, http.MethodPost, "/admin/promo", tc.fields))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", rec.Code)
			}
			if body := rec.Body.String(); !strings.Contains(body, tc.want) || !strings.Contains(body, `role="alert"`) {
				t.Fatalf("expected validation message %q, got %q", tc.want, body)
			}
			if len(promoStore.saved) != 0 {
				t.Fatalf("expected no promo to be saved")
			}
		})
	}
}

func TestPromoPutCreatesPromoAndRendersList(t *testing.T) {
	promoStore := &stubPromoStore{}
	activityStore := &stubAdminActivityStore{}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore, ActivityStore: activityStore})

	rec := httptest.NewRecorder()
	req := promoFormRequest(t, http.MethodPost, "/admin/promo", map[string]string{
		"title":     "Nieuwjaarsborrel",
		"content":   "Kom gezellig langs op het prikbord.",
		"startDate": "2026-12-20",
		"endDate":   "2026-12-25",
	})
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &store.User{
		ID:        4,
		FirstName: "Sanne",
		LastName:  "Bakker",
	}))
	handler.Put(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(promoStore.saved) != 1 {
		t.Fatalf("expected 1 saved promo, got %d", len(promoStore.saved))
	}
	saved := promoStore.saved[0]
	if saved.Title != "Nieuwjaarsborrel" || saved.Image != "/static/img/placeholder-group.png" {
		t.Fatalf("unexpected saved promo %+v", saved)
	}
	wantStart := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if !saved.StartDate.Equal(wantStart) {
		t.Fatalf("unexpected start date %v", saved.StartDate)
	}
	if body := rec.Body.String(); !strings.Contains(body, `id="promos"`) || !strings.Contains(body, "Nieuwjaarsborrel") {
		t.Fatalf("expected updated promo list, got %q", body)
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Promo aangemaakt") {
		t.Fatalf("expected popup trigger, got %q", trigger)
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].EntityType != "promo" || activityStore.entries[0].Action != "created" {
		t.Fatalf("unexpected activity entries: %+v", activityStore.entries)
	}
}

func TestPromoDeleteInactiveRendersRemainingPromos(t *testing.T) {
	now := time.Now()
	promoStore := &stubPromoStore{promos: []store.Promo{
		{ID: 1, Title: "Verlopen promo", StartDate: now.Add(-72 * time.Hour), EndDate: now.Add(-24 * time.Hour)},
		{ID: 2, Title: "Actieve promo", StartDate: now.Add(-24 * time.Hour), EndDate: now.Add(24 * time.Hour)},
	}}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore, ActivityStore: &stubAdminActivityStore{}})

	req := httptest.NewRequest(http.MethodDelete, "/admin/promo/inactive", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	handler.DeleteInactive(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "Verlopen promo") || !strings.Contains(body, "Actieve promo") {
		t.Fatalf("expected only active promo in response, got %q", body)
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Inactieve promo's verwijderd") {
		t.Fatalf("expected cleanup popup trigger, got %q", trigger)
	}
}
