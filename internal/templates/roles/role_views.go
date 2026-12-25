package roles

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

type AdminPermissionOption struct {
	Value       string
	Label       string
	Description string
}

func AdminPermissionOptions() []AdminPermissionOption {
	return []AdminPermissionOption{
		{
			Value:       store.PermissionAdminAccess,
			Label:       "Beheerderstoegang",
			Description: "Volledige toegang tot alle beheerpagina's en adminfuncties.",
		},
		{
			Value:       store.PermissionFormsManage,
			Label:       "Formulieren beheren",
			Description: "Formulieren aanmaken, aanpassen, reacties bekijken en CSV-bestanden exporteren.",
		},
		{
			Value:       store.PermissionMediaAlbumsManage,
			Label:       "Media-albums beheren",
			Description: "Media-albums aanmaken, aanpassen en verwijderen.",
		},
		{
			Value:       store.PermissionMediaBromtolsManage,
			Label:       "Bromtols beheren",
			Description: "De Bromtol-uitgaven uploaden, aanpassen en verwijderen.",
		},
	}
}

func AdminPermissionIsValid(value string) bool {
	for _, option := range AdminPermissionOptions() {
		if option.Value == value {
			return true
		}
	}
	return false
}

type AdminRoleListItem struct {
	Role        store.Role
	Permissions []string
	Users       []store.User
	Groups      []store.Group
}

type AdminRolesView struct {
	Roles []AdminRoleListItem
	Saved bool
}

type AdminRoleEditorView struct {
	Role             store.Role
	IsNew            bool
	Permissions      map[string]bool
	SelectedUserIDs  map[uint]bool
	SelectedGroupIDs map[uint]bool
	AvailableUsers   []store.User
	AvailableGroups  []store.Group
	ErrorMessage     string
}

type AdminRoleOptionView struct {
	Role        store.Role
	Permissions []string
}

type AdminUserGroupRoleItemView struct {
	Role        store.Role
	Permissions []string
}

type AdminUserGroupRolesView struct {
	Group store.Group
	Roles []AdminUserGroupRoleItemView
}

type AdminUserPermissionView struct {
	Value   string
	Label   string
	Granted bool
	Sources []string
}

type AdminUserRolesView struct {
	User            store.User
	AccountAdmin    bool
	EffectiveAdmin  bool
	AvailableRoles  []AdminRoleOptionView
	SelectedRoleIDs map[uint]bool
	GroupRoles      []AdminUserGroupRolesView
	Permissions     []AdminUserPermissionView
	IsSelf          bool
	Saved           bool
	ErrorMessage    string
}

func rolePermissionLabel(value string) string {
	for _, option := range AdminPermissionOptions() {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

func rolePermissionLabels(permissions []string) string {
	if len(permissions) == 0 {
		return "Geen rechten"
	}
	labels := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		labels = append(labels, rolePermissionLabel(permission))
	}
	return strings.Join(labels, ", ")
}

func roleUserLabel(user store.User) string {
	name := format.PersonName(user.FirstName, user.LastName)
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = "Lid #" + strconv.FormatUint(uint64(user.ID), 10)
	}
	if user.Username != "" {
		return name + " (" + user.Username + ")"
	}
	return name
}

func roleUserSearchText(user store.User) string {
	return strings.ToLower(strings.Join([]string{
		user.FirstName,
		user.LastName,
		user.Username,
		user.Email,
	}, " "))
}

func roleGroupSearchText(group store.Group) string {
	return strings.ToLower(strings.TrimSpace(group.Name))
}

func NewAdminUserRolesView(user store.User, roles []store.Role, rolePermissions map[uint][]string, access *store.UserRoleAccess, isSelf bool) AdminUserRolesView {
	if access == nil {
		access = &store.UserRoleAccess{}
	}
	view := AdminUserRolesView{
		User:            user,
		AccountAdmin:    user.UserType == "admin",
		SelectedRoleIDs: map[uint]bool{},
		IsSelf:          isSelf,
	}

	sortedRoles := append([]store.Role(nil), roles...)
	sort.SliceStable(sortedRoles, func(i, j int) bool {
		return strings.ToLower(sortedRoles[i].Name) < strings.ToLower(sortedRoles[j].Name)
	})
	for _, role := range sortedRoles {
		view.AvailableRoles = append(view.AvailableRoles, AdminRoleOptionView{
			Role:        role,
			Permissions: rolePermissions[role.ID],
		})
	}
	for _, grant := range access.DirectRoles {
		view.SelectedRoleIDs[grant.Role.ID] = true
	}

	for _, grant := range access.GroupRoles {
		item := AdminUserGroupRoleItemView{
			Role:        grant.Role,
			Permissions: grant.Permissions,
		}
		if len(view.GroupRoles) > 0 && view.GroupRoles[len(view.GroupRoles)-1].Group.ID == grant.Group.ID {
			view.GroupRoles[len(view.GroupRoles)-1].Roles = append(view.GroupRoles[len(view.GroupRoles)-1].Roles, item)
			continue
		}
		view.GroupRoles = append(view.GroupRoles, AdminUserGroupRolesView{
			Group: grant.Group,
			Roles: []AdminUserGroupRoleItemView{item},
		})
	}

	permissionOrder := []string{}
	orderedSet := map[string]bool{}
	addPermissionOrder := func(value string) {
		if value == "" || orderedSet[value] {
			return
		}
		orderedSet[value] = true
		permissionOrder = append(permissionOrder, value)
	}
	for _, option := range AdminPermissionOptions() {
		addPermissionOrder(option.Value)
	}

	sourcesByPermission := map[string][]string{}
	addSource := func(permission string, source string) {
		for _, existing := range sourcesByPermission[permission] {
			if existing == source {
				return
			}
		}
		sourcesByPermission[permission] = append(sourcesByPermission[permission], source)
	}

	if view.AccountAdmin {
		for _, option := range AdminPermissionOptions() {
			addSource(option.Value, "Account: beheerder (volledige toegang)")
		}
	}
	for _, grant := range access.DirectRoles {
		for _, permission := range grant.Permissions {
			addPermissionOrder(permission)
			addSource(permission, fmt.Sprintf("Direct via rol “%s”", grant.Role.Name))
		}
	}
	for _, grant := range access.GroupRoles {
		for _, permission := range grant.Permissions {
			addPermissionOrder(permission)
			addSource(permission, fmt.Sprintf("Via groep “%s” (rol “%s”)", grant.Group.Name, grant.Role.Name))
		}
	}

	for _, permission := range permissionOrder {
		sources := sourcesByPermission[permission]
		view.Permissions = append(view.Permissions, AdminUserPermissionView{
			Value:   permission,
			Label:   rolePermissionLabel(permission),
			Granted: len(sources) > 0,
			Sources: sources,
		})
		if permission == store.PermissionAdminAccess && len(sources) > 0 {
			view.EffectiveAdmin = true
		}
	}
	if view.AccountAdmin {
		view.EffectiveAdmin = true
	}
	return view
}
