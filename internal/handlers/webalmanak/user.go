package webalmanak

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/address"
	"sjb_site/internal/geocoding"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"

	"github.com/go-chi/chi/v5"
)

const sidebarMemberLimit = 6

type randomMemberStore interface {
	GetRandomMembers(limit int) ([]store.User, error)
}

type UserHandler struct {
	userStore      store.UserStore
	groupUserStore store.GroupUserStore
	activityStore  store.ActivityStore
	geocoder       geocoding.Geocoder
}

type UserHandlerParams struct {
	UserStore      store.UserStore
	GroupUserStore store.GroupUserStore
	ActivityStore  store.ActivityStore
	Geocoder       geocoding.Geocoder
}

func NewUserHandler(params UserHandlerParams) *UserHandler {
	return &UserHandler{
		userStore:      params.UserStore,
		groupUserStore: params.GroupUserStore,
		activityStore:  params.ActivityStore,
		geocoder:       params.Geocoder,
	}
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	cohort, err := h.userStore.GetUsersByJaarlaag(0)
	if err != nil {
		http.Error(w, "Error getting users", http.StatusInternalServerError)
		return
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug", webalmanaktemplates.MemberDirectory(cohort))
}

// Search returns the members matching the search query. An empty query
// restores the grouped-by-cohort overview.
func (h *UserHandler) Search(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.FormValue("search"))
	compact := strings.TrimSpace(r.FormValue("compact")) == "1"
	if search == "" {
		if compact {
			members, err := h.sidebarMembers()
			if err != nil {
				http.Error(w, "Error getting users", http.StatusInternalServerError)
				return
			}
			handlers.RenderTemplate(w, r, webalmanaktemplates.CompactMemberList(members))
			return
		}
		cohort, err := h.userStore.GetUsersByJaarlaag(0)
		if err != nil {
			http.Error(w, "Error getting users", http.StatusInternalServerError)
			return
		}
		handlers.RenderTemplate(w, r, webalmanaktemplates.DirectoryCohortList(cohort))
		return
	}

	entries, err := h.userStore.SearchDirectory(search)
	if err != nil {
		http.Error(w, "Error searching users", http.StatusInternalServerError)
		return
	}
	if compact {
		handlers.RenderTemplate(w, r, webalmanaktemplates.CompactSearchResults(entries, search))
		return
	}

	handlers.RenderTemplate(w, r, webalmanaktemplates.DirectorySearchResults(entries, search))
}

// Jaarlaag returns one cohort row for the infinite-scroll overview.
func (h *UserHandler) Jaarlaag(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(chi.URLParam(r, "jaarlaag"))
	if err != nil || index < 0 {
		http.Error(w, "Invalid jaarlaag", http.StatusBadRequest)
		return
	}

	cohort, err := h.userStore.GetUsersByJaarlaag(index)
	if err != nil {
		http.Error(w, "Error getting users", http.StatusInternalServerError)
		return
	}
	if cohort == nil || len(cohort.Users) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}

	handlers.RenderTemplate(w, r, webalmanaktemplates.DirectoryCohortRow(cohort, index+1))
}

func (h *UserHandler) sidebarMembers() ([]store.User, error) {
	if provider, ok := h.userStore.(randomMemberStore); ok {
		return provider.GetRandomMembers(sidebarMemberLimit)
	}
	cohort, err := h.userStore.GetUsersByJaarlaag(0)
	if err != nil || cohort == nil {
		return nil, err
	}
	return cohort.Users, nil
}

func (h *UserHandler) Show(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	user, err := h.userStore.GetUserById(userID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	groups, err := h.groupUserStore.GetGroupUserByUser(userID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}
	if groups != nil {
		visible := make([]store.GroupUser, 0, len(*groups))
		for _, membership := range *groups {
			if membership.Group.IsPubliclyVisible() {
				visible = append(visible, membership)
			}
		}
		groups = &visible
	}

	members, err := h.sidebarMembers()
	if err != nil {
		http.Error(w, "Error getting users", http.StatusInternalServerError)
		return
	}

	handlers.RenderPage(w, r, "Sint Jansbrug", components.Sidebar(
		components.Card(webalmanaktemplates.User(user, groups)),
		components.Card(webalmanaktemplates.SidebarUserWithMembers(members)),
	))
}

func (h *UserHandler) Edit(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userId")
	user, err := h.userStore.GetUserById(userID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug", webalmanaktemplates.UserEdit(user))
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

	if email == "" || phone == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(errors.New("Email en telefoon zijn verplicht"), ""))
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

	oldUser, err := h.userStore.GetUserById(chi.URLParam(r, "userId"))
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusNotFound, components.StatusMessage(errors.New("Lid niet gevonden"), ""))
		return
	}

	userPatch := store.User{
		ID:           uint(userID),
		Email:        email,
		PhoneNumber:  phone,
		DebtorNumber: oldUser.DebtorNumber,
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
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.StatusMessage(err, ""))
		return
	}

	if middleware.IsAdmin(r.Context()) {
		name := strings.TrimSpace(oldUser.FirstName + " " + oldUser.LastName)
		if name == "" {
			name = oldUser.Username
		}
		handlers.RecordActivity(h.activityStore, r, "user", "updated", uint(userID), fmt.Sprintf("Lid “%s” aangepast", name))
	}

	handlers.SendPopup(w, "Profiel aangepast")
	w.Header().Set("HX-Redirect", fmt.Sprintf("/webalmanak/leden/%d", userID))
	w.WriteHeader(http.StatusOK)
}
