package webalmanak

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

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
