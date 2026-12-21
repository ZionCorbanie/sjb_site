package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	roletemplates "sjb_site/internal/templates/roles"
)

type RoleHandler struct {
	roleStore     store.RoleStore
	groupStore    store.GroupStore
	activityStore store.ActivityStore
}

type RoleHandlerParams struct {
	RoleStore     store.RoleStore
	GroupStore    store.GroupStore
	ActivityStore store.ActivityStore
}

func NewRoleHandler(params RoleHandlerParams) *RoleHandler {
	return &RoleHandler{
		roleStore:     params.RoleStore,
		groupStore:    params.GroupStore,
		activityStore: params.ActivityStore,
	}
}

func (h *RoleHandler) List(w http.ResponseWriter, r *http.Request) {
	roles, err := h.roleStore.ListRoles()
	if err != nil {
		http.Error(w, "Error getting roles", http.StatusInternalServerError)
		return
	}
	items := make([]roletemplates.AdminRoleListItem, 0, len(*roles))
	for _, role := range *roles {
		permissions, err := h.roleStore.GetRolePermissions(role.ID)
		if err != nil {
			http.Error(w, "Error getting role permissions", http.StatusInternalServerError)
			return
		}
		assignments, err := h.roleStore.GetRoleAssignments(role.ID)
		if err != nil {
			http.Error(w, "Error getting role assignments", http.StatusInternalServerError)
			return
		}
		items = append(items, roletemplates.AdminRoleListItem{
			Role:        role,
			Permissions: permissions,
			Users:       assignments.Users,
			Groups:      assignments.Groups,
		})
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Rollen beheren", roletemplates.AdminRoles(roletemplates.AdminRolesView{
		Roles: items,
		Saved: r.URL.Query().Get("saved") == "1",
	}))
}

func (h *RoleHandler) loadEditorData() ([]store.User, []store.Group, error) {
	users, err := h.roleStore.ListAllUsers()
	if err != nil {
		return nil, nil, err
	}
	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		return nil, nil, err
	}
	return *users, *groups, nil
}

func (h *RoleHandler) New(w http.ResponseWriter, r *http.Request) {
	users, groups, err := h.loadEditorData()
	if err != nil {
		http.Error(w, "Error loading role data", http.StatusInternalServerError)
		return
	}
	view := roletemplates.AdminRoleEditorView{
		IsNew:            true,
		Permissions:      map[string]bool{},
		SelectedUserIDs:  map[uint]bool{},
		SelectedGroupIDs: map[uint]bool{},
		AvailableUsers:   users,
		AvailableGroups:  groups,
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Nieuwe rol", roletemplates.AdminRoleEditor(view))
}

func (h *RoleHandler) Edit(w http.ResponseWriter, r *http.Request) {
	roleID, err := parseIDParam(r, "roleId")
	if err != nil {
		http.Error(w, "Ongeldige rol", http.StatusBadRequest)
		return
	}
	role, err := h.roleStore.GetRole(roleID)
	if err != nil {
		http.Error(w, "Error getting role", http.StatusInternalServerError)
		return
	}
	if role == nil {
		http.NotFound(w, r)
		return
	}
	permissions, err := h.roleStore.GetRolePermissions(role.ID)
	if err != nil {
		http.Error(w, "Error getting role permissions", http.StatusInternalServerError)
		return
	}
	assignments, err := h.roleStore.GetRoleAssignments(role.ID)
	if err != nil {
		http.Error(w, "Error getting role assignments", http.StatusInternalServerError)
		return
	}
	users, groups, err := h.loadEditorData()
	if err != nil {
		http.Error(w, "Error loading role data", http.StatusInternalServerError)
		return
	}
	permSet := map[string]bool{}
	for _, permission := range permissions {
		permSet[permission] = true
	}
	userSet := map[uint]bool{}
	for _, user := range assignments.Users {
		userSet[user.ID] = true
	}
	groupSet := map[uint]bool{}
	for _, group := range assignments.Groups {
		groupSet[group.ID] = true
	}
	view := roletemplates.AdminRoleEditorView{
		Role:             *role,
		Permissions:      permSet,
		SelectedUserIDs:  userSet,
		SelectedGroupIDs: groupSet,
		AvailableUsers:   users,
		AvailableGroups:  groups,
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Rol bewerken", roletemplates.AdminRoleEditor(view))
}

func parseIDList(values []string) []uint {
	result := make([]uint, 0, len(values))
	seen := map[uint]bool{}
	for _, value := range values {
		parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil || parsed == 0 {
			continue
		}
		id := uint(parsed)
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result
}

func parseRoleRequest(r *http.Request) (name string, description string, permissions []string, userIDs []uint, groupIDs []uint, errorMessage string) {
	if err := r.ParseForm(); err != nil {
		return "", "", nil, nil, nil, "Het formulier kon niet worden gelezen."
	}
	name = strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		return "", "", nil, nil, nil, "Vul een naam voor de rol in."
	}
	if len([]rune(name)) > 255 {
		return "", "", nil, nil, nil, "De rolnaam mag maximaal 255 tekens bevatten."
	}
	description = strings.TrimSpace(r.FormValue("description"))
	if len([]rune(description)) > 512 {
		return "", "", nil, nil, nil, "De omschrijving mag maximaal 512 tekens bevatten."
	}
	seenPermissions := map[string]bool{}
	for _, permission := range r.Form["permissions"] {
		permission = strings.TrimSpace(permission)
		if !roletemplates.AdminPermissionIsValid(permission) || seenPermissions[permission] {
			continue
		}
		seenPermissions[permission] = true
		permissions = append(permissions, permission)
	}
	return name, description, permissions, parseIDList(r.Form["user_ids"]), parseIDList(r.Form["group_ids"]), ""
}

func selectedIDMap(ids []uint) map[uint]bool {
	result := map[uint]bool{}
	for _, id := range ids {
		result[id] = true
	}
	return result
}

func selectedPermissionMap(values []string) map[string]bool {
	result := map[string]bool{}
	for _, value := range values {
		result[strings.TrimSpace(value)] = true
	}
	return result
}

func (h *RoleHandler) Create(w http.ResponseWriter, r *http.Request) {
	name, description, permissions, userIDs, groupIDs, errorMessage := parseRoleRequest(r)
	if errorMessage != "" {
		h.renderCreateError(w, r, name, description, permissions, userIDs, groupIDs, errorMessage)
		return
	}
	role := &store.Role{Name: name, Description: description}
	if err := h.roleStore.CreateRole(role, permissions); err != nil {
		h.renderCreateError(w, r, name, description, permissions, userIDs, groupIDs, "De rol kon niet worden aangemaakt. Bestaat deze rolnaam al?")
		return
	}
	if err := h.roleStore.SetRoleAssignments(role, permissions, userIDs, groupIDs); err != nil {
		http.Error(w, "Error saving role assignments", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "role", "created", role.ID, fmt.Sprintf("Rol “%s” aangemaakt", role.Name))
	http.Redirect(w, r, "/admin/rollen?saved=1", http.StatusSeeOther)
}

func (h *RoleHandler) renderCreateError(w http.ResponseWriter, r *http.Request, name, description string, permissions []string, userIDs, groupIDs []uint, errorMessage string) {
	users, groups, err := h.loadEditorData()
	if err != nil {
		http.Error(w, "Error loading role data", http.StatusInternalServerError)
		return
	}
	view := roletemplates.AdminRoleEditorView{
		Role:             store.Role{Name: name, Description: description},
		IsNew:            true,
		Permissions:      selectedPermissionMap(permissions),
		SelectedUserIDs:  selectedIDMap(userIDs),
		SelectedGroupIDs: selectedIDMap(groupIDs),
		AvailableUsers:   users,
		AvailableGroups:  groups,
		ErrorMessage:     errorMessage,
	}
	handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Nieuwe rol", roletemplates.AdminRoleEditor(view))
}

func (h *RoleHandler) Update(w http.ResponseWriter, r *http.Request) {
	roleID, err := parseIDParam(r, "roleId")
	if err != nil {
		http.Error(w, "Ongeldige rol", http.StatusBadRequest)
		return
	}
	role, err := h.roleStore.GetRole(roleID)
	if err != nil {
		http.Error(w, "Error getting role", http.StatusInternalServerError)
		return
	}
	if role == nil {
		http.NotFound(w, r)
		return
	}
	name, description, permissions, userIDs, groupIDs, errorMessage := parseRoleRequest(r)
	if errorMessage != "" {
		h.renderUpdateError(w, r, *role, name, description, permissions, userIDs, groupIDs, errorMessage)
		return
	}
	role.Name = name
	role.Description = description
	if err := h.roleStore.SetRoleAssignments(role, permissions, userIDs, groupIDs); err != nil {
		h.renderUpdateError(w, r, *role, name, description, permissions, userIDs, groupIDs, "De rol kon niet worden opgeslagen. Bestaat deze rolnaam al?")
		return
	}
	handlers.RecordActivity(h.activityStore, r, "role", "updated", role.ID, fmt.Sprintf("Rol “%s” aangepast", role.Name))
	http.Redirect(w, r, "/admin/rollen?saved=1", http.StatusSeeOther)
}

func (h *RoleHandler) renderUpdateError(w http.ResponseWriter, r *http.Request, role store.Role, name, description string, permissions []string, userIDs, groupIDs []uint, errorMessage string) {
	users, groups, err := h.loadEditorData()
	if err != nil {
		http.Error(w, "Error loading role data", http.StatusInternalServerError)
		return
	}
	role.Name = name
	role.Description = description
	view := roletemplates.AdminRoleEditorView{
		Role:             role,
		Permissions:      selectedPermissionMap(permissions),
		SelectedUserIDs:  selectedIDMap(userIDs),
		SelectedGroupIDs: selectedIDMap(groupIDs),
		AvailableUsers:   users,
		AvailableGroups:  groups,
		ErrorMessage:     errorMessage,
	}
	handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Rol bewerken", roletemplates.AdminRoleEditor(view))
}

func (h *RoleHandler) Delete(w http.ResponseWriter, r *http.Request) {
	roleID, err := parseIDParam(r, "roleId")
	if err != nil {
		http.Error(w, "Ongeldige rol", http.StatusBadRequest)
		return
	}
	role, err := h.roleStore.GetRole(roleID)
	if err != nil {
		http.Error(w, "Error getting role", http.StatusInternalServerError)
		return
	}
	if role == nil {
		http.NotFound(w, r)
		return
	}
	if err := h.roleStore.DeleteRole(roleID); err != nil {
		http.Error(w, "Error deleting role", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "role", "deleted", role.ID, fmt.Sprintf("Rol “%s” verwijderd", role.Name))
	http.Redirect(w, r, "/admin/rollen", http.StatusSeeOther)
}
