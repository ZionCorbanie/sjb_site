package admin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"sjb_site/internal/store"
)

type stubRoleStore struct {
	roles           []store.Role
	permissions     map[uint][]string
	assignments     map[uint]*store.RoleAssignments
	userAccess      map[uint]*store.UserRoleAccess
	users           []store.User
	nextID          uint
	lastPerms       []string
	lastUserIDs     []uint
	lastGroupID     []uint
	lastDirectUser  uint
	lastDirectRoles []uint
}

func newStubRoleStore() *stubRoleStore {
	return &stubRoleStore{
		permissions: map[uint][]string{},
		assignments: map[uint]*store.RoleAssignments{},
		userAccess:  map[uint]*store.UserRoleAccess{},
		nextID:      1,
	}
}

func (s *stubRoleStore) GetUserPermissions(userID uint) ([]string, error) {
	return nil, nil
}

func (s *stubRoleStore) GetUserRoleAccess(userID uint) (*store.UserRoleAccess, error) {
	if access, ok := s.userAccess[userID]; ok {
		return access, nil
	}
	return &store.UserRoleAccess{DirectRoles: []store.RoleGrant{}, GroupRoles: []store.GroupRoleGrant{}}, nil
}

func (s *stubRoleStore) SetUserDirectRoles(userID uint, roleIDs []uint) error {
	s.lastDirectUser = userID
	s.lastDirectRoles = append([]uint(nil), roleIDs...)
	return nil
}

func (s *stubRoleStore) ListRoles() (*[]store.Role, error) {
	result := append([]store.Role(nil), s.roles...)
	return &result, nil
}

func (s *stubRoleStore) ListAllUsers() (*[]store.User, error) {
	result := append([]store.User(nil), s.users...)
	return &result, nil
}

func (s *stubRoleStore) GetRole(id uint) (*store.Role, error) {
	for _, role := range s.roles {
		if role.ID == id {
			copied := role
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *stubRoleStore) GetRolePermissions(roleID uint) ([]string, error) {
	return append([]string(nil), s.permissions[roleID]...), nil
}

func (s *stubRoleStore) CreateRole(role *store.Role, permissions []string) error {
	for _, existing := range s.roles {
		if existing.Name == role.Name {
			return errors.New("duplicate")
		}
	}
	role.ID = s.nextID
	s.nextID++
	s.roles = append(s.roles, *role)
	s.permissions[role.ID] = append([]string(nil), permissions...)
	s.assignments[role.ID] = &store.RoleAssignments{Users: []store.User{}, Groups: []store.Group{}}
	return nil
}

func (s *stubRoleStore) UpdateRole(role *store.Role, permissions []string) error {
	for i := range s.roles {
		if s.roles[i].ID == role.ID {
			s.roles[i] = *role
			s.permissions[role.ID] = append([]string(nil), permissions...)
			return nil
		}
	}
	return errors.New("not found")
}

func (s *stubRoleStore) DeleteRole(id uint) error {
	kept := []store.Role{}
	for _, role := range s.roles {
		if role.ID != id {
			kept = append(kept, role)
		}
	}
	s.roles = kept
	delete(s.permissions, id)
	delete(s.assignments, id)
	return nil
}

func (s *stubRoleStore) GetRoleAssignments(roleID uint) (*store.RoleAssignments, error) {
	if assignments, ok := s.assignments[roleID]; ok {
		return assignments, nil
	}
	return &store.RoleAssignments{Users: []store.User{}, Groups: []store.Group{}}, nil
}

func (s *stubRoleStore) SetRoleAssignments(role *store.Role, permissions []string, userIDs []uint, groupIDs []uint) error {
	s.lastPerms = append([]string(nil), permissions...)
	s.lastUserIDs = append([]uint(nil), userIDs...)
	s.lastGroupID = append([]uint(nil), groupIDs...)
	for i := range s.roles {
		if s.roles[i].ID == role.ID {
			s.roles[i] = *role
		}
	}
	s.permissions[role.ID] = append([]string(nil), permissions...)
	assignments := &store.RoleAssignments{Users: []store.User{}, Groups: []store.Group{}}
	for _, id := range userIDs {
		for _, user := range s.users {
			if user.ID == id {
				assignments.Users = append(assignments.Users, user)
			}
		}
	}
	for _, id := range groupIDs {
		assignments.Groups = append(assignments.Groups, store.Group{ID: id, Name: "Groep " + strconv.FormatUint(uint64(id), 10)})
	}
	s.assignments[role.ID] = assignments
	return nil
}

func roleTestHandler(roleStore *stubRoleStore) *RoleHandler {
	groupStore := &stubAdminGroupStore{groups: []store.Group{
		{ID: 5, Name: "Bestuur 2026", GroupType: "bestuur"},
	}}
	return NewRoleHandler(RoleHandlerParams{
		RoleStore:     roleStore,
		GroupStore:    groupStore,
		ActivityStore: &stubAdminActivityStore{},
	})
}

func TestRoleHandlerCreateAndList(t *testing.T) {
	roleStore := newStubRoleStore()
	roleStore.users = []store.User{{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}}
	handler := roleTestHandler(roleStore)

	form := url.Values{
		"name":        {"Formulierbeheerder"},
		"description": {"Mag formulieren beheren"},
		"permissions": {store.PermissionFormsManage},
		"group_ids":   {"5"},
		"user_ids":    {"7"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/rollen", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Create(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(roleStore.roles) != 1 || roleStore.roles[0].Name != "Formulierbeheerder" {
		t.Fatalf("unexpected roles: %+v", roleStore.roles)
	}
	if len(roleStore.lastPerms) != 1 || roleStore.lastPerms[0] != store.PermissionFormsManage {
		t.Fatalf("unexpected permissions saved: %+v", roleStore.lastPerms)
	}
	if len(roleStore.lastGroupID) != 1 || roleStore.lastGroupID[0] != 5 || len(roleStore.lastUserIDs) != 1 || roleStore.lastUserIDs[0] != 7 {
		t.Fatalf("unexpected assignments saved: groups=%+v users=%+v", roleStore.lastGroupID, roleStore.lastUserIDs)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/admin/rollen?saved=1", nil)
	listReq = withAdminGroupUser(listReq, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	listRec := httptest.NewRecorder()
	handler.List(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected list 200, got %d: %s", listRec.Code, listRec.Body.String())
	}
	body := listRec.Body.String()
	for _, want := range []string{"Formulierbeheerder", "Formulieren beheren", "Groep 5", "Emma Smit", "Rol opgeslagen"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in roles list", want)
		}
	}
}

func TestRoleHandlerValidationAndEditDelete(t *testing.T) {
	roleStore := newStubRoleStore()
	roleStore.roles = []store.Role{{ID: 3, Name: "Oud", Description: "Oud"}}
	roleStore.permissions[3] = []string{store.PermissionFormsManage}
	handler := roleTestHandler(roleStore)

	badReq := httptest.NewRequest(http.MethodPost, "/admin/rollen/3", strings.NewReader("name=&permissions=onbekend"))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badReq = withChiParams(badReq, map[string]string{"roleId": "3"})
	badReq = withAdminGroupUser(badReq, &store.User{ID: 4})
	badRec := httptest.NewRecorder()
	handler.Update(badRec, badReq)
	if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "Vul een naam voor de rol in.") {
		t.Fatalf("expected validation error, got %d: %s", badRec.Code, badRec.Body.String())
	}

	editReq := httptest.NewRequest(http.MethodGet, "/admin/rollen/3", nil)
	editReq = withChiParams(editReq, map[string]string{"roleId": "3"})
	editReq = withAdminGroupUser(editReq, &store.User{ID: 4})
	editRec := httptest.NewRecorder()
	handler.Edit(editRec, editReq)
	if editRec.Code != http.StatusOK || !strings.Contains(editRec.Body.String(), "Rol opslaan") {
		t.Fatalf("expected edit page, got %d: %s", editRec.Code, editRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodPost, "/admin/rollen/3/delete", nil)
	deleteReq = withChiParams(deleteReq, map[string]string{"roleId": "3"})
	deleteReq = withAdminGroupUser(deleteReq, &store.User{ID: 4})
	deleteRec := httptest.NewRecorder()
	handler.Delete(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusSeeOther || len(roleStore.roles) != 0 {
		t.Fatalf("expected delete redirect, got %d roles=%+v", deleteRec.Code, roleStore.roles)
	}
}
