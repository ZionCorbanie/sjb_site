package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
)

func debtorUintPtr(value uint) *uint {
	return &value
}

func TestParseDebtorNumber(t *testing.T) {
	existingValue := uint(77)
	existing := &existingValue

	cases := []struct {
		name         string
		form         url.Values
		postForm     url.Values
		existing     *uint
		wantNumber   *uint
		wantChanged  bool
		wantErr      string
		checkSamePtr bool
	}{
		{
			name:         "field absent in form and post form preserves existing",
			form:         url.Values{},
			postForm:     url.Values{},
			existing:     existing,
			wantNumber:   existing,
			wantChanged:  false,
			checkSamePtr: true,
		},
		{
			name:        "field absent with nil existing stays nil",
			form:        url.Values{},
			postForm:    url.Values{},
			existing:    nil,
			wantNumber:  nil,
			wantChanged: false,
		},
		{
			name:        "only post form populated",
			form:        url.Values{},
			postForm:    url.Values{"debtor_number": {" 123 "}},
			existing:    existing,
			wantNumber:  debtorUintPtr(123),
			wantChanged: true,
		},
		{
			name:        "valid number trims whitespace",
			form:        url.Values{"debtor_number": {" 123 "}},
			postForm:    url.Values{"debtor_number": {" 123 "}},
			existing:    existing,
			wantNumber:  debtorUintPtr(123),
			wantChanged: true,
		},
		{
			name:        "empty value clears existing",
			form:        url.Values{"debtor_number": {""}},
			postForm:    url.Values{"debtor_number": {""}},
			existing:    existing,
			wantNumber:  nil,
			wantChanged: true,
		},
		{
			name:        "whitespace value clears existing",
			form:        url.Values{"debtor_number": {"   "}},
			postForm:    url.Values{"debtor_number": {"   "}},
			existing:    existing,
			wantNumber:  nil,
			wantChanged: true,
		},
		{
			name:        "empty slice value clears existing",
			form:        url.Values{"debtor_number": {}},
			postForm:    url.Values{"debtor_number": {}},
			existing:    existing,
			wantNumber:  nil,
			wantChanged: true,
		},
		{
			name:        "empty value with nil existing stays nil",
			form:        url.Values{"debtor_number": {""}},
			postForm:    url.Values{"debtor_number": {""}},
			existing:    nil,
			wantNumber:  nil,
			wantChanged: true,
		},
		{
			name:     "zero rejected",
			form:     url.Values{"debtor_number": {"0"}},
			postForm: url.Values{"debtor_number": {"0"}},
			existing: existing,
			wantErr:  "Voer een geldig debiteurnummer in.",
		},
		{
			name:     "negative rejected",
			form:     url.Values{"debtor_number": {"-1"}},
			postForm: url.Values{"debtor_number": {"-1"}},
			existing: existing,
			wantErr:  "Voer een geldig debiteurnummer in.",
		},
		{
			name:     "non numeric rejected",
			form:     url.Values{"debtor_number": {"abc"}},
			postForm: url.Values{"debtor_number": {"abc"}},
			existing: existing,
			wantErr:  "Voer een geldig debiteurnummer in.",
		},
		{
			name:     "decimal rejected",
			form:     url.Values{"debtor_number": {"12.5"}},
			postForm: url.Values{"debtor_number": {"12.5"}},
			existing: existing,
			wantErr:  "Voer een geldig debiteurnummer in.",
		},
		{
			name:     "overflow rejected",
			form:     url.Values{"debtor_number": {"18446744073709551616"}},
			postForm: url.Values{"debtor_number": {"18446744073709551616"}},
			existing: existing,
			wantErr:  "Voer een geldig debiteurnummer in.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = tc.form
			req.PostForm = tc.postForm
			got, changed, err := parseDebtorNumber(req, tc.existing)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if changed != tc.wantChanged {
				t.Fatalf("changed = %v, want %v", changed, tc.wantChanged)
			}
			if tc.checkSamePtr {
				if got != tc.existing {
					t.Fatalf("expected existing pointer to be preserved")
				}
				return
			}
			if (got == nil) != (tc.wantNumber == nil) {
				t.Fatalf("number = %v, want %v", got, tc.wantNumber)
			}
			if got != nil && *got != *tc.wantNumber {
				t.Fatalf("number = %d, want %d", *got, *tc.wantNumber)
			}
		})
	}
}

func TestDebtorNumberErrorMessage(t *testing.T) {
	if got := debtorNumberErrorMessage(store.ErrDebtorNumberInUse); got != "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep." {
		t.Fatalf("unexpected message %q", got)
	}
	if got := debtorNumberErrorMessage(fmt.Errorf("wrap: %w", store.ErrDebtorNumberInUse)); got != "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep." {
		t.Fatalf("expected wrapped error to map to friendly message, got %q", got)
	}
	if got := debtorNumberErrorMessage(errors.New("opslaan mislukt")); got != "opslaan mislukt" {
		t.Fatalf("unexpected passthrough message %q", got)
	}
}

type debtorAdminUserStore struct {
	*stubAdminUserStore
	patches  []store.User
	patchErr error
}

func (s *debtorAdminUserStore) PatchUser(user store.User) error {
	if s.patchErr != nil {
		return s.patchErr
	}
	s.patches = append(s.patches, user)
	return nil
}

func newDebtorUserHandler(userStore store.UserStore, activityStore *stubAdminActivityStore) *UserHandler {
	return NewUserHandler(UserHandlerParams{
		UserStore:     userStore,
		RoleStore:     newStubRoleStore(),
		ActivityStore: activityStore,
	})
}

func debtorUserPatchRequest(t *testing.T, userID string, fields map[string]string, actor *store.User) *http.Request {
	t.Helper()
	base := map[string]string{
		"firstname": "Daan",
		"lastname":  "Visser",
		"email":     "daan@sjb.local",
		"phone":     "0612345678",
		"address":   "Oude Delft 1",
		"username":  "daan.visser",
	}
	for key, value := range fields {
		base[key] = value
	}
	req := promoFormRequest(t, http.MethodPatch, "/admin/leden/"+userID, base)
	req = withChiParams(req, map[string]string{"userId": userID})
	req = withAdminGroupUser(req, actor)
	return req
}

func TestAdminUserPatchDebtorNumberUpdatePreserveAndClear(t *testing.T) {
	existingDebtor := uint(400)

	t.Run("update debtor number", func(t *testing.T) {
		userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
			{ID: 7, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", DebtorNumber: &existingDebtor},
		}}}
		activity := &stubAdminActivityStore{}
		handler := newDebtorUserHandler(userStore, activity)
		req := debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": " 501 "}, &store.User{ID: 1, UserType: "admin"})
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(userStore.patches) != 1 {
			t.Fatalf("expected 1 patch, got %+v", userStore.patches)
		}
		patch := userStore.patches[0]
		if patch.ID != 7 || patch.DebtorNumber == nil || *patch.DebtorNumber != 501 || patch.ClearDebtorNumber {
			t.Fatalf("unexpected debtor patch: %+v", patch)
		}
		if patch.FirstName != "Daan" || patch.Email != "daan@sjb.local" || patch.PhoneNumber != "0612345678" || patch.Username != "daan.visser" {
			t.Fatalf("unexpected profile fields in patch: %+v", patch)
		}
		if redirect := rec.Header().Get("HX-Redirect"); redirect != "" {
			t.Fatalf("unexpected HX-Redirect %q after updating user", redirect)
		}
		if reswap := rec.Header().Get("HX-Reswap"); reswap != "none" {
			t.Fatalf("HX-Reswap = %q, want none to stay on the edit page", reswap)
		}
		if !strings.Contains(rec.Header().Get("HX-Trigger"), "Account van Daan aangepast") {
			t.Fatalf("expected popup trigger, got %q", rec.Header().Get("HX-Trigger"))
		}
		if len(activity.entries) != 1 || activity.entries[0].Action != "updated" || activity.entries[0].EntityType != "user" || activity.entries[0].EntityID != 7 {
			t.Fatalf("unexpected activity entries: %+v", activity.entries)
		}
	})

	t.Run("absent field preserves existing", func(t *testing.T) {
		userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
			{ID: 7, FirstName: "Daan", LastName: "Visser", DebtorNumber: &existingDebtor},
		}}}
		handler := newDebtorUserHandler(userStore, &stubAdminActivityStore{})
		rec := httptest.NewRecorder()
		handler.Patch(rec, debtorUserPatchRequest(t, "7", nil, &store.User{ID: 1, UserType: "admin"}))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(userStore.patches) != 1 {
			t.Fatalf("expected 1 patch, got %+v", userStore.patches)
		}
		patch := userStore.patches[0]
		if patch.DebtorNumber == nil || *patch.DebtorNumber != 400 || patch.ClearDebtorNumber {
			t.Fatalf("expected existing debtor 400 to be preserved, got %+v", patch)
		}
	})

	for _, raw := range []string{"", "   "} {
		t.Run(fmt.Sprintf("empty value %q clears existing", raw), func(t *testing.T) {
			userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
				{ID: 7, FirstName: "Daan", LastName: "Visser", DebtorNumber: &existingDebtor},
			}}}
			handler := newDebtorUserHandler(userStore, &stubAdminActivityStore{})
			rec := httptest.NewRecorder()
			handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": raw}, &store.User{ID: 1, UserType: "admin"}))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			patch := userStore.patches[0]
			if patch.DebtorNumber != nil || !patch.ClearDebtorNumber {
				t.Fatalf("expected debtor to be cleared, got %+v", patch)
			}
		})
	}

	t.Run("empty value when no existing debtor does not set clear flag", func(t *testing.T) {
		userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
			{ID: 7, FirstName: "Daan", LastName: "Visser", DebtorNumber: nil},
		}}}
		handler := newDebtorUserHandler(userStore, &stubAdminActivityStore{})
		rec := httptest.NewRecorder()
		handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": ""}, &store.User{ID: 1, UserType: "admin"}))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		patch := userStore.patches[0]
		if patch.DebtorNumber != nil || patch.ClearDebtorNumber {
			t.Fatalf("expected nil debtor without clear flag, got %+v", patch)
		}
	})

	t.Run("admin access permission can update debtor", func(t *testing.T) {
		userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
			{ID: 7, FirstName: "Daan", LastName: "Visser", DebtorNumber: &existingDebtor},
		}}}
		handler := newDebtorUserHandler(userStore, &stubAdminActivityStore{})
		actor := &store.User{ID: 9, UserType: "lid"}
		req := debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": "502"}, actor)
		req = req.WithContext(context.WithValue(req.Context(), middleware.PermissionsKey, []string{store.PermissionAdminAccess}))
		rec := httptest.NewRecorder()
		handler.Patch(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		patch := userStore.patches[0]
		if patch.DebtorNumber == nil || *patch.DebtorNumber != 502 {
			t.Fatalf("expected permission-based admin to update debtor, got %+v", patch)
		}
	})
}

func TestAdminUserPatchDebtorNumberErrors(t *testing.T) {
	existingDebtor := uint(400)
	newUserStore := func() *debtorAdminUserStore {
		return &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
			{ID: 7, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", DebtorNumber: &existingDebtor},
		}}}
	}

	for _, raw := range []string{"0", "-1", "abc", "12.5", "18446744073709551616"} {
		t.Run("invalid "+raw, func(t *testing.T) {
			userStore := newUserStore()
			activity := &stubAdminActivityStore{}
			handler := newDebtorUserHandler(userStore, activity)
			rec := httptest.NewRecorder()
			handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": raw}, &store.User{ID: 1, UserType: "admin"}))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "Voer een geldig debiteurnummer in.") {
				t.Fatalf("expected invalid debtor message, got %q", rec.Body.String())
			}
			if len(userStore.patches) != 0 || len(activity.entries) != 0 {
				t.Fatalf("expected no patch or activity on invalid debtor")
			}
			if rec.Header().Get("HX-Redirect") != "" {
				t.Fatalf("did not expect HX-Redirect on error")
			}
		})
	}

	t.Run("duplicate debtor error is translated", func(t *testing.T) {
		userStore := newUserStore()
		userStore.patchErr = fmt.Errorf("opslaan: %w", store.ErrDebtorNumberInUse)
		activity := &stubAdminActivityStore{}
		handler := newDebtorUserHandler(userStore, activity)
		rec := httptest.NewRecorder()
		handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": "601"}, &store.User{ID: 1, UserType: "admin"}))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep.") {
			t.Fatalf("expected friendly duplicate message, got %q", rec.Body.String())
		}
		if len(activity.entries) != 0 {
			t.Fatalf("did not expect activity on duplicate debtor error")
		}
	})

	t.Run("other patch error is shown", func(t *testing.T) {
		userStore := newUserStore()
		userStore.patchErr = errors.New("opslaan mislukt")
		activity := &stubAdminActivityStore{}
		handler := newDebtorUserHandler(userStore, activity)
		rec := httptest.NewRecorder()
		handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": "501"}, &store.User{ID: 1, UserType: "admin"}))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "opslaan mislukt") {
			t.Fatalf("expected patch error message, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(activity.entries) != 0 {
			t.Fatalf("did not expect activity on patch error")
		}
	})

	t.Run("non admin cannot change debtor number", func(t *testing.T) {
		userStore := newUserStore()
		activity := &stubAdminActivityStore{}
		handler := newDebtorUserHandler(userStore, activity)
		rec := httptest.NewRecorder()
		handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": "999"}, &store.User{ID: 7, UserType: "lid"}))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(userStore.patches) != 1 {
			t.Fatalf("expected 1 patch, got %+v", userStore.patches)
		}
		patch := userStore.patches[0]
		if patch.DebtorNumber == nil || *patch.DebtorNumber != 400 || patch.ClearDebtorNumber {
			t.Fatalf("expected non-admin patch to preserve debtor 400, got %+v", patch)
		}
	})

	t.Run("non admin cannot edit another member", func(t *testing.T) {
		userStore := newUserStore()
		handler := newDebtorUserHandler(userStore, &stubAdminActivityStore{})
		rec := httptest.NewRecorder()
		handler.Patch(rec, debtorUserPatchRequest(t, "7", map[string]string{"debtor_number": "999"}, &store.User{ID: 8, UserType: "lid"}))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(userStore.patches) != 0 {
			t.Fatalf("did not expect patch for forbidden request")
		}
	})
}

func TestUserEditRendersDebtorNumberField(t *testing.T) {
	existingDebtor := uint(501)
	userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{
		{ID: 7, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local", DebtorNumber: &existingDebtor},
	}}}
	handler := newDebtorUserHandler(userStore, &stubAdminActivityStore{})
	req := withChiParams(httptest.NewRequest(http.MethodGet, "/admin/leden/7", nil), map[string]string{"userId": "7"})
	req = withAdminGroupUser(req, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Edit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`name="debtor_number"`,
		`id="debtor_number"`,
		`value="501"`,
		"Vul het debiteurnummer uit de kassa in. Laat leeg om de koppeling te verwijderen.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in user edit page", want)
		}
	}
}

type debtorAdminGroupStore struct {
	*stubAdminGroupStore
	saveErr error
}

func (s *debtorAdminGroupStore) SaveGroup(group *store.Group, parentID uint) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	for _, existing := range s.groups {
		if existing.ID == group.ID {
			continue
		}
		if group.DebtorNumber != nil && existing.DebtorNumber != nil && *existing.DebtorNumber == *group.DebtorNumber {
			return store.ErrDebtorNumberInUse
		}
	}
	return s.stubAdminGroupStore.SaveGroup(group, parentID)
}

func (s *debtorAdminGroupStore) CreateGroup(group *store.Group) error {
	return s.SaveGroup(group, 0)
}

func debtorGroupFields(extra map[string]string) map[string]string {
	fields := map[string]string{
		"name":       "Testgroep",
		"group_type": "commissie",
		"start_date": "2026-09-01",
	}
	for key, value := range extra {
		fields[key] = value
	}
	return fields
}

func TestAdminGroupCreateDebtorNumber(t *testing.T) {
	t.Run("valid debtor number saved", func(t *testing.T) {
		groupStore := &debtorAdminGroupStore{stubAdminGroupStore: &stubAdminGroupStore{}}
		activity := &stubAdminActivityStore{}
		handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activity)
		req := promoFormRequest(t, http.MethodPost, "/admin/groepen", debtorGroupFields(map[string]string{"debtor_number": " 601 "}))
		req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
		rec := httptest.NewRecorder()
		handler.Create(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 1 {
			t.Fatalf("expected 1 saved group, got %+v", groupStore.saved)
		}
		saved := groupStore.saved[0].Group
		if saved.DebtorNumber == nil || *saved.DebtorNumber != 601 {
			t.Fatalf("expected debtor number 601, got %+v", saved.DebtorNumber)
		}
		if len(activity.entries) != 1 || activity.entries[0].Action != "created" {
			t.Fatalf("unexpected activity entries: %+v", activity.entries)
		}
		body := rec.Body.String()
		for _, want := range []string{`name="debtor_number"`, `value="601"`, "Vul het debiteurnummer uit de kassa in. Laat leeg om de koppeling te verwijderen."} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in group editor response", want)
			}
		}
	})

	t.Run("absent or empty debtor number stays nil", func(t *testing.T) {
		for name, extra := range map[string]map[string]string{
			"absent": nil,
			"empty":  {"debtor_number": ""},
			"spaces": {"debtor_number": "   "},
		} {
			t.Run(name, func(t *testing.T) {
				groupStore := &debtorAdminGroupStore{stubAdminGroupStore: &stubAdminGroupStore{}}
				handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})
				req := promoFormRequest(t, http.MethodPost, "/admin/groepen", debtorGroupFields(extra))
				req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
				rec := httptest.NewRecorder()
				handler.Create(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
				}
				if len(groupStore.saved) != 1 || groupStore.saved[0].Group.DebtorNumber != nil {
					t.Fatalf("expected nil debtor number, got %+v", groupStore.saved)
				}
			})
		}
	})

	for _, raw := range []string{"0", "-1", "abc", "12.5"} {
		t.Run("invalid "+raw, func(t *testing.T) {
			groupStore := &debtorAdminGroupStore{stubAdminGroupStore: &stubAdminGroupStore{}}
			activity := &stubAdminActivityStore{}
			handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activity)
			req := promoFormRequest(t, http.MethodPost, "/admin/groepen", debtorGroupFields(map[string]string{"debtor_number": raw}))
			req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
			rec := httptest.NewRecorder()
			handler.Create(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, "Voer een geldig debiteurnummer in.") || !strings.Contains(body, `id="group-form-error"`) {
				t.Fatalf("expected invalid debtor form error, got %q", body)
			}
			if len(groupStore.saved) != 0 || len(activity.entries) != 0 {
				t.Fatalf("expected no save or activity on invalid debtor")
			}
		})
	}

	t.Run("duplicate debtor number rejected", func(t *testing.T) {
		existing := uint(601)
		groupStore := &debtorAdminGroupStore{stubAdminGroupStore: &stubAdminGroupStore{groups: []store.Group{
			{ID: 2, Name: "Bestaande groep", GroupType: "commissie", DebtorNumber: &existing},
		}}}
		activity := &stubAdminActivityStore{}
		handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activity)
		req := promoFormRequest(t, http.MethodPost, "/admin/groepen", debtorGroupFields(map[string]string{"debtor_number": "601"}))
		req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
		rec := httptest.NewRecorder()
		handler.Create(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep.") {
			t.Fatalf("expected friendly duplicate message, got %q", rec.Body.String())
		}
		if len(groupStore.saved) != 0 || len(activity.entries) != 0 {
			t.Fatalf("expected no save or activity on duplicate debtor")
		}
	})
}

func TestAdminGroupUpdateDebtorNumberPreserveClearUpdateAndErrors(t *testing.T) {
	existingDebtor := uint(601)

	newUpdateFixture := func(t *testing.T) (*debtorAdminGroupStore, *stubAdminActivityStore, *GroupHandler) {
		t.Helper()
		groupStore := &debtorAdminGroupStore{stubAdminGroupStore: &stubAdminGroupStore{groups: []store.Group{
			{ID: 5, Name: "Oude naam", GroupType: "commissie", DebtorNumber: &existingDebtor},
			{ID: 6, Name: "Andere groep", GroupType: "commissie", DebtorNumber: debtorUintPtr(602)},
		}}}
		activity := &stubAdminActivityStore{}
		handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activity)
		return groupStore, activity, handler
	}

	updateRequest := func(t *testing.T, extra map[string]string) *http.Request {
		t.Helper()
		fields := debtorGroupFields(map[string]string{"name": "Nieuwe naam"})
		for key, value := range extra {
			fields[key] = value
		}
		req := promoFormRequest(t, http.MethodPut, "/admin/groepen/5", fields)
		req = withChiParams(req, map[string]string{"groupId": "5"})
		req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
		return req
	}

	t.Run("absent field preserves existing", func(t *testing.T) {
		groupStore, _, handler := newUpdateFixture(t)
		rec := httptest.NewRecorder()
		handler.Update(rec, updateRequest(t, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 1 {
			t.Fatalf("expected 1 save, got %+v", groupStore.saved)
		}
		saved := groupStore.saved[0].Group
		if saved.ID != 5 || saved.DebtorNumber == nil || *saved.DebtorNumber != 601 {
			t.Fatalf("expected debtor 601 to be preserved, got %+v", saved)
		}
	})

	t.Run("empty field clears existing", func(t *testing.T) {
		groupStore, _, handler := newUpdateFixture(t)
		rec := httptest.NewRecorder()
		handler.Update(rec, updateRequest(t, map[string]string{"debtor_number": ""}))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 1 || groupStore.saved[0].Group.DebtorNumber != nil {
			t.Fatalf("expected debtor to be cleared, got %+v", groupStore.saved)
		}
	})

	t.Run("new value updates existing", func(t *testing.T) {
		groupStore, _, handler := newUpdateFixture(t)
		rec := httptest.NewRecorder()
		handler.Update(rec, updateRequest(t, map[string]string{"debtor_number": "603"}))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		saved := groupStore.saved[0].Group
		if saved.DebtorNumber == nil || *saved.DebtorNumber != 603 {
			t.Fatalf("expected debtor 603, got %+v", saved.DebtorNumber)
		}
	})

	t.Run("invalid field rejected without saving", func(t *testing.T) {
		groupStore, activity, handler := newUpdateFixture(t)
		rec := httptest.NewRecorder()
		handler.Update(rec, updateRequest(t, map[string]string{"debtor_number": "abc"}))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Voer een geldig debiteurnummer in.") {
			t.Fatalf("expected invalid debtor message, got %q", rec.Body.String())
		}
		if len(groupStore.saved) != 0 || len(activity.entries) != 0 {
			t.Fatalf("expected no save or activity on invalid debtor")
		}
	})

	t.Run("duplicate of another group rejected", func(t *testing.T) {
		groupStore, activity, handler := newUpdateFixture(t)
		rec := httptest.NewRecorder()
		handler.Update(rec, updateRequest(t, map[string]string{"debtor_number": "602"}))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep.") {
			t.Fatalf("expected friendly duplicate message, got %q", rec.Body.String())
		}
		if len(groupStore.saved) != 0 || len(activity.entries) != 0 {
			t.Fatalf("expected no save or activity on duplicate debtor")
		}
	})

	t.Run("save error returns 500", func(t *testing.T) {
		groupStore, activity, handler := newUpdateFixture(t)
		groupStore.saveErr = errors.New("opslaan mislukt")
		rec := httptest.NewRecorder()
		handler.Update(rec, updateRequest(t, map[string]string{"debtor_number": "603"}))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Error saving group") {
			t.Fatalf("expected 500 save error, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 0 || len(activity.entries) != 0 {
			t.Fatalf("expected no save or activity on generic save error")
		}
	})
}
