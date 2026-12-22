package admin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sjb_site/internal/hash"
	"sjb_site/internal/store"
)

type adminPasswordHashStub struct {
	generated []string
	result    string
	err       error
}

func (s *adminPasswordHashStub) ComparePasswordAndHash(string, string) (bool, error) {
	return false, nil
}

func (s *adminPasswordHashStub) GenerateFromPassword(password string) (string, error) {
	s.generated = append(s.generated, password)
	if s.err != nil {
		return "", s.err
	}
	if s.result != "" {
		return s.result, nil
	}
	return "hashed:" + password, nil
}

func newPasswordAdminUserHandler(userStore store.UserStore, activityStore store.ActivityStore, passwordHash hash.PasswordHash) *UserHandler {
	return NewUserHandler(UserHandlerParams{
		UserStore:     userStore,
		RoleStore:     newStubRoleStore(),
		ActivityStore: activityStore,
		PasswordHash:  passwordHash,
	})
}

func TestAdminUserEditRendersPasswordFieldsWithoutCurrentPassword(t *testing.T) {
	const oldHash = "bestaande-wachtwoordhash-die-niet-in-html-mag"
	userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{{
		ID:          7,
		FirstName:   "Daan",
		LastName:    "Visser",
		Username:    "daan.visser",
		Email:       "daan@sjb.local",
		PhoneNumber: "0612345678",
		Password:    oldHash,
	}}}}
	handler := newPasswordAdminUserHandler(userStore, &stubAdminActivityStore{}, &adminPasswordHashStub{})

	req := withChiParams(httptest.NewRequest(http.MethodGet, "/admin/leden/7", nil), map[string]string{"userId": "7"})
	req = withAdminGroupUser(req, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Edit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Wachtwoord wijzigen",
		"Laat beide velden leeg om het huidige wachtwoord te behouden.",
		`name="password"`,
		`id="password"`,
		`name="password_confirm"`,
		`id="password_confirm"`,
		`type="password"`,
		`autocomplete="new-password"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in user edit page", want)
		}
	}
	if strings.Contains(body, oldHash) {
		t.Fatalf("current password hash must not be rendered in the edit page")
	}
}

func TestAdminUserPatchPasswordChange(t *testing.T) {
	newStore := func() *debtorAdminUserStore {
		return &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{{
			ID:          7,
			FirstName:   "Daan",
			LastName:    "Visser",
			Username:    "daan.visser",
			Email:       "daan@sjb.local",
			PhoneNumber: "0612345678",
			Password:    "oud-hash",
		}}}}
	}

	t.Run("matching password is hashed and saved", func(t *testing.T) {
		userStore := newStore()
		activity := &stubAdminActivityStore{}
		hasher := &adminPasswordHashStub{}
		handler := newPasswordAdminUserHandler(userStore, activity, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "nieuw-wachtwoord",
			"password_confirm": "nieuw-wachtwoord",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(hasher.generated) != 1 || hasher.generated[0] != "nieuw-wachtwoord" {
			t.Fatalf("hashed passwords = %v, want [nieuw-wachtwoord]", hasher.generated)
		}
		if len(userStore.patches) != 1 {
			t.Fatalf("expected 1 patch, got %d", len(userStore.patches))
		}
		patch := userStore.patches[0]
		if patch.Password != "hashed:nieuw-wachtwoord" {
			t.Fatalf("saved password hash = %q, want hashed:nieuw-wachtwoord", patch.Password)
		}
		if patch.FirstName != "Daan" || patch.Email != "daan@sjb.local" || patch.PhoneNumber != "0612345678" {
			t.Fatalf("profile fields were not preserved in patch: %+v", patch)
		}
		if redirect := rec.Header().Get("HX-Redirect"); redirect != "" {
			t.Fatalf("unexpected HX-Redirect %q after changing password", redirect)
		}
		if reswap := rec.Header().Get("HX-Reswap"); reswap != "none" {
			t.Fatalf("HX-Reswap = %q, want none to stay on the edit page", reswap)
		}
		if !strings.Contains(rec.Header().Get("HX-Trigger"), "Account van Daan aangepast") {
			t.Fatalf("expected popup trigger, got %q", rec.Header().Get("HX-Trigger"))
		}
		if len(activity.entries) != 1 {
			t.Fatalf("expected 1 activity entry, got %+v", activity.entries)
		}
		entry := activity.entries[0]
		if entry.EntityType != "user" || entry.Action != "updated" || entry.EntityID != 7 || !strings.Contains(entry.Summary, "wachtwoord gewijzigd") {
			t.Fatalf("unexpected activity entry: %+v", entry)
		}
	})

	t.Run("blank password fields leave password unchanged", func(t *testing.T) {
		userStore := newStore()
		activity := &stubAdminActivityStore{}
		hasher := &adminPasswordHashStub{}
		handler := newPasswordAdminUserHandler(userStore, activity, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "",
			"password_confirm": "",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(hasher.generated) != 0 {
			t.Fatalf("blank password should not be hashed, got %v", hasher.generated)
		}
		if len(userStore.patches) != 1 || userStore.patches[0].Password != "" {
			t.Fatalf("blank password should not set a password patch, got %+v", userStore.patches)
		}
		if len(activity.entries) != 1 || strings.Contains(activity.entries[0].Summary, "wachtwoord") {
			t.Fatalf("blank password should not log password change: %+v", activity.entries)
		}
	})

	t.Run("mismatched confirmation is rejected", func(t *testing.T) {
		userStore := newStore()
		activity := &stubAdminActivityStore{}
		hasher := &adminPasswordHashStub{}
		handler := newPasswordAdminUserHandler(userStore, activity, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "nieuw-wachtwoord",
			"password_confirm": "ander-wachtwoord",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "De wachtwoorden komen niet overeen") {
			t.Fatalf("expected 400 mismatch error, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(hasher.generated) != 0 || len(userStore.patches) != 0 || len(activity.entries) != 0 {
			t.Fatalf("mismatch must not hash or save: hashed=%v patches=%+v activity=%+v", hasher.generated, userStore.patches, activity.entries)
		}
	})

	t.Run("confirmation without password is rejected", func(t *testing.T) {
		userStore := newStore()
		hasher := &adminPasswordHashStub{}
		handler := newPasswordAdminUserHandler(userStore, &stubAdminActivityStore{}, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "",
			"password_confirm": "nieuw-wachtwoord",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Vul een nieuw wachtwoord in") {
			t.Fatalf("expected 400 error, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(hasher.generated) != 0 || len(userStore.patches) != 0 {
			t.Fatalf("invalid password pair must not hash or save")
		}
	})

	t.Run("missing confirmation is rejected", func(t *testing.T) {
		userStore := newStore()
		hasher := &adminPasswordHashStub{}
		handler := newPasswordAdminUserHandler(userStore, &stubAdminActivityStore{}, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password": "nieuw-wachtwoord",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "De wachtwoorden komen niet overeen") {
			t.Fatalf("expected 400 mismatch error, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(hasher.generated) != 0 || len(userStore.patches) != 0 {
			t.Fatalf("missing confirmation must not hash or save")
		}
	})

	t.Run("hash failure is reported without saving", func(t *testing.T) {
		userStore := newStore()
		activity := &stubAdminActivityStore{}
		hasher := &adminPasswordHashStub{err: errors.New("hash kapot")}
		handler := newPasswordAdminUserHandler(userStore, activity, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "nieuw-wachtwoord",
			"password_confirm": "nieuw-wachtwoord",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Wachtwoord opslaan mislukt") {
			t.Fatalf("expected 500 hash error, got %d: %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "hash kapot") {
			t.Fatalf("internal hash error should not be exposed")
		}
		if len(userStore.patches) != 0 || len(activity.entries) != 0 {
			t.Fatalf("hash failure must not save or log")
		}
	})

	t.Run("missing password hasher is handled", func(t *testing.T) {
		userStore := newStore()
		handler := newPasswordAdminUserHandler(userStore, &stubAdminActivityStore{}, nil)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "nieuw-wachtwoord",
			"password_confirm": "nieuw-wachtwoord",
		}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Wachtwoord opslaan mislukt") {
			t.Fatalf("expected 500 error, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(userStore.patches) != 0 {
			t.Fatalf("missing hasher must not save")
		}
	})

	t.Run("non-admin cannot change own password through admin handler", func(t *testing.T) {
		userStore := newStore()
		hasher := &adminPasswordHashStub{}
		handler := newPasswordAdminUserHandler(userStore, &stubAdminActivityStore{}, hasher)
		req := debtorUserPatchRequest(t, "7", map[string]string{
			"password":         "nieuw-wachtwoord",
			"password_confirm": "nieuw-wachtwoord",
		}, &store.User{ID: 7, UserType: "lid"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(hasher.generated) != 0 || len(userStore.patches) != 0 {
			t.Fatalf("non-admin must not change password")
		}
	})
}
