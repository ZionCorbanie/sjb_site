package webalmanak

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
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"
	hometemplates "sjb_site/internal/templates/home"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"
)

type GroupHandler struct {
	GroupStore     store.GroupStore
	GroupUserStore store.GroupUserStore
	UserStore      store.UserStore
	ActivityStore  store.ActivityStore
	Geocoder       geocoding.Geocoder
}

type GroupHandlerParams struct {
	GroupStore     store.GroupStore
	GroupUserStore store.GroupUserStore
	UserStore      store.UserStore
	ActivityStore  store.ActivityStore
	Geocoder       geocoding.Geocoder
}

func NewGroupHandler(params GroupHandlerParams) *GroupHandler {
	return &GroupHandler{
		GroupStore:     params.GroupStore,
		GroupUserStore: params.GroupUserStore,
		UserStore:      params.UserStore,
		ActivityStore:  params.ActivityStore,
		Geocoder:       params.Geocoder,
	}
}

type GroupDetails struct {
	Name            string
	Prefix          string
	Email           string
	Website         string
	Description     string
	StartDate       time.Time
	EndDate         time.Time
	Address         address.Address
	AddressProvided bool
}

type GroupEditableDetails struct {
	Email           string
	Website         string
	Description     string
	Address         address.Address
	AddressProvided bool
}

func parseGroupEditableDetails(r *http.Request) (GroupEditableDetails, error) {
	email := strings.TrimSpace(r.FormValue("email"))
	if len([]rune(email)) > 255 {
		return GroupEditableDetails{}, errors.New("Het e-mailadres mag maximaal 255 tekens bevatten.")
	}

	website := strings.TrimSpace(r.FormValue("website"))
	if len([]rune(website)) > 255 {
		return GroupEditableDetails{}, errors.New("De website mag maximaal 255 tekens bevatten.")
	}

	description := strings.TrimSpace(r.FormValue("description"))
	if len([]rune(description)) > 2048 {
		return GroupEditableDetails{}, errors.New("De beschrijving mag maximaal 2048 tekens bevatten.")
	}

	structuredAddress, addressProvided := address.FromRequest(r)
	if addressProvided {
		if err := structuredAddress.Validate(); err != nil {
			return GroupEditableDetails{}, err
		}
	}

	return GroupEditableDetails{
		Email:           email,
		Website:         website,
		Description:     description,
		Address:         structuredAddress,
		AddressProvided: addressProvided,
	}, nil
}

// ParseGroupEditableDetails parses the fields that group chairs are allowed to
// edit: description, e-mail and website.
func ParseGroupEditableDetails(r *http.Request) (GroupEditableDetails, error) {
	return parseGroupEditableDetails(r)
}

func ParseGroupDetails(r *http.Request) (GroupDetails, error) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		return GroupDetails{}, errors.New("Vul een naam voor de groep in.")
	}
	if len([]rune(name)) > 255 {
		return GroupDetails{}, errors.New("De naam mag maximaal 255 tekens bevatten.")
	}

	prefix := strings.TrimSpace(r.FormValue("prefix"))
	if len([]rune(prefix)) > 20 {
		return GroupDetails{}, errors.New("De prefix mag maximaal 20 tekens bevatten.")
	}

	editable, err := parseGroupEditableDetails(r)
	if err != nil {
		return GroupDetails{}, err
	}

	startDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(r.FormValue("start_date")), time.Local)
	if err != nil {
		return GroupDetails{}, errors.New("Kies een geldige startdatum.")
	}

	endDate := time.Time{}
	if endRaw := strings.TrimSpace(r.FormValue("end_date")); endRaw != "" {
		parsed, err := time.ParseInLocation("2006-01-02", endRaw, time.Local)
		if err != nil {
			return GroupDetails{}, errors.New("Kies een geldige einddatum.")
		}
		if parsed.Before(startDate) {
			return GroupDetails{}, errors.New("De einddatum mag niet voor de startdatum liggen.")
		}
		endDate = parsed
	}

	return GroupDetails{
		Name:            name,
		Prefix:          prefix,
		Email:           editable.Email,
		Website:         editable.Website,
		Description:     editable.Description,
		StartDate:       startDate,
		EndDate:         endDate,
		Address:         editable.Address,
		AddressProvided: editable.AddressProvided,
	}, nil
}

func (h *GroupHandler) Show(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	group, err := h.GroupStore.GetGroup(groupID)
	if err != nil || !group.IsPubliclyVisible() {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	users, err := h.GroupUserStore.GetGroupUserByGroup(groupID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	user := middleware.GetUser(r.Context())
	isVoorzitter := false
	if user != nil {
		chair, chairErr := h.GroupUserStore.IsGroupChair(group.ID, user.ID)
		if chairErr == nil {
			isVoorzitter = chair
		}
	}

	groups, title, err := h.GroupStore.GetSimilarGroups(group)
	if err == nil && groups != nil {
		visible := store.FilterPublicGroups(*groups)
		groups = &visible
	}
	var s templ.Component
	if err != nil || groups == nil || len(*groups) == 0 {
		s = hometemplates.DefaultSidebar()
	} else {
		s = webalmanaktemplates.SidebarGroup(groups, title)
	}

	bannerTitle := format.GroupName(group)
	c := webalmanaktemplates.Group(group, users, isVoorzitter)
	handlers.RenderTemplate(w, r, templates.BannerLayout(
		components.Sidebar(components.Card(c), components.Card(s)),
		group.Image,
		bannerTitle,
	))
}

func (h *GroupHandler) List(w http.ResponseWriter, r *http.Request) {
	groupType := chi.URLParam(r, "groupType")

	groups, err := h.GroupStore.GetGroupsByType(groupType)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}
	if groups != nil {
		visible := store.FilterPublicGroups(*groups)
		groups = &visible
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug", webalmanaktemplates.Groups(groups))
}

func (h *GroupHandler) canEditGroup(r *http.Request, group *store.Group) (bool, error) {
	if middleware.IsAdmin(r.Context()) {
		return true, nil
	}
	user := middleware.GetUser(r.Context())
	if user == nil {
		return false, nil
	}
	return h.GroupUserStore.IsGroupChair(group.ID, user.ID)
}

func (h *GroupHandler) loadEditableGroup(w http.ResponseWriter, r *http.Request) (*store.Group, bool) {
	groupID, err := strconv.ParseUint(chi.URLParam(r, "groupId"), 10, 64)
	if err != nil || groupID == 0 {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return nil, false
	}

	group, err := h.GroupStore.GetGroup(strconv.FormatUint(groupID, 10))
	if err != nil || !group.IsPubliclyVisible() {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return nil, false
	}

	allowed, err := h.canEditGroup(r, group)
	if err != nil {
		http.Error(w, "Error checking group permissions", http.StatusInternalServerError)
		return nil, false
	}
	if !allowed {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return nil, false
	}
	return group, true
}

func groupMemberList(groupUserStore store.GroupUserStore, groupID uint) ([]store.GroupUser, error) {
	members, err := groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		return nil, err
	}
	memberList := []store.GroupUser{}
	if members != nil {
		memberList = append(memberList, (*members)...)
	}
	return memberList, nil
}

func renderGroupEditError(w http.ResponseWriter, r *http.Request, message string) {
	handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.AdminFormError("group-edit-error", message))
}

func renderGroupMemberError(w http.ResponseWriter, r *http.Request, message string) {
	handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, components.AdminFormError("group-members-error", message))
}

func (h *GroupHandler) Edit(w http.ResponseWriter, r *http.Request) {
	group, ok := h.loadEditableGroup(w, r)
	if !ok {
		return
	}

	members, err := groupMemberList(h.GroupUserStore, group.ID)
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	handlers.RenderCardPage(w, r, fmt.Sprintf("%s bewerken - Sint Jansbrug", group.Name), webalmanaktemplates.GroupEdit(group, members))
}

func (h *GroupHandler) Update(w http.ResponseWriter, r *http.Request) {
	group, ok := h.loadEditableGroup(w, r)
	if !ok {
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		renderGroupEditError(w, r, "Het formulier kon niet worden gelezen.")
		return
	}

	details, err := ParseGroupEditableDetails(r)
	if err != nil {
		renderGroupEditError(w, r, err.Error())
		return
	}

	parent, err := h.GroupStore.GetParentGroup(group.ID)
	if err != nil {
		http.Error(w, "Error getting parent group", http.StatusInternalServerError)
		return
	}
	parentID := uint(0)
	if parent != nil {
		parentID = parent.ID
	}

	image := group.Image
	if image == "" {
		image = "/static/img/placeholder-group.png"
	}
	newImage, uploaded, err := handlers.SaveUploadedImage(r, "image", "group", image)
	if err != nil {
		http.Error(w, "Unable to save image", http.StatusInternalServerError)
		return
	}
	if uploaded {
		image = newImage
	}

	updated := &store.Group{
		ID:           group.ID,
		Name:         group.Name,
		Prefix:       group.Prefix,
		Email:        details.Email,
		Website:      details.Website,
		GroupType:    group.GroupType,
		Hidden:       group.Hidden,
		StartDate:    group.StartDate,
		EndDate:      group.EndDate,
		Description:  details.Description,
		Image:        image,
		DebtorNumber: group.DebtorNumber,
	}
	if group.GroupType == "huis" {
		existingHouse := group.House
		if existingHouse == nil {
			existingHouse = &store.House{}
		}
		nextAddress := address.FromFields(existingHouse.PostalCode, existingHouse.Street, existingHouse.HouseNumber)
		if details.AddressProvided {
			nextAddress = details.Address
		}
		previousAddress := address.FromFields(existingHouse.PostalCode, existingHouse.Street, existingHouse.HouseNumber)
		latitude, longitude := geocoding.Resolve(r.Context(), h.Geocoder, previousAddress, existingHouse.Latitude, existingHouse.Longitude, nextAddress)
		updated.House = &store.House{
			GroupID:         group.ID,
			AmbassadorHouse: existingHouse.AmbassadorHouse,
			PostalCode:      nextAddress.PostalCode,
			Street:          nextAddress.Street,
			HouseNumber:     nextAddress.HouseNumber,
			Latitude:        latitude,
			Longitude:       longitude,
		}
	}
	if err := h.GroupStore.SaveGroup(updated, parentID); err != nil {
		http.Error(w, "Error updating group", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.ActivityStore, r, "group", "updated", updated.ID, fmt.Sprintf("Groep “%s” aangepast", updated.Name))
	handlers.SendPopup(w, "Groep aangepast")
	w.Header().Set("HX-Redirect", fmt.Sprintf("/webalmanak/groep/%d", updated.ID))
	w.WriteHeader(http.StatusOK)
}

func groupMemberName(member store.GroupUser) string {
	name := format.PersonNameOr(member.User.FirstName, member.User.LastName, member.User.Username)
	if name == "" {
		return fmt.Sprintf("Lid #%d", member.UserID)
	}
	return name
}

func (h *GroupHandler) SearchUsers(w http.ResponseWriter, r *http.Request) {
	group, ok := h.loadEditableGroup(w, r)
	if !ok {
		return
	}

	basePath := fmt.Sprintf("/webalmanak/groep/%d", group.ID)
	query := strings.TrimSpace(r.FormValue("q"))
	if query == "" {
		handlers.RenderTemplate(w, r, webalmanaktemplates.GroupMemberUserResults(nil, basePath, ""))
		return
	}
	if h.UserStore == nil {
		http.Error(w, "Error searching users", http.StatusInternalServerError)
		return
	}

	members, err := groupMemberList(h.GroupUserStore, group.ID)
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}
	existing := make(map[uint]bool, len(members))
	for _, member := range members {
		existing[member.UserID] = true
	}

	users, err := h.UserStore.SearchUsers(query)
	if err != nil {
		http.Error(w, "Error searching users", http.StatusInternalServerError)
		return
	}

	matches := make([]store.User, 0, 10)
	if users != nil {
		for _, user := range *users {
			if existing[user.ID] {
				continue
			}
			matches = append(matches, user)
			if len(matches) == 10 {
				break
			}
		}
	}

	handlers.RenderTemplate(w, r, webalmanaktemplates.GroupMemberUserResults(matches, basePath, query))
}

func (h *GroupHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	group, ok := h.loadEditableGroup(w, r)
	if !ok {
		return
	}

	if err := r.ParseForm(); err != nil {
		renderGroupMemberError(w, r, "Het formulier kon niet worden gelezen.")
		return
	}

	userID, err := strconv.ParseUint(strings.TrimSpace(r.FormValue("user_id")), 10, 64)
	if err != nil || userID == 0 {
		renderGroupMemberError(w, r, "Kies een geldig lid.")
		return
	}
	if h.UserStore == nil {
		http.Error(w, "Error adding group member", http.StatusInternalServerError)
		return
	}

	user, err := h.UserStore.GetUserById(strconv.FormatUint(userID, 10))
	if err != nil {
		renderGroupMemberError(w, r, "Lid niet gevonden.")
		return
	}

	if existing, err := h.GroupUserStore.GetGroupUser(group.ID, uint(userID)); err == nil && existing != nil {
		renderGroupMemberError(w, r, "Dit lid is al aan deze groep gekoppeld.")
		return
	}

	member := &store.GroupUser{
		GroupID: group.ID,
		UserID:  uint(userID),
		Status:  "lid",
		Title:   "Lid",
	}
	if err := h.GroupUserStore.CreateGroupUser(member); err != nil {
		http.Error(w, "Error adding group member", http.StatusInternalServerError)
		return
	}

	members, err := groupMemberList(h.GroupUserStore, group.ID)
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	name := format.PersonNameOr(user.FirstName, user.LastName, user.Username)
	handlers.RecordActivity(h.ActivityStore, r, "group", "member_added", group.ID, fmt.Sprintf("Lid “%s” toegevoegd aan groep “%s”", name, group.Name))
	handlers.SendPopup(w, "Lid toegevoegd")
	handlers.RenderTemplate(w, r, webalmanaktemplates.GroupEditMembers(group, members))
}

func (h *GroupHandler) UpdateMembers(w http.ResponseWriter, r *http.Request) {
	group, ok := h.loadEditableGroup(w, r)
	if !ok {
		return
	}

	updates, err := ParseGroupMemberUpdates(r)
	if err != nil {
		if message, ok := GroupMemberInputMessage(err); ok {
			renderGroupMemberError(w, r, message)
			return
		}
		http.Error(w, "Error updating group members", http.StatusInternalServerError)
		return
	}

	changed, err := ApplyGroupMemberUpdates(group.ID, h.GroupUserStore, updates)
	if err != nil {
		if message, ok := GroupMemberInputMessage(err); ok {
			renderGroupMemberError(w, r, message)
			return
		}
		http.Error(w, "Error updating group members", http.StatusInternalServerError)
		return
	}

	members, err := groupMemberList(h.GroupUserStore, group.ID)
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	for _, member := range changed {
		handlers.RecordActivity(h.ActivityStore, r, "group", "member_updated", group.ID, fmt.Sprintf("Lid “%s” in groep “%s” aangepast", groupMemberName(member), group.Name))
	}
	if len(changed) > 0 {
		handlers.SendPopup(w, "Leden opgeslagen")
	} else {
		handlers.SendPopup(w, "Geen wijzigingen")
	}
	handlers.RenderTemplate(w, r, webalmanaktemplates.GroupEditMembers(group, members))
}

func (h *GroupHandler) DeleteMember(w http.ResponseWriter, r *http.Request) {
	group, ok := h.loadEditableGroup(w, r)
	if !ok {
		return
	}

	userID, err := strconv.ParseUint(chi.URLParam(r, "userId"), 10, 64)
	if err != nil || userID == 0 {
		http.Error(w, "Ongeldig lid", http.StatusBadRequest)
		return
	}

	member, err := h.GroupUserStore.GetGroupUser(group.ID, uint(userID))
	if err != nil {
		http.Error(w, "Lid niet gevonden", http.StatusNotFound)
		return
	}

	if err := h.GroupUserStore.DeleteGroupUser(group.ID, uint(userID)); err != nil {
		http.Error(w, "Error deleting group member", http.StatusInternalServerError)
		return
	}

	members, err := groupMemberList(h.GroupUserStore, group.ID)
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.ActivityStore, r, "group", "member_removed", group.ID, fmt.Sprintf("Lid “%s” uit groep “%s” verwijderd", groupMemberName(*member), group.Name))
	handlers.SendPopup(w, "Lid verwijderd")
	handlers.RenderTemplate(w, r, webalmanaktemplates.GroupEditMembers(group, members))
}
