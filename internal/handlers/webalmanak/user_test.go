package webalmanak

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/handlers/handlertest"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type recordingPublicUserStore struct {
	*stubPublicUserStore
	patches []store.User
}

func (s *recordingPublicUserStore) PatchUser(user store.User) error {
	s.patches = append(s.patches, user)
	return nil
}

func TestUserPatchPreservesDebtorNumber(t *testing.T) {
	debtor := uint(501)
	base := &stubPublicUserStore{users: []store.User{{
		ID:           7,
		FirstName:    "Daan",
		LastName:     "Visser",
		Email:        "daan@sjb.local",
		PhoneNumber:  "0612345678",
		Adres:        "Oude Delft 1",
		DebtorNumber: &debtor,
		UserType:     "lid",
	}}}
	userStore := &recordingPublicUserStore{stubPublicUserStore: base}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:      userStore,
		GroupUserStore: &stubPublicGroupUserStore{},
		ActivityStore:  &handlertest.ActivityStore{},
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range map[string]string{
		"email":   "nieuw@sjb.local",
		"phone":   "0698765432",
		"address": "Nieuwe Delft 2",
	} {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/webalmanak/leden/7/edit", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, middleware.UserKey, &store.User{ID: 7, UserType: "lid"})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	handler.Patch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 {
		t.Fatalf("expected 1 patch, got %+v", userStore.patches)
	}
	patch := userStore.patches[0]
	if patch.ID != 7 || patch.Email != "nieuw@sjb.local" || patch.PhoneNumber != "0698765432" || patch.Adres != "Nieuwe Delft 2" {
		t.Fatalf("unexpected profile patch: %+v", patch)
	}
	if patch.DebtorNumber == nil || *patch.DebtorNumber != 501 || patch.ClearDebtorNumber {
		t.Fatalf("expected debtor number to be preserved, got %+v", patch)
	}
}

func TestUserShowFiltersHiddenAndExtraGroups(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	user := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", UserType: "lid"}
	groupUserStore := &stubPublicGroupUserStore{userGroups: []store.GroupUser{
		{GroupID: 1, UserID: 7, Status: "lid", Function: "voorzitter", Group: store.Group{ID: 1, Name: "Zichtbare Commissie", GroupType: "commissie", StartDate: start}},
		{GroupID: 2, UserID: 7, Status: "lid", Function: "penningmeester", Group: store.Group{ID: 2, Name: "Geheime Groep", GroupType: "commissie", Hidden: true, StartDate: start}},
		{GroupID: 3, UserID: 7, Status: "lid", Function: "penningmeester", Group: store.Group{ID: 3, Name: "Persoonlijke BEER", GroupType: "extra", Hidden: true, StartDate: start}},
	}}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:      &stubPublicUserStore{users: []store.User{user}},
		GroupUserStore: groupUserStore,
		ActivityStore:  &handlertest.ActivityStore{},
	})
	req := httptest.NewRequest(http.MethodGet, "/webalmanak/leden/7", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	handler.Show(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Zichtbare Commissie") {
		t.Fatalf("expected visible group on member profile, got %q", body)
	}
	for _, forbidden := range []string{"Geheime Groep", "Persoonlijke BEER"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("did not expect %q on public member profile", forbidden)
		}
	}
}
