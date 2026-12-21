package admin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
)

type recordingAdminUserStore struct {
	*stubAdminUserStore
	patches []store.User
}

func (s *recordingAdminUserStore) PatchUser(user store.User) error {
	s.patches = append(s.patches, user)
	for i := range s.stubAdminUserStore.users {
		if s.stubAdminUserStore.users[i].ID == user.ID {
			if user.UserType != "" {
				s.stubAdminUserStore.users[i].UserType = user.UserType
			}
		}
	}
	return nil
}

func TestUserEditShowsRolesReceiptsAndSources(t *testing.T) {
	emma := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local", UserType: "lid"}
	userStore := &recordingAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{emma}}}
	roleStore := newStubRoleStore()
	role1 := store.Role{ID: 1, Name: "Formulierbeheerder", Description: "Beheert formulieren"}
	role2 := store.Role{ID: 2, Name: "Bestuur", Description: "Bestuursrol"}
	roleStore.roles = []store.Role{role1, role2}
	roleStore.permissions[1] = []string{store.PermissionFormsManage}
	roleStore.permissions[2] = []string{store.PermissionAdminAccess, store.PermissionFormsManage}
	roleStore.userAccess[7] = &store.UserRoleAccess{
		DirectRoles: []store.RoleGrant{{Role: role1, Permissions: []string{store.PermissionFormsManage}}},
		GroupRoles: []store.GroupRoleGrant{{
			Group:       store.Group{ID: 5, Name: "Bestuur 2026", Prefix: "Bestuur", GroupType: "bestuur"},
			Role:        role2,
			Permissions: []string{store.PermissionAdminAccess, store.PermissionFormsManage},
		}},
	}
	activityStore := &stubAdminActivityStore{}
	handler := NewUserHandler(UserHandlerParams{UserStore: userStore, RoleStore: roleStore, ActivityStore: activityStore})

	req := withChiParams(httptest.NewRequest(http.MethodGet, "/admin/leden/7", nil), map[string]string{"userId": "7"})
	req = withAdminGroupUser(req, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Edit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`hx-patch="/admin/leden/7"`,
		`action="/admin/leden/7/rollen"`,
		"Rollen en rechten",
		"Deze sectie wordt apart van de profielgegevens opgeslagen.",
		"Accounttoegang",
		`name="is_admin"`,
		"Directe rollen",
		`name="role_ids" value="1"`,
		`name="role_ids" value="2"`,
		"Formulierbeheerder",
		"Bestuur 2026",
		"Rollen via groepen",
		"Effectieve rechten en herkomst",
		"Direct via rol “Formulierbeheerder”",
		"Via groep “Bestuur 2026” (rol “Bestuur”)",
		"Toegekend",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in user edit roles section", want)
		}
	}
	if strings.Contains(body, "Niet toegekend") && !strings.Contains(body, "Beheerderstoegang") {
		t.Fatalf("expected effective permission table")
	}
}

func TestUserRolesUpdateSeparatelySavesRolesAndAdminToggle(t *testing.T) {
	emma := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local", UserType: "lid"}
	userStore := &recordingAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{emma}}}
	roleStore := newStubRoleStore()
	roleStore.roles = []store.Role{{ID: 1, Name: "Formulierbeheerder"}, {ID: 2, Name: "Bestuur"}}
	roleStore.userAccess[7] = &store.UserRoleAccess{
		DirectRoles: []store.RoleGrant{{Role: roleStore.roles[1], Permissions: []string{store.PermissionFormsManage}}},
	}
	activityStore := &stubAdminActivityStore{}
	handler := NewUserHandler(UserHandlerParams{UserStore: userStore, RoleStore: roleStore, ActivityStore: activityStore})

	form := url.Values{"role_ids": {"1"}, "is_admin": {"1"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/leden/7/rollen", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = withChiParams(req, map[string]string{"userId": "7"})
	req = withAdminGroupUser(req, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.UpdateRoles(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/admin/leden/7?roles_saved=1" {
		t.Fatalf("unexpected redirect %q", location)
	}
	if roleStore.lastDirectUser != 7 || len(roleStore.lastDirectRoles) != 1 || roleStore.lastDirectRoles[0] != 1 {
		t.Fatalf("expected direct role 1 saved for user 7, got user=%d roles=%+v", roleStore.lastDirectUser, roleStore.lastDirectRoles)
	}
	if len(userStore.patches) != 1 || userStore.patches[0].UserType != "admin" || userStore.patches[0].Email != "" {
		t.Fatalf("expected only admin user type saved, got %+v", userStore.patches)
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].Action != "roles_updated" || !strings.Contains(activityStore.entries[0].Summary, "beheerder gemaakt") {
		t.Fatalf("expected roles update activity, got %+v", activityStore.entries)
	}

	// Removing admin access from an old member restores oud_lid.
	oldAdmin := store.User{ID: 8, FirstName: "Oud", LastName: "Bestuur", UserType: "admin", EndDate: time.Now().Add(-24 * time.Hour)}
	userStore.stubAdminUserStore.users = append(userStore.stubAdminUserStore.users, oldAdmin)
	userStore.patches = nil
	roleStore.lastDirectRoles = nil
	roleStore.userAccess[8] = &store.UserRoleAccess{}
	emptyForm := url.Values{}
	removeReq := httptest.NewRequest(http.MethodPost, "/admin/leden/8/rollen", strings.NewReader(emptyForm.Encode()))
	removeReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	removeReq = withChiParams(removeReq, map[string]string{"userId": "8"})
	removeReq = withAdminGroupUser(removeReq, &store.User{ID: 1, UserType: "admin"})
	removeRec := httptest.NewRecorder()
	handler.UpdateRoles(removeRec, removeReq)
	if removeRec.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect, got %d: %s", removeRec.Code, removeRec.Body.String())
	}
	if len(userStore.patches) != 1 || userStore.patches[0].UserType != "oud_lid" {
		t.Fatalf("expected admin user with past end date to become oud_lid, got %+v", userStore.patches)
	}
}

func TestRoleEditorRendersSearchAndGroupTypeFilter(t *testing.T) {
	roleStore := newStubRoleStore()
	roleStore.roles = []store.Role{{ID: 1, Name: "Formulierbeheerder"}}
	roleStore.permissions[1] = []string{store.PermissionFormsManage}
	roleStore.users = []store.User{{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}}
	handler := roleTestHandler(roleStore)

	req := withChiParams(httptest.NewRequest(http.MethodGet, "/admin/rollen/1", nil), map[string]string{"roleId": "1"})
	rec := httptest.NewRecorder()
	handler.Edit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="role-group-search"`,
		`id="role-group-type-filter"`,
		"Alle types",
		"Besturen",
		"Commissies",
		`id="role-group-list"`,
		`data-group-name="bestuur 2026"`,
		`data-group-type="bestuur"`,
		`id="role-user-search"`,
		`id="role-user-list"`,
		`data-user-name="emma smit emma.smit "`,
		`src="/static/script/role-filters.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in role editor", want)
		}
	}
}
