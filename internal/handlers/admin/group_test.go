package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"sjb_site/internal/address"
	"sjb_site/internal/geocoding"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type savedAdminGroup struct {
	Group    store.Group
	ParentID uint
}

type stubAdminGroupStore struct {
	groups  []store.Group
	parents []store.ParentGroup
	saved   []savedAdminGroup
	deleted []string
	nextID  uint
}

func (s *stubAdminGroupStore) CreateGroup(group *store.Group) error {
	return s.SaveGroup(group, 0)
}

func (s *stubAdminGroupStore) GetGroupsByType(groupType string) (*[]store.Group, error) {
	var result []store.Group
	for _, group := range s.groups {
		if group.GroupType == groupType {
			result = append(result, group)
		}
	}
	return &result, nil
}

func (s *stubAdminGroupStore) GetGroup(groupId string) (*store.Group, error) {
	for _, group := range s.groups {
		if groupId == strconv.FormatUint(uint64(group.ID), 10) {
			found := group
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubAdminGroupStore) GetJaarclubs(jaarlaag int) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubAdminGroupStore) GetCommissies() (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubAdminGroupStore) GetSimilarGroups(group *store.Group) (*[]store.Group, string, error) {
	return &[]store.Group{}, "", nil
}

func (s *stubAdminGroupStore) GetAllGroups() (*[]store.Group, error) {
	result := append([]store.Group(nil), s.groups...)
	return &result, nil
}

func (s *stubAdminGroupStore) GetParentGroups() (*[]store.ParentGroup, error) {
	result := append([]store.ParentGroup(nil), s.parents...)
	return &result, nil
}

func (s *stubAdminGroupStore) GetParentGroup(childID uint) (*store.Group, error) {
	for _, link := range s.parents {
		if link.ChildID != childID {
			continue
		}
		for _, group := range s.groups {
			if group.ID == link.ParentID {
				parent := group
				return &parent, nil
			}
		}
	}
	return nil, nil
}

func (s *stubAdminGroupStore) GetChildGroups(parentID uint) (*[]store.Group, error) {
	result := []store.Group{}
	for _, link := range s.parents {
		if link.ParentID != parentID {
			continue
		}
		for _, group := range s.groups {
			if group.ID == link.ChildID {
				result = append(result, group)
			}
		}
	}
	return &result, nil
}

func (s *stubAdminGroupStore) SaveGroup(group *store.Group, parentID uint) error {
	if group.ID == 0 {
		if s.nextID == 0 {
			s.nextID = 40
		}
		s.nextID++
		group.ID = s.nextID
	}
	found := false
	for i := range s.groups {
		if s.groups[i].ID == group.ID {
			s.groups[i] = *group
			found = true
			break
		}
	}
	if !found {
		s.groups = append(s.groups, *group)
	}
	kept := []store.ParentGroup{}
	for _, link := range s.parents {
		if link.ChildID != group.ID {
			kept = append(kept, link)
		}
	}
	if parentID != 0 {
		kept = append(kept, store.ParentGroup{ParentID: parentID, ChildID: group.ID})
	}
	s.parents = kept
	s.saved = append(s.saved, savedAdminGroup{Group: *group, ParentID: parentID})
	return nil
}

func (s *stubAdminGroupStore) DeleteGroup(groupId string) error {
	s.deleted = append(s.deleted, groupId)
	for i := range s.groups {
		if groupId == strconv.FormatUint(uint64(s.groups[i].ID), 10) {
			s.groups = append(s.groups[:i], s.groups[i+1:]...)
			break
		}
	}
	return nil
}

type stubAdminGroupUserStore struct {
	members []store.GroupUser
	created []store.GroupUser
	updated []store.GroupUser
	deleted []string
}

func (s *stubAdminGroupUserStore) AddUserToGroup(userId uint, groupId uint) error {
	return s.CreateGroupUser(&store.GroupUser{GroupID: groupId, UserID: userId, Status: "lid"})
}

func (s *stubAdminGroupUserStore) GetUsersByGroup(groupId string) (*[]store.User, error) {
	return &[]store.User{}, nil
}

func (s *stubAdminGroupUserStore) GetGroupsByUser(userId string) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubAdminGroupUserStore) GetGroupUserByUser(userId string) (*[]store.GroupUser, error) {
	return &[]store.GroupUser{}, nil
}

func (s *stubAdminGroupUserStore) GetGroupUserByGroup(groupId string) (*[]store.GroupUser, error) {
	result := []store.GroupUser{}
	for _, member := range s.members {
		if groupId == strconv.FormatUint(uint64(member.GroupID), 10) {
			result = append(result, member)
		}
	}
	return &result, nil
}

func (s *stubAdminGroupUserStore) GetGroupUser(groupID uint, userID uint) (*store.GroupUser, error) {
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID {
			found := member
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubAdminGroupUserStore) CreateGroupUser(member *store.GroupUser) error {
	copied := *member
	s.members = append(s.members, copied)
	s.created = append(s.created, copied)
	return nil
}

func (s *stubAdminGroupUserStore) UpdateGroupUser(member *store.GroupUser) error {
	for i := range s.members {
		if s.members[i].GroupID == member.GroupID && s.members[i].UserID == member.UserID {
			s.members[i].Status = member.Status
			s.members[i].Title = member.Title
			s.members[i].Function = member.Function
			s.updated = append(s.updated, s.members[i])
			return nil
		}
	}
	return errors.New("not found")
}

func (s *stubAdminGroupUserStore) DeleteGroupUser(groupID uint, userID uint) error {
	s.deleted = append(s.deleted, strconv.FormatUint(uint64(groupID), 10)+":"+strconv.FormatUint(uint64(userID), 10))
	kept := []store.GroupUser{}
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID {
			continue
		}
		kept = append(kept, member)
	}
	s.members = kept
	return nil
}

func (s *stubAdminGroupUserStore) IsGroupChair(groupID uint, userID uint) (bool, error) {
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID && member.Function == "voorzitter" && member.Status == "lid" {
			return true, nil
		}
	}
	return false, nil
}

func (s *stubAdminGroupUserStore) IsGroupTreasurer(groupID uint, userID uint) (bool, error) {
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID && member.Function == "penningmeester" && member.Status == "lid" {
			return true, nil
		}
	}
	return false, nil
}

type stubAdminUserStore struct {
	users    []store.User
	searches []string
}

func (s *stubAdminUserStore) CreateUser(email string, password string) error {
	return nil
}

func (s *stubAdminUserStore) GetUser(username string) (*store.User, error) {
	for _, user := range s.users {
		if user.Username == username {
			found := user
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubAdminUserStore) GetUserById(userId string) (*store.User, error) {
	for _, user := range s.users {
		if userId == strconv.FormatUint(uint64(user.ID), 10) {
			found := user
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubAdminUserStore) SearchUsers(search string) (*[]store.User, error) {
	s.searches = append(s.searches, search)
	query := strings.ToLower(strings.TrimSpace(search))
	result := []store.User{}
	for _, user := range s.users {
		haystack := strings.ToLower(strings.Join([]string{user.Username, user.FirstName, user.LastName, user.Email}, " "))
		if strings.Contains(haystack, query) {
			result = append(result, user)
		}
	}
	return &result, nil
}

func (s *stubAdminUserStore) SearchDirectory(search string) (*[]store.DirectoryEntry, error) {
	return &[]store.DirectoryEntry{}, nil
}

func (s *stubAdminUserStore) GetUsersByJaarlaag(index int) (*store.UserCohort, error) {
	return &store.UserCohort{}, nil
}

func (s *stubAdminUserStore) PatchUser(user store.User) error {
	return nil
}

func (s *stubAdminUserStore) DeleteUser(userId string) error {
	return nil
}

func withAdminGroupUser(req *http.Request, user *store.User) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), middleware.UserKey, user))
}

func withChiParams(req *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func newAdminGroupTestHandler(groupStore store.GroupStore, groupUserStore store.GroupUserStore, userStore store.UserStore, activityStore store.ActivityStore) *GroupHandler {
	return NewGroupHandler(GroupHandlerParams{
		GroupStore:     groupStore,
		GroupUserStore: groupUserStore,
		UserStore:      userStore,
		ActivityStore:  activityStore,
	})
}

type adminStubGeocoder struct {
	calls []address.Address
	coord geocoding.Coordinates
	err   error
}

func (s *adminStubGeocoder) Geocode(ctx context.Context, addr address.Address) (geocoding.Coordinates, error) {
	s.calls = append(s.calls, addr)
	if s.err != nil {
		return geocoding.Coordinates{}, s.err
	}
	return s.coord, nil
}

func TestAdminGroupCreateUnderUmbrella(t *testing.T) {
	groupStore := &stubAdminGroupStore{groups: []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
	}}
	groupUserStore := &stubAdminGroupUserStore{}
	activityStore := &stubAdminActivityStore{}
	handler := newAdminGroupTestHandler(groupStore, groupUserStore, &stubAdminUserStore{}, activityStore)

	req := promoFormRequest(t, http.MethodPost, "/admin/groepen", map[string]string{
		"name":        "Activiteitencommissie",
		"group_type":  "commissie",
		"parent_id":   "1",
		"start_date":  "2026-09-01",
		"end_date":    "",
		"email":       "activiteiten@sjb.local",
		"website":     "https://sjb.local/activiteiten",
		"description": "Borrels en activiteiten organiseren.",
	})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Create(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 {
		t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
	}
	saved := groupStore.saved[0]
	if saved.Group.ID == 0 || saved.Group.Name != "Activiteitencommissie" || saved.Group.GroupType != "commissie" {
		t.Fatalf("unexpected saved group: %+v", saved)
	}
	if saved.ParentID != 1 {
		t.Fatalf("expected parent 1, got %d", saved.ParentID)
	}
	if saved.Group.StartDate.Format("2006-01-02") != "2026-09-01" || !saved.Group.EndDate.IsZero() {
		t.Fatalf("unexpected dates: start=%v end=%v", saved.Group.StartDate, saved.Group.EndDate)
	}
	if saved.Group.Email != "activiteiten@sjb.local" || saved.Group.Description != "Borrels en activiteiten organiseren." {
		t.Fatalf("unexpected group details: %+v", saved.Group)
	}
	if saved.Group.Prefix != "Com" {
		t.Fatalf("expected default commissie prefix Com, got %q", saved.Group.Prefix)
	}
	if saved.Group.Image != "/static/img/placeholder-group.png" {
		t.Fatalf("unexpected default image: %q", saved.Group.Image)
	}

	body := rec.Body.String()
	if !strings.Contains(body, `id="groups"`) || !strings.Contains(body, "Activiteitencommissie") {
		t.Fatalf("expected saved group in admin groups response")
	}
	if !strings.Contains(body, "/admin/groepen/"+strconv.FormatUint(uint64(saved.Group.ID), 10)+"/leden/zoeken") {
		t.Fatalf("expected member search endpoint for newly created group in response")
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Groep aangemaakt") {
		t.Fatalf("expected popup trigger, got %q", trigger)
	}
	if len(activityStore.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %d", len(activityStore.entries))
	}
	entry := activityStore.entries[0]
	if entry.EntityType != "group" || entry.Action != "created" || entry.EntityID != saved.Group.ID || !strings.Contains(entry.Summary, "Activiteitencommissie") {
		t.Fatalf("unexpected activity entry: %+v", entry)
	}
}

func TestAdminGroupCreateHouseStoresSeparateHouseRecord(t *testing.T) {
	groupStore := &stubAdminGroupStore{}
	geocoder := &adminStubGeocoder{coord: geocoding.Coordinates{Latitude: 52.0094827, Longitude: 4.3579335}}
	handler := NewGroupHandler(GroupHandlerParams{
		GroupStore:     groupStore,
		GroupUserStore: &stubAdminGroupUserStore{},
		UserStore:      &stubAdminUserStore{},
		ActivityStore:  &stubAdminActivityStore{},
		Geocoder:       geocoder,
	})
	req := promoFormRequest(t, http.MethodPost, "/admin/groepen", map[string]string{
		"name":             "Fort Fox",
		"group_type":       "huis",
		"start_date":       "2026-09-01",
		"postal_code":      "2611 cd",
		"street":           "Oude Delft",
		"house_number":     "54",
		"ambassador_house": "1",
	})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 {
		t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
	}
	saved := groupStore.saved[0].Group
	if saved.GroupType != "huis" || saved.House == nil {
		t.Fatalf("expected house details to be stored separately, got %+v", saved)
	}
	if saved.House.AmbassadorHouse != true || saved.House.PostalCode != "2611 CD" || saved.House.Street != "Oude Delft" || saved.House.HouseNumber != "54" {
		t.Fatalf("unexpected house record: %+v", saved.House)
	}
	if saved.House.Latitude == nil || saved.House.Longitude == nil || *saved.House.Latitude != 52.0094827 || *saved.House.Longitude != 4.3579335 {
		t.Fatalf("unexpected house coordinates: %+v", saved.House)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0] != (address.Address{PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54"}) {
		t.Fatalf("unexpected geocoder calls: %+v", geocoder.calls)
	}

	// Non-house groups never receive a house record, even when address fields
	// happen to be present in the form.
	nonHouseStore := &stubAdminGroupStore{}
	geocoder.calls = nil
	handler = NewGroupHandler(GroupHandlerParams{
		GroupStore:     nonHouseStore,
		GroupUserStore: &stubAdminGroupUserStore{},
		UserStore:      &stubAdminUserStore{},
		ActivityStore:  &stubAdminActivityStore{},
		Geocoder:       geocoder,
	})
	req = promoFormRequest(t, http.MethodPost, "/admin/groepen", map[string]string{
		"name":             "Activiteitencommissie",
		"group_type":       "commissie",
		"start_date":       "2026-09-01",
		"postal_code":      "2611 CD",
		"street":           "Oude Delft",
		"house_number":     "54",
		"ambassador_house": "1",
	})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec = httptest.NewRecorder()
	handler.Create(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for non-house group, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(nonHouseStore.saved) != 1 || nonHouseStore.saved[0].Group.House != nil {
		t.Fatalf("non-house group should not have house details: %+v", nonHouseStore.saved)
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("non-house group address should not be geocoded: %+v", geocoder.calls)
	}
}

func TestAdminGroupUpdateHousePreservesDetailsAndAmbassadorFlag(t *testing.T) {
	lat, lon := 52.0083, 4.3583
	groupStore := &stubAdminGroupStore{groups: []store.Group{{
		ID:        5,
		Name:      "Huis aan de Oude Delft",
		Prefix:    "Huize",
		GroupType: "huis",
		House: &store.House{
			GroupID:         5,
			AmbassadorHouse: true,
			PostalCode:      "2611 BC",
			Street:          "Oude Delft",
			HouseNumber:     "71B",
			Latitude:        &lat,
			Longitude:       &lon,
		},
	}}}
	geocoder := &adminStubGeocoder{coord: geocoding.Coordinates{Latitude: 52.0094827, Longitude: 4.3579335}}
	handler := NewGroupHandler(GroupHandlerParams{
		GroupStore:     groupStore,
		GroupUserStore: &stubAdminGroupUserStore{},
		UserStore:      &stubAdminUserStore{},
		ActivityStore:  &stubAdminActivityStore{},
		Geocoder:       geocoder,
	})
	req := promoFormRequest(t, http.MethodPut, "/admin/groepen/5", map[string]string{
		"name":             "Huis aan de Oude Delft",
		"group_type":       "huis",
		"start_date":       "2026-09-01",
		"postal_code":      "2611 cd",
		"street":           "Oude Delft",
		"house_number":     "54",
		"ambassador_house": "1",
	})
	req = withChiParams(req, map[string]string{"groupId": "5"})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Update(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 {
		t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
	}
	house := groupStore.saved[0].Group.House
	if house == nil || house.GroupID != 5 || !house.AmbassadorHouse || house.Street != "Oude Delft" || house.HouseNumber != "54" || house.PostalCode != "2611 CD" {
		t.Fatalf("unexpected updated house: %+v", house)
	}
	if house.Latitude == nil || *house.Latitude != 52.0094827 || house.Longitude == nil || *house.Longitude != 4.3579335 {
		t.Fatalf("unexpected updated house coordinates: %+v", house)
	}

	// Saving a house with an unchanged address keeps its coordinates without
	// calling the geocoder again.
	geocoder.calls = nil
	unchangedReq := promoFormRequest(t, http.MethodPut, "/admin/groepen/5", map[string]string{
		"name":             "Huis aan de Oude Delft",
		"group_type":       "huis",
		"start_date":       "2026-09-01",
		"postal_code":      house.PostalCode,
		"street":           house.Street,
		"house_number":     house.HouseNumber,
		"ambassador_house": "1",
	})
	unchangedReq = withChiParams(unchangedReq, map[string]string{"groupId": "5"})
	unchangedReq = withAdminGroupUser(unchangedReq, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	groupStore.saved = nil
	rec = httptest.NewRecorder()
	handler.Update(rec, unchangedReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on unchanged address, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("unchanged house address should not be geocoded again: %+v", geocoder.calls)
	}
	if len(groupStore.saved) != 1 || groupStore.saved[0].Group.House == nil || *groupStore.saved[0].Group.House.Latitude != 52.0094827 {
		t.Fatalf("expected existing house coordinates to be preserved: %+v", groupStore.saved)
	}
}

func TestAdminGroupCreateValidation(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]string
		want   string
	}{
		{
			name:   "missing name",
			fields: map[string]string{"name": "  ", "group_type": "commissie", "start_date": "2026-09-01"},
			want:   "Vul een naam voor de groep in.",
		},
		{
			name:   "invalid type",
			fields: map[string]string{"name": "Testgroep", "group_type": "onbekend", "start_date": "2026-09-01"},
			want:   "Kies een geldig groepstype.",
		},
		{
			name:   "invalid start date",
			fields: map[string]string{"name": "Testgroep", "group_type": "commissie", "start_date": "geen-datum"},
			want:   "Kies een geldige startdatum.",
		},
		{
			name:   "end before start",
			fields: map[string]string{"name": "Testgroep", "group_type": "commissie", "start_date": "2026-09-10", "end_date": "2026-09-01"},
			want:   "De einddatum mag niet voor de startdatum liggen.",
		},
		{
			name:   "parent not umbrella",
			fields: map[string]string{"name": "Testgroep", "group_type": "commissie", "parent_id": "2", "start_date": "2026-09-01"},
			want:   "Kies een geldige overkoepelende groep.",
		},
		{
			name:   "prefix too long",
			fields: map[string]string{"name": "Testgroep", "prefix": strings.Repeat("a", 21), "group_type": "commissie", "start_date": "2026-09-01"},
			want:   "De prefix mag maximaal 20 tekens bevatten.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			groupStore := &stubAdminGroupStore{groups: []store.Group{
				{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
				{ID: 2, Name: "Gewone groep", GroupType: "commissie"},
			}}
			activityStore := &stubAdminActivityStore{}
			handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activityStore)

			req := promoFormRequest(t, http.MethodPost, "/admin/groepen", tc.fields)
			req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
			rec := httptest.NewRecorder()
			handler.Create(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.want) || !strings.Contains(body, `role="alert"`) || !strings.Contains(body, `id="group-form-error"`) {
				t.Fatalf("expected validation message %q, got %q", tc.want, body)
			}
			if len(groupStore.saved) != 0 {
				t.Fatalf("expected no group to be saved")
			}
			if len(activityStore.entries) != 0 {
				t.Fatalf("expected no activity entry on validation error")
			}
		})
	}
}

func TestAdminGroupCreatePrefixDefaultsAndExplicitPrefix(t *testing.T) {
	defaults := map[string]string{
		"jaarclub":        "J.C.",
		"gilde":           "Gilde",
		"commissie":       "Com",
		"dispuut":         "Dispuut",
		"extra":           "Extra",
		"bestuur":         "Bestuur",
		"ondervereniging": "Ondervereniging",
		"huis":            "Huize",
		"werkgroep":       "WG",
		"barploeg":        "Barploeg",
		"overkoepelend":   "",
	}
	for groupType, wantPrefix := range defaults {
		t.Run(groupType, func(t *testing.T) {
			groupStore := &stubAdminGroupStore{}
			handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})

			req := promoFormRequest(t, http.MethodPost, "/admin/groepen", map[string]string{
				"name":       "Testgroep",
				"group_type": groupType,
				"start_date": "2026-09-01",
				"prefix":     "   ",
			})
			req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
			rec := httptest.NewRecorder()
			handler.Create(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			if len(groupStore.saved) != 1 {
				t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
			}
			if got := groupStore.saved[0].Group.Prefix; got != wantPrefix {
				t.Fatalf("expected prefix %q for %s, got %q", wantPrefix, groupType, got)
			}
		})
	}

	groupStore := &stubAdminGroupStore{}
	handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})
	req := promoFormRequest(t, http.MethodPost, "/admin/groepen", map[string]string{
		"name":       "Eigen jaarclub",
		"group_type": "jaarclub",
		"start_date": "2026-09-01",
		"prefix":     "  H.J.C.  ",
	})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 || groupStore.saved[0].Group.Prefix != "H.J.C." {
		t.Fatalf("expected trimmed explicit prefix H.J.C., got %+v", groupStore.saved)
	}
}

func TestAdminGroupHiddenFlagAndExtraType(t *testing.T) {
	t.Run("create hidden regular group", func(t *testing.T) {
		groupStore := &stubAdminGroupStore{}
		handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})
		req := promoFormRequest(t, http.MethodPost, "/admin/groepen", map[string]string{
			"name":       "Kampkookploeg",
			"group_type": "werkgroep",
			"start_date": "2026-09-01",
			"hidden":     "1",
		})
		req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
		rec := httptest.NewRecorder()
		handler.Create(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 1 || !groupStore.saved[0].Group.Hidden {
			t.Fatalf("expected hidden group, got %+v", groupStore.saved)
		}
		if !strings.Contains(rec.Body.String(), "Verborgen") || !strings.Contains(rec.Body.String(), `id="group-hidden"`) {
			t.Fatalf("expected hidden indicator and checkbox in response, got %s", rec.Body.String())
		}
	})

	t.Run("extra group is always hidden", func(t *testing.T) {
		for name, fields := range map[string]map[string]string{
			"hidden omitted": {},
			"hidden checked": {"hidden": "1"},
		} {
			t.Run(name, func(t *testing.T) {
				groupStore := &stubAdminGroupStore{}
				handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})
				form := map[string]string{
					"name":       "Persoonlijke BEER",
					"group_type": "extra",
					"start_date": "2026-09-01",
				}
				for key, value := range fields {
					form[key] = value
				}
				req := promoFormRequest(t, http.MethodPost, "/admin/groepen", form)
				req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
				rec := httptest.NewRecorder()
				handler.Create(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
				}
				if len(groupStore.saved) != 1 || !groupStore.saved[0].Group.Hidden {
					t.Fatalf("expected extra group to be saved hidden, got %+v", groupStore.saved)
				}
				if groupStore.saved[0].Group.Prefix != "Extra" {
					t.Fatalf("expected extra default prefix, got %q", groupStore.saved[0].Group.Prefix)
				}
			})
		}
	})

	t.Run("update toggles hidden flag", func(t *testing.T) {
		groupStore := &stubAdminGroupStore{groups: []store.Group{
			{ID: 5, Name: "Kampkookploeg", GroupType: "werkgroep", Hidden: true},
		}}
		handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})
		base := map[string]string{
			"name":       "Kampkookploeg",
			"group_type": "werkgroep",
			"start_date": "2026-09-01",
		}
		req := promoFormRequest(t, http.MethodPut, "/admin/groepen/5", base)
		req = withChiParams(req, map[string]string{"groupId": "5"})
		req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
		rec := httptest.NewRecorder()
		handler.Update(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 1 || groupStore.saved[0].Group.Hidden {
			t.Fatalf("expected unchecked hidden flag to make group visible, got %+v", groupStore.saved)
		}

		showAgain := map[string]string{}
		for key, value := range base {
			showAgain[key] = value
		}
		showAgain["hidden"] = "1"
		req = promoFormRequest(t, http.MethodPut, "/admin/groepen/5", showAgain)
		req = withChiParams(req, map[string]string{"groupId": "5"})
		req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
		rec = httptest.NewRecorder()
		handler.Update(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(groupStore.saved) != 2 || !groupStore.saved[1].Group.Hidden {
			t.Fatalf("expected hidden flag to be saved, got %+v", groupStore.saved)
		}
	})
}

func TestAdminGroupUpdateReplacesHierarchyAndLogs(t *testing.T) {
	groupStore := &stubAdminGroupStore{
		groups: []store.Group{
			{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
			{ID: 5, Name: "Oude naam", GroupType: "commissie", Email: "oud@sjb.local"},
		},
		parents: []store.ParentGroup{{ParentID: 1, ChildID: 5}},
	}
	activityStore := &stubAdminActivityStore{}
	handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activityStore)

	req := promoFormRequest(t, http.MethodPut, "/admin/groepen/5", map[string]string{
		"name":        "Nieuwe naam",
		"prefix":      "Nieuw",
		"group_type":  "commissie",
		"parent_id":   "0",
		"start_date":  "2026-09-01",
		"end_date":    "2027-09-01",
		"email":       "nieuw@sjb.local",
		"website":     "",
		"description": "Bijgewerkt",
	})
	req = withChiParams(req, map[string]string{"groupId": "5"})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Update(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 {
		t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
	}
	saved := groupStore.saved[0]
	if saved.Group.ID != 5 || saved.Group.Name != "Nieuwe naam" || saved.Group.Prefix != "Nieuw" || saved.ParentID != 0 {
		t.Fatalf("unexpected saved group: %+v", saved)
	}
	if saved.Group.StartDate.Format("2006-01-02") != "2026-09-01" || saved.Group.EndDate.Format("2006-01-02") != "2027-09-01" {
		t.Fatalf("unexpected dates: %+v", saved.Group)
	}
	if len(groupStore.parents) != 0 {
		t.Fatalf("expected parent link to be cleared, got %+v", groupStore.parents)
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].Action != "updated" || !strings.Contains(activityStore.entries[0].Summary, "Nieuwe naam") {
		t.Fatalf("unexpected activity entries: %+v", activityStore.entries)
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Groep aangepast") {
		t.Fatalf("expected popup trigger, got %q", trigger)
	}
}

func TestAdminGroupUpdateBlankPrefixUsesDefaultForNewType(t *testing.T) {
	groupStore := &stubAdminGroupStore{
		groups: []store.Group{
			{ID: 5, Name: "Groep", Prefix: "Oud", GroupType: "commissie"},
		},
	}
	handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, &stubAdminActivityStore{})

	req := promoFormRequest(t, http.MethodPut, "/admin/groepen/5", map[string]string{
		"name":       "Groep",
		"prefix":     "",
		"group_type": "jaarclub",
		"start_date": "2026-09-01",
	})
	req = withChiParams(req, map[string]string{"groupId": "5"})
	req = withAdminGroupUser(req, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	rec := httptest.NewRecorder()
	handler.Update(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 || groupStore.saved[0].Group.Prefix != "J.C." {
		t.Fatalf("expected blank prefix to use jaarclub default J.C., got %+v", groupStore.saved)
	}
}

func TestAdminGroupMemberAddUpdateRoleAndDelete(t *testing.T) {
	emma := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local"}
	daan := store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local"}
	groupStore := &stubAdminGroupStore{groups: []store.Group{{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie"}}}
	groupUserStore := &stubAdminGroupUserStore{members: []store.GroupUser{{
		GroupID: 5,
		UserID:  7,
		Status:  "lid",
		Title:   "Lid",
		User:    emma,
	}}}
	userStore := &stubAdminUserStore{users: []store.User{emma, daan}}
	activityStore := &stubAdminActivityStore{}
	handler := newAdminGroupTestHandler(groupStore, groupUserStore, userStore, activityStore)
	actor := &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"}

	// Save all member changes at once via the bulk endpoint.
	form := url.Values{
		"user_id":    {"7"},
		"status_7":   {"lid"},
		"function_7": {"voorzitter"},
		"title_7":    {"Voorzitter"},
	}
	req := httptest.NewRequest(http.MethodPatch, "/admin/groepen/5/leden", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	req = withChiParams(req, map[string]string{"groupId": "5"})
	req = withAdminGroupUser(req, actor)
	rec := httptest.NewRecorder()
	handler.UpdateMembers(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupUserStore.updated) != 1 {
		t.Fatalf("expected 1 updated member, got %d", len(groupUserStore.updated))
	}
	updated := groupUserStore.updated[0]
	if updated.Function != "voorzitter" || updated.Status != "lid" || updated.Title != "Voorzitter" {
		t.Fatalf("unexpected updated member: %+v", updated)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="group-members"`) || !strings.Contains(body, `hx-patch="/admin/groepen/5/leden"`) || !strings.Contains(body, `value="voorzitter"`) {
		t.Fatalf("expected updated members partial, got %q", body)
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "Leden opgeslagen") {
		t.Fatalf("expected bulk member save popup")
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].Action != "member_updated" || !strings.Contains(activityStore.entries[0].Summary, "Emma Smit") {
		t.Fatalf("unexpected member activity entries: %+v", activityStore.entries)
	}
	if chair, _ := groupUserStore.IsGroupChair(5, 7); !chair {
		t.Fatalf("expected member to be chair after update")
	}

	// Invalid role is rejected without saving anything.
	badForm := url.Values{
		"user_id":    {"7"},
		"status_7":   {"lid"},
		"function_7": {"koning"},
		"title_7":    {"Voorzitter"},
	}
	badReq := httptest.NewRequest(http.MethodPatch, "/admin/groepen/5/leden", strings.NewReader(badForm.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badReq = withChiParams(badReq, map[string]string{"groupId": "5"})
	badReq = withAdminGroupUser(badReq, actor)
	badRec := httptest.NewRecorder()
	handler.UpdateMembers(badRec, badReq)
	if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "Kies een geldige rol.") {
		t.Fatalf("expected invalid role error, got %d: %s", badRec.Code, badRec.Body.String())
	}
	if len(groupUserStore.updated) != 1 {
		t.Fatalf("expected no additional update for invalid role")
	}

	// Add a new member.
	addForm := url.Values{"user_id": {"8"}}
	addReq := httptest.NewRequest(http.MethodPost, "/admin/groepen/5/leden", strings.NewReader(addForm.Encode()))
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addReq = withChiParams(addReq, map[string]string{"groupId": "5"})
	addReq = withAdminGroupUser(addReq, actor)
	addRec := httptest.NewRecorder()
	handler.AddMember(addRec, addReq)
	if addRec.Code != http.StatusOK {
		t.Fatalf("expected 200 adding member, got %d: %s", addRec.Code, addRec.Body.String())
	}
	if len(groupUserStore.created) != 1 {
		t.Fatalf("expected 1 created member, got %d", len(groupUserStore.created))
	}
	created := groupUserStore.created[0]
	if created.GroupID != 5 || created.UserID != 8 || created.Status != "lid" || created.Title != "Lid" {
		t.Fatalf("unexpected created member: %+v", created)
	}
	if !strings.Contains(addRec.Header().Get("HX-Trigger"), "Lid toegevoegd") {
		t.Fatalf("expected add member popup")
	}
	if len(activityStore.entries) != 2 || activityStore.entries[1].Action != "member_added" || !strings.Contains(activityStore.entries[1].Summary, "Daan Visser") {
		t.Fatalf("unexpected activity after adding member: %+v", activityStore.entries)
	}
	// Mimic GORM preloading the user when the membership is fetched later.
	for i := range groupUserStore.members {
		if groupUserStore.members[i].UserID == 8 {
			groupUserStore.members[i].User = daan
		}
	}

	// Adding the same member again is rejected.
	dupReq := httptest.NewRequest(http.MethodPost, "/admin/groepen/5/leden", strings.NewReader(addForm.Encode()))
	dupReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	dupReq = withChiParams(dupReq, map[string]string{"groupId": "5"})
	dupReq = withAdminGroupUser(dupReq, actor)
	dupRec := httptest.NewRecorder()
	handler.AddMember(dupRec, dupReq)
	if dupRec.Code != http.StatusBadRequest || !strings.Contains(dupRec.Body.String(), "Dit lid is al aan deze groep gekoppeld.") {
		t.Fatalf("expected duplicate member error, got %d: %s", dupRec.Code, dupRec.Body.String())
	}
	if len(groupUserStore.created) != 1 {
		t.Fatalf("expected duplicate add not to create another membership")
	}

	// Remove the new member.
	delReq := httptest.NewRequest(http.MethodDelete, "/admin/groepen/5/leden/8", nil)
	delReq = withChiParams(delReq, map[string]string{"groupId": "5", "userId": "8"})
	delReq = withAdminGroupUser(delReq, actor)
	delRec := httptest.NewRecorder()
	handler.DeleteMember(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 removing member, got %d: %s", delRec.Code, delRec.Body.String())
	}
	if len(groupUserStore.deleted) != 1 || groupUserStore.deleted[0] != "5:8" {
		t.Fatalf("unexpected deleted memberships: %+v", groupUserStore.deleted)
	}
	if strings.Contains(delRec.Body.String(), "Daan Visser") {
		t.Fatalf("expected removed member not to appear in response")
	}
	if !strings.Contains(delRec.Header().Get("HX-Trigger"), "Lid verwijderd") {
		t.Fatalf("expected remove member popup")
	}
	if len(activityStore.entries) != 3 || activityStore.entries[2].Action != "member_removed" || !strings.Contains(activityStore.entries[2].Summary, "Daan Visser") {
		t.Fatalf("unexpected activity after removing member: %+v", activityStore.entries)
	}
}

func TestAdminGroupBulkMemberUpdateSavesAllAndSkipsUnchanged(t *testing.T) {
	emma := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local"}
	daan := store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local"}
	groupStore := &stubAdminGroupStore{groups: []store.Group{{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie"}}}
	groupUserStore := &stubAdminGroupUserStore{members: []store.GroupUser{
		{GroupID: 5, UserID: 7, Status: "lid", Title: "Voorzitter", Function: "voorzitter", User: emma},
		{GroupID: 5, UserID: 8, Status: "meeloper", Title: "Meeloper", User: daan},
	}}
	activityStore := &stubAdminActivityStore{}
	handler := newAdminGroupTestHandler(groupStore, groupUserStore, &stubAdminUserStore{}, activityStore)
	actor := &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"}

	save := func(fields url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/admin/groepen/5/leden", strings.NewReader(fields.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		req = withChiParams(req, map[string]string{"groupId": "5"})
		req = withAdminGroupUser(req, actor)
		rec := httptest.NewRecorder()
		handler.UpdateMembers(rec, req)
		return rec
	}

	// Emma is unchanged, Daan moves to oud_lid: only Daan is persisted and logged.
	rec := save(url.Values{
		"user_id":    {"7", "8"},
		"status_7":   {"lid"},
		"function_7": {"voorzitter"},
		"title_7":    {"Voorzitter"},
		"status_8":   {"oud_lid"},
		"function_8": {""},
		"title_8":    {"Oud-lid"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupUserStore.updated) != 1 || groupUserStore.updated[0].UserID != 8 {
		t.Fatalf("expected only Daan to be updated, got %+v", groupUserStore.updated)
	}
	updated := groupUserStore.updated[0]
	if updated.Status != "oud_lid" || updated.Function != "" || updated.Title != "Oud-lid" {
		t.Fatalf("unexpected updated member: %+v", updated)
	}
	body := rec.Body.String()
	for _, want := range []string{`>Leden</h4>`, `>Oud-leden</h4>`, `size-8 brightness-50`, "Leden opslaan"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in bulk update response", want)
		}
	}
	if strings.Contains(body, `>Meelopers</h4>`) {
		t.Fatalf("expected empty meelopers section to be hidden")
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "Leden opgeslagen") {
		t.Fatalf("expected bulk save popup, got %q", rec.Header().Get("HX-Trigger"))
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].Action != "member_updated" || !strings.Contains(activityStore.entries[0].Summary, "Daan Visser") {
		t.Fatalf("unexpected activity entries: %+v", activityStore.entries)
	}

	// Saving again without changes is a no-op and does not add activity.
	noop := save(url.Values{
		"user_id":    {"7", "8"},
		"status_7":   {"lid"},
		"function_7": {"voorzitter"},
		"title_7":    {"Voorzitter"},
		"status_8":   {"oud_lid"},
		"function_8": {""},
		"title_8":    {"Oud-lid"},
	})
	if noop.Code != http.StatusOK {
		t.Fatalf("expected 200 for no-op save, got %d: %s", noop.Code, noop.Body.String())
	}
	if len(groupUserStore.updated) != 1 {
		t.Fatalf("expected no extra updates for unchanged members, got %+v", groupUserStore.updated)
	}
	if len(activityStore.entries) != 1 {
		t.Fatalf("expected no extra activity entries for unchanged members, got %+v", activityStore.entries)
	}
	if !strings.Contains(noop.Header().Get("HX-Trigger"), "Geen wijzigingen") {
		t.Fatalf("expected no-change popup, got %q", noop.Header().Get("HX-Trigger"))
	}

	// Unknown member ids are rejected before any update is applied.
	bad := save(url.Values{
		"user_id":      {"7", "999"},
		"status_7":     {"meeloper"},
		"function_7":   {""},
		"title_7":      {"Meeloper"},
		"status_999":   {"lid"},
		"function_999": {""},
		"title_999":    {"Lid"},
	})
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "Lid niet gevonden.") {
		t.Fatalf("expected unknown member error, got %d: %s", bad.Code, bad.Body.String())
	}
	if len(groupUserStore.updated) != 1 {
		t.Fatalf("expected invalid bulk request not to apply partial updates")
	}
}

func TestAdminGroupSearchUsersExcludesExistingMembers(t *testing.T) {
	emma := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local"}
	daan := store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local"}
	groupStore := &stubAdminGroupStore{groups: []store.Group{{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie"}}}
	groupUserStore := &stubAdminGroupUserStore{members: []store.GroupUser{{GroupID: 5, UserID: 8}}}
	userStore := &stubAdminUserStore{users: []store.User{emma, daan}}
	handler := newAdminGroupTestHandler(groupStore, groupUserStore, userStore, &stubAdminActivityStore{})

	req := httptest.NewRequest(http.MethodGet, "/admin/groepen/5/leden/zoeken?q=daan", nil)
	req = withChiParams(req, map[string]string{"groupId": "5"})
	rec := httptest.NewRecorder()
	handler.SearchUsers(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Geen beschikbare leden gevonden.") || strings.Contains(body, "Daan Visser") {
		t.Fatalf("expected existing member to be excluded, got %q", body)
	}

	emptyReq := httptest.NewRequest(http.MethodGet, "/admin/groepen/5/leden/zoeken?q=", nil)
	emptyReq = withChiParams(emptyReq, map[string]string{"groupId": "5"})
	emptyRec := httptest.NewRecorder()
	handler.SearchUsers(emptyRec, emptyReq)
	if !strings.Contains(emptyRec.Body.String(), "Typ om een lid te zoeken.") {
		t.Fatalf("expected empty search hint, got %q", emptyRec.Body.String())
	}

	// Searching for a non-member returns the add action.
	groupUserStore.members = nil
	req = httptest.NewRequest(http.MethodGet, "/admin/groepen/5/leden/zoeken?q=daan", nil)
	req = withChiParams(req, map[string]string{"groupId": "5"})
	rec = httptest.NewRecorder()
	handler.SearchUsers(rec, req)
	body = rec.Body.String()
	if !strings.Contains(body, "Daan Visser") || !strings.Contains(body, `hx-post="/admin/groepen/5/leden"`) {
		t.Fatalf("expected matching non-member in results, got %q", body)
	}
}

func TestAdminGroupDeleteAndFilteredList(t *testing.T) {
	groupStore := &stubAdminGroupStore{groups: []store.Group{
		{ID: 5, Name: "Activiteitencommissie", GroupType: "commissie", Image: "/static/img/placeholder-group.png"},
		{ID: 6, Name: "Bestuur 2026", GroupType: "bestuur"},
	}}
	activityStore := &stubAdminActivityStore{}
	handler := newAdminGroupTestHandler(groupStore, &stubAdminGroupUserStore{}, &stubAdminUserStore{}, activityStore)

	// Partial list response for HTMX filtering.
	req := httptest.NewRequest(http.MethodGet, "/admin/groepen?type=commissie", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	handler.List(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<!DOCTYPE html>") || !strings.Contains(body, "Commissies") || !strings.Contains(body, "Activiteitencommissie") || strings.Contains(body, "Bestuur 2026") {
		t.Fatalf("unexpected filtered group list response: %q", body)
	}

	// Full page response includes the filters and editor.
	fullReq := httptest.NewRequest(http.MethodGet, "/admin/groepen", nil)
	fullRec := httptest.NewRecorder()
	handler.List(fullRec, fullReq)
	fullBody := fullRec.Body.String()
	if !strings.Contains(fullBody, "Groepen beheren") || !strings.Contains(fullBody, `hx-get="/admin/groepen"`) || !strings.Contains(fullBody, "Nieuwe groep") {
		t.Fatalf("expected full admin groups page")
	}

	// Delete the group.
	deleteReq := httptest.NewRequest(http.MethodDelete, "/admin/groepen/5", nil)
	deleteReq = withChiParams(deleteReq, map[string]string{"groupId": "5"})
	deleteReq = withAdminGroupUser(deleteReq, &store.User{ID: 4, FirstName: "Sanne", LastName: "Bakker"})
	deleteRec := httptest.NewRecorder()
	handler.Delete(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting group, got %d: %s", deleteRec.Code, deleteRec.Body.String())
	}
	if len(groupStore.deleted) != 1 || groupStore.deleted[0] != "5" {
		t.Fatalf("expected group 5 to be deleted, got %+v", groupStore.deleted)
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].Action != "deleted" || !strings.Contains(activityStore.entries[0].Summary, "Activiteitencommissie") {
		t.Fatalf("unexpected delete activity: %+v", activityStore.entries)
	}
	if !strings.Contains(deleteRec.Header().Get("HX-Trigger"), "Groep verwijderd") {
		t.Fatalf("expected delete popup")
	}
	if strings.Contains(deleteRec.Body.String(), "Activiteitencommissie") {
		t.Fatalf("expected deleted group not to appear in response")
	}
}

func TestAdminGroupValidateParentRejectsSelf(t *testing.T) {
	groups := []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
		{ID: 2, Name: "Activiteitencommissie", GroupType: "commissie"},
	}
	handler := &GroupHandler{}
	if got, msg := handler.validateParent("commissie", 2, "2", &groups); got != 0 || msg == "" {
		t.Fatalf("expected self-parent to be rejected, got %d %q", got, msg)
	}
	if got, msg := handler.validateParent("commissie", 2, "1", &groups); got != 1 || msg != "" {
		t.Fatalf("expected valid umbrella parent, got %d %q", got, msg)
	}
	if got, msg := handler.validateParent("overkoepelend", 1, "1", &groups); got != 0 || msg != "" {
		t.Fatalf("expected umbrella group to ignore parent, got %d %q", got, msg)
	}
}
