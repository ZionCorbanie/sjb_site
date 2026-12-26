package admin

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/address"
	"sjb_site/internal/format"
	"sjb_site/internal/geocoding"
	"sjb_site/internal/handlers"
	"sjb_site/internal/hash"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	admintemplates "sjb_site/internal/templates/admin"
	"sjb_site/internal/templates/components"
	roletemplates "sjb_site/internal/templates/roles"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"

	"github.com/go-chi/chi/v5"
)

type UserHandler struct {
	userStore     store.UserStore
	roleStore     store.RoleStore
	activityStore store.ActivityStore
	passwordHash  hash.PasswordHash
	geocoder      geocoding.Geocoder
}

type UserHandlerParams struct {
	UserStore     store.UserStore
	RoleStore     store.RoleStore
	ActivityStore store.ActivityStore
	PasswordHash  hash.PasswordHash
	Geocoder      geocoding.Geocoder
}

func NewUserHandler(params UserHandlerParams) *UserHandler {
	return &UserHandler{
		userStore:     params.UserStore,
		roleStore:     params.RoleStore,
		activityStore: params.ActivityStore,
		passwordHash:  params.PasswordHash,
		geocoder:      params.Geocoder,
	}
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	handlers.RenderCardPage(w, r, "Sint Jansbrug", webalmanaktemplates.UserDirectory(false, "/admin/leden", false))
}

func (h *UserHandler) Search(w http.ResponseWriter, r *http.Request) {
	search := r.FormValue("search")
	users, err := h.userStore.SearchUsers(search)
	if err != nil {
		http.Error(w, "Error searching users", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, webalmanaktemplates.UserCards(users, "/admin/leden/"))
}

func (h *UserHandler) Edit(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	user, err := h.userStore.GetUserById(userID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	roles, err := h.roleStore.ListRoles()
	if err != nil {
		http.Error(w, "Error getting roles", http.StatusInternalServerError)
		return
	}
	rolePermissions := map[uint][]string{}
	for _, role := range *roles {
		permissions, err := h.roleStore.GetRolePermissions(role.ID)
		if err != nil {
			http.Error(w, "Error getting role permissions", http.StatusInternalServerError)
			return
		}
		rolePermissions[role.ID] = permissions
	}
	access, err := h.roleStore.GetUserRoleAccess(user.ID)
	if err != nil {
		http.Error(w, "Error getting user roles", http.StatusInternalServerError)
		return
	}
	isSelf := false
	if currentUser := middleware.GetUser(r.Context()); currentUser != nil && currentUser.ID == user.ID {
		isSelf = true
	}
	rolesView := roletemplates.NewAdminUserRolesView(*user, *roles, rolePermissions, access, isSelf)
	rolesView.Saved = r.URL.Query().Get("roles_saved") == "1"

	s := admintemplates.AdminSidebarUser(user)
	c := admintemplates.UserEditAdmin(user, rolesView)
	handlers.RenderPage(w, r, "Sint Jansbrug", components.Card(components.Sidebar(c, s)))
}

func userTypeAfterAdminToggle(user *store.User, wantAdmin bool) string {
	if wantAdmin {
		return "admin"
	}
	if user.UserType != "admin" {
		return user.UserType
	}
	if !user.EndDate.IsZero() && user.EndDate.Before(time.Now()) {
		return "oud_lid"
	}
	return "lid"
}

func sameIDSet(a []uint, b []uint) bool {
	seen := make(map[uint]bool, len(a))
	for _, id := range a {
		seen[id] = true
	}
	for _, id := range b {
		if !seen[id] {
			return false
		}
		delete(seen, id)
	}
	return len(seen) == 0
}

func (h *UserHandler) UpdateRoles(w http.ResponseWriter, r *http.Request) {
	userID, err := parseIDParam(r, "userId")
	if err != nil {
		http.Error(w, "Ongeldig lid", http.StatusBadRequest)
		return
	}
	user, err := h.userStore.GetUserById(strconv.FormatUint(uint64(userID), 10))
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return
	}
	roleIDs := parseIDList(r.Form["role_ids"])
	wantAdmin := false
	switch strings.ToLower(strings.TrimSpace(r.FormValue("is_admin"))) {
	case "1", "on", "true", "yes":
		wantAdmin = true
	}
	newUserType := userTypeAfterAdminToggle(user, wantAdmin)

	access, err := h.roleStore.GetUserRoleAccess(user.ID)
	if err != nil {
		http.Error(w, "Error getting user roles", http.StatusInternalServerError)
		return
	}
	oldRoleIDs := make([]uint, 0, len(access.DirectRoles))
	for _, grant := range access.DirectRoles {
		oldRoleIDs = append(oldRoleIDs, grant.Role.ID)
	}
	rolesChanged := !sameIDSet(oldRoleIDs, roleIDs)
	typeChanged := newUserType != user.UserType

	if rolesChanged {
		if err := h.roleStore.SetUserDirectRoles(user.ID, roleIDs); err != nil {
			http.Error(w, "Error saving user roles", http.StatusInternalServerError)
			return
		}
	}
	if typeChanged {
		if err := h.userStore.PatchUser(store.User{ID: user.ID, UserType: newUserType}); err != nil {
			http.Error(w, "Error saving admin access", http.StatusInternalServerError)
			return
		}
	}
	if rolesChanged || typeChanged {
		name := format.PersonNameOr(user.FirstName, user.LastName, user.Username)
		summary := fmt.Sprintf("Rollen van “%s” aangepast", name)
		if typeChanged {
			if newUserType == "admin" {
				summary += " (beheerder gemaakt)"
			} else {
				summary += " (beheerderstoegang account ingetrokken)"
			}
		}
		handlers.RecordActivity(h.activityStore, r, "user", "roles_updated", user.ID, summary)
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/leden/%d?roles_saved=1", user.ID), http.StatusSeeOther)
}

func (h *UserHandler) Patch(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.ParseUint(chi.URLParam(r, "userId"), 10, 64)
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(errors.New("Ongeldig lid"), ""))
		return
	}

	currentUser := middleware.GetUser(r.Context())
	if currentUser == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	if currentUser.ID != uint(userID) && !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(errors.New("Formulier kon niet worden gelezen"), ""))
		return
	}

	email := r.FormValue("email")
	phone := r.FormValue("phone")
	firstname := r.FormValue("firstname")
	lastname := r.FormValue("lastname")
	username := r.FormValue("username")

	if email == "" || phone == "" || firstname == "" || lastname == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(errors.New("Voornaam, achternaam, email en telefoon zijn verplicht"), ""))
		return
	}

	structuredAddress, addressProvided := address.FromRequest(r)
	if addressProvided {
		if err := structuredAddress.Validate(); err != nil {
			handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(err, ""))
			return
		}
	}
	legacyAddress, legacyProvided := address.FormValue(r, "address")

	password := r.FormValue("password")
	passwordConfirm := r.FormValue("password_confirm")
	hashedPassword := ""
	passwordChanged := false
	if password != "" || passwordConfirm != "" {
		if !middleware.IsAdmin(r.Context()) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if password == "" {
			handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(errors.New("Vul een nieuw wachtwoord in"), ""))
			return
		}
		if password != passwordConfirm {
			handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(errors.New("De wachtwoorden komen niet overeen"), ""))
			return
		}
		if h.passwordHash == nil {
			handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, components.StatusMessage(errors.New("Wachtwoord opslaan mislukt"), ""))
			return
		}
		hashed, err := h.passwordHash.GenerateFromPassword(password)
		if err != nil {
			handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, components.StatusMessage(errors.New("Wachtwoord opslaan mislukt"), ""))
			return
		}
		hashedPassword = hashed
		passwordChanged = true
	}

	oldUser, err := h.userStore.GetUserById(strconv.FormatUint(userID, 10))
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusNotFound, components.StatusMessage(errors.New("Lid niet gevonden"), ""))
		return
	}

	var debtorNumber *uint
	clearDebtorNumber := false
	if middleware.IsAdmin(r.Context()) {
		debtorNumber, _, err = parseDebtorNumber(r, oldUser.DebtorNumber)
		if err != nil {
			handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(err, ""))
			return
		}
		clearDebtorNumber = oldUser.DebtorNumber != nil && debtorNumber == nil
	} else {
		debtorNumber = oldUser.DebtorNumber
	}

	userPatch := store.User{
		ID:                uint(userID),
		Email:             email,
		PhoneNumber:       phone,
		FirstName:         firstname,
		LastName:          lastname,
		Username:          username,
		Password:          hashedPassword,
		DebtorNumber:      debtorNumber,
		ClearDebtorNumber: clearDebtorNumber,
	}
	switch {
	case addressProvided:
		previous := address.FromFields(oldUser.PostalCode, oldUser.Street, oldUser.HouseNumber)
		latitude, longitude := geocoding.Resolve(r.Context(), h.geocoder, previous, oldUser.Latitude, oldUser.Longitude, structuredAddress)
		userPatch.PostalCode = structuredAddress.PostalCode
		userPatch.Street = structuredAddress.Street
		userPatch.HouseNumber = structuredAddress.HouseNumber
		userPatch.Adres = structuredAddress.String()
		userPatch.Latitude = latitude
		userPatch.Longitude = longitude
		userPatch.AddressPresent = true
	case legacyProvided:
		userPatch.Adres = strings.TrimSpace(legacyAddress)
		userPatch.AddressPresent = true
	}

	newImage, uploaded, err := handlers.SaveUploadedImage(r, "image", "user", oldUser.Image)
	if err != nil {
		if errors.Is(err, handlers.ErrInvalidProfileImage) || errors.Is(err, handlers.ErrProfileImageTooLarge) {
			handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(err, ""))
			return
		}
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, components.StatusMessage(errors.New("Afbeelding opslaan mislukt"), ""))
		return
	}
	if uploaded {
		userPatch.Image = newImage
	}

	if err := h.userStore.PatchUser(userPatch); err != nil {
		message := err
		if errors.Is(err, store.ErrDebtorNumberInUse) {
			message = errors.New(debtorNumberErrorMessage(err))
		}
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(message, ""))
		return
	}

	name := format.PersonNameOr(firstname, lastname, username)
	summary := fmt.Sprintf("Lid “%s” aangepast", name)
	if passwordChanged {
		summary += " (wachtwoord gewijzigd)"
	}
	handlers.RecordActivity(h.activityStore, r, "user", "updated", uint(userID), summary)
	handlers.SendPopup(w, fmt.Sprintf("Account van %s aangepast", firstname))
	// Keep the edit page open and intact after saving instead of redirecting
	// back to the member search overview.
	w.Header().Set("HX-Reswap", "none")
	w.WriteHeader(http.StatusOK)
}

func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")

	oldUser, _ := h.userStore.GetUserById(userID)
	if oldUser != nil {
		handlers.RemoveUploadedImage(oldUser.Image, "user")
	}

	if err := h.userStore.DeleteUser(userID); err != nil {
		http.Error(w, "Error deleting user", http.StatusInternalServerError)
		return
	}

	var entityID uint
	if parsedID, err := strconv.ParseUint(userID, 10, 64); err == nil {
		entityID = uint(parsedID)
	}
	name := userID
	if oldUser != nil {
		name = format.PersonNameOr(oldUser.FirstName, oldUser.LastName, oldUser.Username)
	}
	handlers.RecordActivity(h.activityStore, r, "user", "deleted", entityID, fmt.Sprintf("Lid “%s” verwijderd", name))

	handlers.SendPopup(w, "Lid verwijderd")
	w.Header().Set("HX-Redirect", "/admin/leden/")
	w.WriteHeader(http.StatusOK)
}
