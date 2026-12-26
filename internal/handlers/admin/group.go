package admin

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/address"
	"sjb_site/internal/format"
	"sjb_site/internal/geocoding"
	"sjb_site/internal/handlers"
	"sjb_site/internal/handlers/webalmanak"
	"sjb_site/internal/store"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"

	"github.com/go-chi/chi/v5"
)

type GroupHandler struct {
	groupStore     store.GroupStore
	groupUserStore store.GroupUserStore
	userStore      store.UserStore
	activityStore  store.ActivityStore
	geocoder       geocoding.Geocoder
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
		groupStore:     params.GroupStore,
		groupUserStore: params.GroupUserStore,
		userStore:      params.UserStore,
		activityStore:  params.ActivityStore,
		geocoder:       params.Geocoder,
	}
}

func parseIDParam(r *http.Request, name string) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, name), 10, 64)
	if err != nil || value == 0 {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return uint(value), nil
}

func parseHiddenCheckbox(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(r.FormValue("hidden"))) {
	case "1", "on", "true", "yes":
		return true
	default:
		return false
	}
}

func (h *GroupHandler) List(w http.ResponseWriter, r *http.Request) {
	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}

	parents, err := h.groupStore.GetParentGroups()
	if err != nil {
		http.Error(w, "Error getting group hierarchy", http.StatusInternalServerError)
		return
	}

	values := r.URL.Query()
	listView := webalmanaktemplates.NewAdminGroupListView(groups, parents, values.Get("q"), values.Get("type"))
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupList(listView))
		return
	}

	editorView := webalmanaktemplates.NewAdminGroupEditorView(nil, 0, nil, groups)
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Groepen beheren", webalmanaktemplates.AdminGroups(listView, editorView))
}

func (h *GroupHandler) New(w http.ResponseWriter, r *http.Request) {
	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}

	editorView := webalmanaktemplates.NewAdminGroupEditorView(nil, 0, nil, groups)
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupEditor(editorView))
		return
	}

	parents, err := h.groupStore.GetParentGroups()
	if err != nil {
		http.Error(w, "Error getting group hierarchy", http.StatusInternalServerError)
		return
	}
	listView := webalmanaktemplates.NewAdminGroupListView(groups, parents, "", "")
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Groepen beheren", webalmanaktemplates.AdminGroups(listView, editorView))
}

func (h *GroupHandler) Edit(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}

	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return
	}

	parent, err := h.groupStore.GetParentGroup(group.ID)
	if err != nil {
		http.Error(w, "Error getting parent group", http.StatusInternalServerError)
		return
	}
	parentID := uint(0)
	if parent != nil {
		parentID = parent.ID
	}

	members, err := h.groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(group.ID), 10))
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}

	editorView := webalmanaktemplates.NewAdminGroupEditorView(group, parentID, members, groups)
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupEditor(editorView))
		return
	}

	parents, err := h.groupStore.GetParentGroups()
	if err != nil {
		http.Error(w, "Error getting group hierarchy", http.StatusInternalServerError)
		return
	}
	listView := webalmanaktemplates.NewAdminGroupListView(groups, parents, "", "")
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Groepen beheren", webalmanaktemplates.AdminGroups(listView, editorView))
}

func (h *GroupHandler) Create(w http.ResponseWriter, r *http.Request) {
	h.saveGroup(w, r, 0)
}

func (h *GroupHandler) Update(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}
	h.saveGroup(w, r, groupID)
}

func (h *GroupHandler) validateParent(groupType string, groupID uint, rawParentID string, groups *[]store.Group) (uint, string) {
	if groupType == "overkoepelend" {
		return 0, ""
	}
	rawParentID = strings.TrimSpace(rawParentID)
	if rawParentID == "" || rawParentID == "0" {
		return 0, ""
	}
	parentID, err := strconv.ParseUint(rawParentID, 10, 64)
	if err != nil || parentID == 0 {
		return 0, "Kies een geldige overkoepelende groep."
	}
	if groupID != 0 && uint(parentID) == groupID {
		return 0, "Een groep kan niet onder zichzelf vallen."
	}
	if groups != nil {
		for _, group := range *groups {
			if group.ID == uint(parentID) && group.GroupType == "overkoepelend" {
				return uint(parentID), ""
			}
		}
	}
	return 0, "Kies een geldige overkoepelende groep."
}

func (h *GroupHandler) saveGroup(w http.ResponseWriter, r *http.Request, groupID uint) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		renderFormError(w, r, "group-form-error", "Het formulier kon niet worden gelezen.")
		return
	}

	var existing *store.Group
	if groupID != 0 {
		var err error
		existing, err = h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
		if err != nil {
			http.Error(w, "Groep niet gevonden", http.StatusNotFound)
			return
		}
	}

	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}

	details, err := webalmanak.ParseGroupDetails(r)
	if err != nil {
		renderFormError(w, r, "group-form-error", err.Error())
		return
	}

	var existingDebtor *uint
	if existing != nil {
		existingDebtor = existing.DebtorNumber
	}
	debtorNumber, _, err := parseDebtorNumber(r, existingDebtor)
	if err != nil {
		renderFormError(w, r, "group-form-error", err.Error())
		return
	}

	groupType := strings.TrimSpace(r.FormValue("group_type"))
	if !webalmanaktemplates.AdminGroupTypeIsValid(groupType) {
		renderFormError(w, r, "group-form-error", "Kies een geldig groepstype.")
		return
	}
	hidden := parseHiddenCheckbox(r)
	if groupType == "extra" {
		hidden = true
	}

	prefix := details.Prefix
	if prefix == "" {
		prefix = store.DefaultGroupPrefix(groupType)
	}

	parentID, parentError := h.validateParent(groupType, groupID, r.FormValue("parent_id"), groups)
	if parentError != "" {
		renderFormError(w, r, "group-form-error", parentError)
		return
	}

	image := "/static/img/placeholder-group.png"
	if existing != nil && existing.Image != "" {
		image = existing.Image
	}
	newImage, uploaded, err := handlers.SaveUploadedImage(r, "image", "group", image)
	if err != nil {
		http.Error(w, "Unable to save image", http.StatusInternalServerError)
		return
	}
	if uploaded {
		image = newImage
	}

	group := &store.Group{
		Name:         details.Name,
		Prefix:       prefix,
		Email:        details.Email,
		Website:      details.Website,
		GroupType:    groupType,
		Hidden:       hidden,
		StartDate:    details.StartDate,
		EndDate:      details.EndDate,
		Description:  details.Description,
		Image:        image,
		DebtorNumber: debtorNumber,
	}
	if existing != nil {
		group.ID = existing.ID
	}
	if groupType == "huis" {
		existingHouse := &store.House{}
		if existing != nil && existing.House != nil {
			existingHouse = existing.House
		}
		previousAddress := address.FromFields(existingHouse.PostalCode, existingHouse.Street, existingHouse.HouseNumber)
		nextAddress := previousAddress
		if details.AddressProvided {
			nextAddress = details.Address
		}
		latitude, longitude := geocoding.Resolve(r.Context(), h.geocoder, previousAddress, existingHouse.Latitude, existingHouse.Longitude, nextAddress)
		ambassadorHouse := false
		switch strings.ToLower(strings.TrimSpace(r.FormValue("ambassador_house"))) {
		case "1", "on", "true", "yes":
			ambassadorHouse = true
		}
		group.House = &store.House{
			AmbassadorHouse: ambassadorHouse,
			PostalCode:      nextAddress.PostalCode,
			Street:          nextAddress.Street,
			HouseNumber:     nextAddress.HouseNumber,
			Latitude:        latitude,
			Longitude:       longitude,
		}
		if existing != nil {
			group.House.GroupID = existing.ID
		}
	}

	if err := h.groupStore.SaveGroup(group, parentID); err != nil {
		if errors.Is(err, store.ErrDebtorNumberInUse) {
			renderFormError(w, r, "group-form-error", debtorNumberErrorMessage(err))
			return
		}
		http.Error(w, "Error saving group", http.StatusInternalServerError)
		return
	}

	members, err := h.groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(group.ID), 10))
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	groups, err = h.groupStore.GetAllGroups()
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	parents, err := h.groupStore.GetParentGroups()
	if err != nil {
		http.Error(w, "Error getting group hierarchy", http.StatusInternalServerError)
		return
	}

	listView := webalmanaktemplates.NewAdminGroupListView(groups, parents, "", "")
	editorView := webalmanaktemplates.NewAdminGroupEditorView(group, parentID, members, groups)

	if groupID == 0 {
		handlers.RecordActivity(h.activityStore, r, "group", "created", group.ID, fmt.Sprintf("Groep “%s” aangemaakt", group.Name))
		handlers.SendPopup(w, "Groep aangemaakt")
	} else {
		handlers.RecordActivity(h.activityStore, r, "group", "updated", group.ID, fmt.Sprintf("Groep “%s” aangepast", group.Name))
		handlers.SendPopup(w, "Groep aangepast")
	}
	handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroups(listView, editorView))
}

func (h *GroupHandler) Delete(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}

	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return
	}

	if err := h.groupStore.DeleteGroup(strconv.FormatUint(uint64(group.ID), 10)); err != nil {
		http.Error(w, "Error deleting group", http.StatusInternalServerError)
		return
	}
	handlers.RemoveUploadedImage(group.Image, "group")

	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	parents, err := h.groupStore.GetParentGroups()
	if err != nil {
		http.Error(w, "Error getting group hierarchy", http.StatusInternalServerError)
		return
	}

	listView := webalmanaktemplates.NewAdminGroupListView(groups, parents, "", "")
	editorView := webalmanaktemplates.NewAdminGroupEditorView(nil, 0, nil, groups)

	handlers.RecordActivity(h.activityStore, r, "group", "deleted", group.ID, fmt.Sprintf("Groep “%s” verwijderd", group.Name))
	handlers.SendPopup(w, "Groep verwijderd")
	handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroups(listView, editorView))
}

func (h *GroupHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}

	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return
	}

	if err := r.ParseForm(); err != nil {
		renderFormError(w, r, "group-members-error", "Het formulier kon niet worden gelezen.")
		return
	}

	userID, err := strconv.ParseUint(strings.TrimSpace(r.FormValue("user_id")), 10, 64)
	if err != nil || userID == 0 {
		renderFormError(w, r, "group-members-error", "Kies een geldig lid.")
		return
	}

	user, err := h.userStore.GetUserById(strconv.FormatUint(userID, 10))
	if err != nil {
		renderFormError(w, r, "group-members-error", "Lid niet gevonden.")
		return
	}

	if existing, err := h.groupUserStore.GetGroupUser(group.ID, uint(userID)); err == nil && existing != nil {
		renderFormError(w, r, "group-members-error", "Dit lid is al aan deze groep gekoppeld.")
		return
	}

	member := &store.GroupUser{
		GroupID: group.ID,
		UserID:  uint(userID),
		Status:  "lid",
		Title:   "Lid",
	}
	if err := h.groupUserStore.CreateGroupUser(member); err != nil {
		http.Error(w, "Error adding group member", http.StatusInternalServerError)
		return
	}

	members, err := h.groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(group.ID), 10))
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	name := format.PersonNameOr(user.FirstName, user.LastName, user.Username)
	handlers.RecordActivity(h.activityStore, r, "group", "member_added", group.ID, fmt.Sprintf("Lid “%s” toegevoegd aan groep “%s”", name, group.Name))
	handlers.SendPopup(w, "Lid toegevoegd")
	handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupMembers(group, *members))
}

func (h *GroupHandler) UpdateMembers(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}

	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return
	}

	updates, err := webalmanak.ParseGroupMemberUpdates(r)
	if err != nil {
		if message, ok := webalmanak.GroupMemberInputMessage(err); ok {
			renderFormError(w, r, "group-members-error", message)
			return
		}
		http.Error(w, "Error updating group members", http.StatusInternalServerError)
		return
	}

	changed, err := webalmanak.ApplyGroupMemberUpdates(group.ID, h.groupUserStore, updates)
	if err != nil {
		if message, ok := webalmanak.GroupMemberInputMessage(err); ok {
			renderFormError(w, r, "group-members-error", message)
			return
		}
		http.Error(w, "Error updating group members", http.StatusInternalServerError)
		return
	}

	members, err := h.groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(group.ID), 10))
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	for _, member := range changed {
		handlers.RecordActivity(h.activityStore, r, "group", "member_updated", group.ID, fmt.Sprintf("Lid “%s” in groep “%s” aangepast", format.PersonNameOr(member.User.FirstName, member.User.LastName, member.User.Username), group.Name))
	}
	if len(changed) > 0 {
		handlers.SendPopup(w, "Leden opgeslagen")
	} else {
		handlers.SendPopup(w, "Geen wijzigingen")
	}
	handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupMembers(group, *members))
}

func (h *GroupHandler) DeleteMember(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}
	userID, err := parseIDParam(r, "userId")
	if err != nil {
		http.Error(w, "Ongeldig lid", http.StatusBadRequest)
		return
	}

	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return
	}

	member, err := h.groupUserStore.GetGroupUser(group.ID, userID)
	if err != nil {
		http.Error(w, "Lid niet gevonden", http.StatusNotFound)
		return
	}

	if err := h.groupUserStore.DeleteGroupUser(group.ID, userID); err != nil {
		http.Error(w, "Error deleting group member", http.StatusInternalServerError)
		return
	}

	members, err := h.groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(group.ID), 10))
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "group", "member_removed", group.ID, fmt.Sprintf("Lid “%s” uit groep “%s” verwijderd", format.PersonNameOr(member.User.FirstName, member.User.LastName, member.User.Username), group.Name))
	handlers.SendPopup(w, "Lid verwijderd")
	handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupMembers(group, *members))
}

func (h *GroupHandler) SearchUsers(w http.ResponseWriter, r *http.Request) {
	groupID, err := parseIDParam(r, "groupId")
	if err != nil {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return
	}

	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return
	}

	query := strings.TrimSpace(r.FormValue("q"))
	if query == "" {
		handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupUserResults(nil, group.ID, ""))
		return
	}

	members, err := h.groupUserStore.GetGroupUserByGroup(strconv.FormatUint(uint64(group.ID), 10))
	if err != nil {
		http.Error(w, "Error getting group members", http.StatusInternalServerError)
		return
	}
	existing := make(map[uint]bool)
	if members != nil {
		for _, member := range *members {
			existing[member.UserID] = true
		}
	}

	users, err := h.userStore.SearchUsers(query)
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

	handlers.RenderTemplate(w, r, webalmanaktemplates.AdminGroupUserResults(matches, group.ID, query))
}
