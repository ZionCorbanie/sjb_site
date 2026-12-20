package templates

import "sjb_site/internal/store"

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

func rolePermissionLabel(value string) string {
	for _, option := range AdminPermissionOptions() {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

func roleUserLabel(user store.User) string {
	name := userFullName(user.FirstName, user.LastName)
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = "Lid #" + uintString(user.ID)
	}
	if user.Username != "" {
		return name + " (" + user.Username + ")"
	}
	return name
}

func uintString(value uint) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}
