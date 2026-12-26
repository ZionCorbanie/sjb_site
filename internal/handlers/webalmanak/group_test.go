package webalmanak

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/geocoding"
	"sjb_site/internal/handlers/handlertest"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type stubPublicGroupStore struct {
	group        *store.Group
	parent       *store.Group
	saved        []store.Group
	savedParent  []uint
	byType       map[string][]store.Group
	jaarclubs    []store.Group
	commissies   []store.Group
	similar      []store.Group
	similarTitle string
}

func (s *stubPublicGroupStore) CreateGroup(group *store.Group) error {
	return s.SaveGroup(group, 0)
}

func (s *stubPublicGroupStore) GetGroupsByType(groupType string) (*[]store.Group, error) {
	if s.byType == nil {
		return &[]store.Group{}, nil
	}
	result := append([]store.Group(nil), s.byType[groupType]...)
	return &result, nil
}

func (s *stubPublicGroupStore) GetGroup(groupId string) (*store.Group, error) {
	if s.group == nil || groupId != strconv.FormatUint(uint64(s.group.ID), 10) {
		return nil, errors.New("not found")
	}
	found := *s.group
	return &found, nil
}

func (s *stubPublicGroupStore) GetJaarclubs(jaarlaag int) (*[]store.Group, error) {
	result := append([]store.Group(nil), s.jaarclubs...)
	return &result, nil
}

func (s *stubPublicGroupStore) GetCommissies() (*[]store.Group, error) {
	result := append([]store.Group(nil), s.commissies...)
	return &result, nil
}

func (s *stubPublicGroupStore) GetSimilarGroups(group *store.Group) (*[]store.Group, string, error) {
	result := append([]store.Group(nil), s.similar...)
	return &result, s.similarTitle, nil
}

func (s *stubPublicGroupStore) GetAllGroups() (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubPublicGroupStore) GetParentGroups() (*[]store.ParentGroup, error) {
	return &[]store.ParentGroup{}, nil
}

func (s *stubPublicGroupStore) GetParentGroup(childID uint) (*store.Group, error) {
	if s.parent == nil {
		return nil, nil
	}
	found := *s.parent
	return &found, nil
}

func (s *stubPublicGroupStore) GetChildGroups(parentID uint) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubPublicGroupStore) SaveGroup(group *store.Group, parentID uint) error {
	if group.ID == 0 {
		group.ID = 100
	}
	s.saved = append(s.saved, *group)
	s.savedParent = append(s.savedParent, parentID)
	s.group = group
	return nil
}

func (s *stubPublicGroupStore) DeleteGroup(groupId string) error {
	return nil
}

type stubPublicGroupUserStore struct {
	members    []store.GroupUser
	userGroups []store.GroupUser
	created    []store.GroupUser
	updated    []store.GroupUser
	deleted    []string
}

func (s *stubPublicGroupUserStore) AddUserToGroup(userId uint, groupId uint) error {
	return nil
}

func (s *stubPublicGroupUserStore) GetUsersByGroup(groupId string) (*[]store.User, error) {
	return &[]store.User{}, nil
}

func (s *stubPublicGroupUserStore) GetGroupsByUser(userId string) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubPublicGroupUserStore) GetGroupUserByUser(userId string) (*[]store.GroupUser, error) {
	result := append([]store.GroupUser(nil), s.userGroups...)
	return &result, nil
}

func (s *stubPublicGroupUserStore) GetGroupUserByGroup(groupId string) (*[]store.GroupUser, error) {
	result := []store.GroupUser{}
	for _, member := range s.members {
		if groupId == strconv.FormatUint(uint64(member.GroupID), 10) {
			result = append(result, member)
		}
	}
	return &result, nil
}

func (s *stubPublicGroupUserStore) GetGroupUser(groupID uint, userID uint) (*store.GroupUser, error) {
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID {
			found := member
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubPublicGroupUserStore) CreateGroupUser(member *store.GroupUser) error {
	copied := *member
	s.members = append(s.members, copied)
	s.created = append(s.created, copied)
	return nil
}

func (s *stubPublicGroupUserStore) UpdateGroupUser(member *store.GroupUser) error {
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

func (s *stubPublicGroupUserStore) DeleteGroupUser(groupID uint, userID uint) error {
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

func (s *stubPublicGroupUserStore) IsGroupChair(groupID uint, userID uint) (bool, error) {
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID && member.Function == "voorzitter" && member.Status == "lid" {
			return true, nil
		}
	}
	return false, nil
}

func (s *stubPublicGroupUserStore) IsGroupTreasurer(groupID uint, userID uint) (bool, error) {
	for _, member := range s.members {
		if member.GroupID == groupID && member.UserID == userID && member.Function == "penningmeester" && member.Status == "lid" {
			return true, nil
		}
	}
	return false, nil
}

type stubPublicUserStore struct {
	users    []store.User
	searches []string
}

func (s *stubPublicUserStore) CreateUser(username string, password string) error {
	return nil
}

func (s *stubPublicUserStore) GetUser(username string) (*store.User, error) {
	for _, user := range s.users {
		if user.Username == username {
			found := user
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubPublicUserStore) GetUserById(userId string) (*store.User, error) {
	for _, user := range s.users {
		if userId == strconv.FormatUint(uint64(user.ID), 10) {
			found := user
			return &found, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *stubPublicUserStore) SearchUsers(search string) (*[]store.User, error) {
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

func (s *stubPublicUserStore) SearchDirectory(search string) (*[]store.DirectoryEntry, error) {
	return &[]store.DirectoryEntry{}, nil
}

func (s *stubPublicUserStore) GetUsersByJaarlaag(index int) (*store.UserCohort, error) {
	return &store.UserCohort{}, nil
}

func (s *stubPublicUserStore) PatchUser(user store.User) error {
	return nil
}

func (s *stubPublicUserStore) DeleteUser(userId string) error {
	return nil
}

func publicGroupFixture() *store.Group {
	return &store.Group{
		ID:          5,
		Name:        "Activiteitencommissie",
		Prefix:      "Com",
		GroupType:   "commissie",
		StartDate:   time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local),
		Description: "Borrels en activiteiten organiseren.",
		Email:       "activiteiten@sjb.local",
		Image:       "/static/img/placeholder-group.png",
	}
}

func publicGroupRequest(method string, groupID uint, user *store.User) *http.Request {
	req := httptest.NewRequest(method, "/webalmanak/groep/5/edit", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("groupId", strconv.FormatUint(uint64(groupID), 10))
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	return req.WithContext(ctx)
}

func publicGroupMemberRequest(method string, groupID uint, userID string, user *store.User, body string) *http.Request {
	target := "/webalmanak/groep/" + strconv.FormatUint(uint64(groupID), 10) + "/leden"
	if userID != "" {
		target += "/" + userID
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("HX-Request", "true")
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("groupId", strconv.FormatUint(uint64(groupID), 10))
	if userID != "" {
		rctx.URLParams.Add("userId", userID)
	}
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	return req.WithContext(ctx)
}

func publicGroupUserSearchRequest(groupID uint, query string, user *store.User) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/webalmanak/groep/"+strconv.FormatUint(uint64(groupID), 10)+"/leden/zoeken?q="+query, nil)
	req.Header.Set("HX-Request", "true")
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("groupId", strconv.FormatUint(uint64(groupID), 10))
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	return req.WithContext(ctx)
}

func groupMultipartRequest(t *testing.T, method string, target string, fields map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(method, target, &body)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("groupId", "5")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("HX-Request", "true")
	return req
}

func TestGroupEditAuthorizationUsesChairRole(t *testing.T) {
	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid"}
	member := &store.User{ID: 8, FirstName: "Daan", LastName: "Visser", UserType: "lid"}
	formerChair := &store.User{ID: 9, FirstName: "Oud", LastName: "Voorzitter", UserType: "lid"}
	admin := &store.User{ID: 1, FirstName: "Beheerder", LastName: "Sint Jansbrug", UserType: "admin"}
	groupStore := &stubPublicGroupStore{group: publicGroupFixture()}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{
		{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter"},
		{GroupID: 5, UserID: 8, Status: "lid"},
		{GroupID: 5, UserID: 9, Status: "oud_lid", Function: "voorzitter"},
	}}
	handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: groupUserStore})

	for _, tc := range []struct {
		name       string
		user       *store.User
		wantStatus int
	}{
		{"chair allowed", chair, http.StatusOK},
		{"regular member forbidden", member, http.StatusForbidden},
		{"former chair forbidden", formerChair, http.StatusForbidden},
		{"admin allowed", admin, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := publicGroupRequest(http.MethodGet, 5, tc.user)
			rec := httptest.NewRecorder()
			handler.Edit(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if tc.wantStatus == http.StatusOK {
				body := rec.Body.String()
				if !strings.Contains(body, `hx-patch="/webalmanak/groep/5/edit"`) || !strings.Contains(body, "Groep bewerken") {
					t.Fatalf("expected group edit form, got %q", body)
				}
				if !strings.Contains(body, `id="group-members"`) || !strings.Contains(body, `hx-get="/webalmanak/groep/5/leden/zoeken"`) {
					t.Fatalf("expected full-page group edit with member management, got %q", body)
				}
			}
		})
	}
}

func TestGroupUpdateByChairPreservesStructure(t *testing.T) {
	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid"}
	group := publicGroupFixture()
	debtor := uint(601)
	group.DebtorNumber = &debtor
	groupStore := &stubPublicGroupStore{
		group:  group,
		parent: &store.Group{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
	}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter"}}}
	activityStore := &handlertest.ActivityStore{}
	handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: groupUserStore, ActivityStore: activityStore})

	req := groupMultipartRequest(t, http.MethodPatch, "/webalmanak/groep/5/edit", map[string]string{
		"name":        "Stiekem",
		"prefix":      "Hack",
		"start_date":  "2027-01-01",
		"end_date":    "2028-01-01",
		"group_type":  "overkoepelend",
		"parent_id":   "0",
		"email":       "nieuw@sjb.local",
		"website":     "https://sjb.local/activiteiten",
		"description": "Bijgewerkte omschrijving",
	})
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, chair))
	rec := httptest.NewRecorder()
	handler.Update(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 {
		t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
	}
	saved := groupStore.saved[0]
	if saved.ID != 5 || saved.Name != "Activiteitencommissie" || saved.Prefix != "Com" || saved.GroupType != "commissie" {
		t.Fatalf("expected chair update to preserve name, prefix and type, got %+v", saved)
	}
	if saved.Email != "nieuw@sjb.local" || saved.Website != "https://sjb.local/activiteiten" || saved.Description != "Bijgewerkte omschrijving" {
		t.Fatalf("unexpected updated details: %+v", saved)
	}
	if saved.StartDate.Format("2006-01-02") != "2026-09-01" || !saved.EndDate.IsZero() {
		t.Fatalf("expected chair update to preserve dates, got %+v", saved)
	}
	if saved.Image != "/static/img/placeholder-group.png" {
		t.Fatalf("expected old image to be preserved, got %q", saved.Image)
	}
	if saved.DebtorNumber == nil || *saved.DebtorNumber != 601 {
		t.Fatalf("expected debtor number to be preserved, got %+v", saved.DebtorNumber)
	}
	if len(groupStore.savedParent) != 1 || groupStore.savedParent[0] != 1 {
		t.Fatalf("expected existing parent group to be preserved, got %+v", groupStore.savedParent)
	}
	if len(activityStore.Entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %d", len(activityStore.Entries))
	}
	entry := activityStore.Entries[0]
	if entry.EntityType != "group" || entry.Action != "updated" || entry.EntityID != 5 || !strings.Contains(entry.Summary, "Activiteitencommissie") {
		t.Fatalf("unexpected activity entry: %+v", entry)
	}
	if redirect := rec.Header().Get("HX-Redirect"); redirect != "/webalmanak/groep/5" {
		t.Fatalf("expected redirect to group, got %q", redirect)
	}
	if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Groep aangepast") {
		t.Fatalf("expected popup trigger, got %q", trigger)
	}
}

func TestGroupUpdateByNonChairForbiddenAndValidation(t *testing.T) {
	member := &store.User{ID: 8, FirstName: "Daan", LastName: "Visser", UserType: "lid"}
	groupStore := &stubPublicGroupStore{group: publicGroupFixture()}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{{GroupID: 5, UserID: 8, Status: "lid"}}}
	handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: groupUserStore, ActivityStore: &handlertest.ActivityStore{}})

	req := groupMultipartRequest(t, http.MethodPatch, "/webalmanak/groep/5/edit", map[string]string{
		"name":       "Stiekem",
		"start_date": "2026-09-01",
	})
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, member))
	rec := httptest.NewRecorder()
	handler.Update(rec, req)
	if rec.Code != http.StatusForbidden || len(groupStore.saved) != 0 {
		t.Fatalf("expected forbidden and no save, got %d and %+v", rec.Code, groupStore.saved)
	}

	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid"}
	groupUserStore.members = append(groupUserStore.members, store.GroupUser{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter"})
	for _, tc := range []struct {
		name   string
		fields map[string]string
		want   string
	}{
		{"email too long", map[string]string{"email": strings.Repeat("a", 256)}, "Het e-mailadres mag maximaal 255 tekens bevatten."},
		{"website too long", map[string]string{"website": "https://" + strings.Repeat("a", 250)}, "De website mag maximaal 255 tekens bevatten."},
		{"description too long", map[string]string{"description": strings.Repeat("a", 2049)}, "De beschrijving mag maximaal 2048 tekens bevatten."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			badReq := groupMultipartRequest(t, http.MethodPatch, "/webalmanak/groep/5/edit", tc.fields)
			badReq = badReq.WithContext(context.WithValue(badReq.Context(), middleware.UserKey, chair))
			badRec := httptest.NewRecorder()
			handler.Update(badRec, badReq)
			if badRec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", badRec.Code, badRec.Body.String())
			}
			body := badRec.Body.String()
			if !strings.Contains(body, tc.want) || !strings.Contains(body, `id="group-edit-error"`) || !strings.Contains(body, `role="alert"`) {
				t.Fatalf("expected validation error %q, got %q", tc.want, body)
			}
			if len(groupStore.saved) != 0 {
				t.Fatalf("expected validation errors not to save")
			}
		})
	}
}

func TestGroupShowUsesChairRoleForEditLink(t *testing.T) {
	groupStore := &stubPublicGroupStore{group: publicGroupFixture()}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{
		{
			GroupID:  5,
			UserID:   7,
			Status:   "lid",
			Title:    "Voorzitter",
			Function: "voorzitter",
			User:     store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Image: "/static/img/placeholder-150x150.png"},
		},
		{
			GroupID: 5,
			UserID:  8,
			Status:  "lid",
			Title:   "Lid",
			User:    store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Image: "/static/img/placeholder-150x150.png"},
		},
	}}
	handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: groupUserStore})

	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid"}
	member := &store.User{ID: 8, FirstName: "Daan", LastName: "Visser", UserType: "lid"}
	admin := &store.User{ID: 1, FirstName: "Beheerder", LastName: "Sint Jansbrug", UserType: "admin"}

	cases := []struct {
		name     string
		user     *store.User
		wantEdit bool
	}{
		{"chair sees edit link", chair, true},
		{"member does not see edit link", member, false},
		{"admin sees edit link", admin, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := publicGroupRequest(http.MethodGet, 5, tc.user)
			rec := httptest.NewRecorder()
			handler.Show(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			hasEdit := strings.Contains(rec.Body.String(), `href="/webalmanak/groep/5/edit"`)
			if hasEdit != tc.wantEdit {
				t.Fatalf("expected edit link=%v, got %v", tc.wantEdit, hasEdit)
			}
		})
	}
}

func TestGroupMemberManagementByChairAndActivityLogging(t *testing.T) {
	emma := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", Email: "emma@sjb.local", Image: "/static/uploads/user/emma.jpg"}
	daan := store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local", Image: "/static/uploads/user/daan.jpg"}
	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", UserType: "lid"}
	groupStore := &stubPublicGroupStore{group: publicGroupFixture()}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{{
		GroupID:  5,
		UserID:   7,
		Status:   "lid",
		Title:    "Voorzitter",
		Function: "voorzitter",
		User:     emma,
	}}}
	userStore := &stubPublicUserStore{users: []store.User{emma, daan}}
	activityStore := &handlertest.ActivityStore{}
	handler := NewGroupHandler(GroupHandlerParams{
		GroupStore:     groupStore,
		GroupUserStore: groupUserStore,
		UserStore:      userStore,
		ActivityStore:  activityStore,
	})

	// Full edit page shows data and members with avatars.
	editRec := httptest.NewRecorder()
	handler.Edit(editRec, publicGroupRequest(http.MethodGet, 5, chair))
	if editRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", editRec.Code, editRec.Body.String())
	}
	editBody := editRec.Body.String()
	for _, want := range []string{"Groepgegevens", "Leden en rollen", "Leden opslaan", "Emma Smit", "emma.smit", "/static/uploads/user/emma.jpg", `hx-get="/webalmanak/groep/5/leden/zoeken"`, `hx-patch="/webalmanak/groep/5/leden"`, `id="group-members-form"`, `name="status_7"`, `name="function_7"`, `name="title_7"`} {
		if !strings.Contains(editBody, want) {
			t.Fatalf("expected %q in chair edit page, got %q", want, editBody)
		}
	}

	// Search finds a non-member and excludes existing members.
	searchRec := httptest.NewRecorder()
	handler.SearchUsers(searchRec, publicGroupUserSearchRequest(5, "daan", chair))
	if searchRec.Code != http.StatusOK {
		t.Fatalf("expected 200 searching users, got %d: %s", searchRec.Code, searchRec.Body.String())
	}
	searchBody := searchRec.Body.String()
	for _, want := range []string{"Daan Visser", "/static/uploads/user/daan.jpg", `hx-post="/webalmanak/groep/5/leden"`, `hx-vals="{&#34;user_id&#34;:8}"`} {
		if !strings.Contains(searchBody, want) {
			t.Fatalf("expected %q in public member search results, got %q", want, searchBody)
		}
	}
	existingRec := httptest.NewRecorder()
	handler.SearchUsers(existingRec, publicGroupUserSearchRequest(5, "emma", chair))
	if !strings.Contains(existingRec.Body.String(), "Geen beschikbare leden gevonden.") {
		t.Fatalf("expected existing member to be excluded, got %q", existingRec.Body.String())
	}
	emptyRec := httptest.NewRecorder()
	handler.SearchUsers(emptyRec, publicGroupUserSearchRequest(5, "", chair))
	if !strings.Contains(emptyRec.Body.String(), "Typ om een lid te zoeken.") {
		t.Fatalf("expected empty search hint, got %q", emptyRec.Body.String())
	}

	// Invalid member id is rejected.
	badAddRec := httptest.NewRecorder()
	handler.AddMember(badAddRec, publicGroupMemberRequest(http.MethodPost, 5, "", chair, "user_id=abc"))
	if badAddRec.Code != http.StatusBadRequest || !strings.Contains(badAddRec.Body.String(), "Kies een geldig lid.") || !strings.Contains(badAddRec.Body.String(), `id="group-members-error"`) {
		t.Fatalf("expected invalid member id error, got %d: %s", badAddRec.Code, badAddRec.Body.String())
	}

	// Add a member as chair.
	addRec := httptest.NewRecorder()
	handler.AddMember(addRec, publicGroupMemberRequest(http.MethodPost, 5, "", chair, "user_id=8"))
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
		t.Fatalf("expected add member popup trigger, got %q", addRec.Header().Get("HX-Trigger"))
	}
	if !strings.Contains(addRec.Body.String(), `id="group-members"`) {
		t.Fatalf("expected member panel in add response, got %q", addRec.Body.String())
	}
	if len(activityStore.Entries) != 1 || activityStore.Entries[0].Action != "member_added" || !strings.Contains(activityStore.Entries[0].Summary, "Daan Visser") {
		t.Fatalf("unexpected activity after adding member: %+v", activityStore.Entries)
	}

	// Duplicate add is rejected.
	dupRec := httptest.NewRecorder()
	handler.AddMember(dupRec, publicGroupMemberRequest(http.MethodPost, 5, "", chair, "user_id=8"))
	if dupRec.Code != http.StatusBadRequest || !strings.Contains(dupRec.Body.String(), "Dit lid is al aan deze groep gekoppeld.") {
		t.Fatalf("expected duplicate member error, got %d: %s", dupRec.Code, dupRec.Body.String())
	}
	if len(groupUserStore.created) != 1 {
		t.Fatalf("expected duplicate add not to create another membership")
	}

	// Mimic GORM preloading the user when the membership is fetched later.
	for i := range groupUserStore.members {
		if groupUserStore.members[i].UserID == 8 {
			groupUserStore.members[i].User = daan
		}
	}

	// Save the member list as chair (Emma unchanged; Daan becomes meeloper).
	updateForm := url.Values{
		"user_id":    {"7", "8"},
		"status_7":   {"lid"},
		"function_7": {"voorzitter"},
		"title_7":    {"Voorzitter"},
		"status_8":   {"meeloper"},
		"function_8": {"voorzitter"},
		"title_8":    {"Voorzitter"},
	}
	updateRec := httptest.NewRecorder()
	handler.UpdateMembers(updateRec, publicGroupMemberRequest(http.MethodPatch, 5, "", chair, updateForm.Encode()))
	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating members, got %d: %s", updateRec.Code, updateRec.Body.String())
	}
	if len(groupUserStore.updated) != 1 {
		t.Fatalf("expected only changed member to be updated, got %d", len(groupUserStore.updated))
	}
	updated := groupUserStore.updated[0]
	if updated.Function != "voorzitter" || updated.Status != "meeloper" || updated.Title != "Voorzitter" {
		t.Fatalf("unexpected updated member: %+v", updated)
	}
	if !strings.Contains(updateRec.Header().Get("HX-Trigger"), "Leden opgeslagen") {
		t.Fatalf("expected bulk member save popup trigger")
	}
	if !strings.Contains(updateRec.Body.String(), `value="voorzitter"`) || !strings.Contains(updateRec.Body.String(), `value="Voorzitter"`) {
		t.Fatalf("expected updated role and title in response, got %q", updateRec.Body.String())
	}
	if !strings.Contains(updateRec.Body.String(), `>Meelopers</h4>`) || !strings.Contains(updateRec.Body.String(), "grayscale opacity-75") {
		t.Fatalf("expected meeloper section with muted avatar in response, got %q", updateRec.Body.String())
	}
	if len(activityStore.Entries) != 2 || activityStore.Entries[1].Action != "member_updated" || !strings.Contains(activityStore.Entries[1].Summary, "Daan Visser") {
		t.Fatalf("unexpected activity after updating member: %+v", activityStore.Entries)
	}

	// Invalid role is rejected without saving anything.
	badForm := url.Values{
		"user_id":    {"8"},
		"status_8":   {"meeloper"},
		"function_8": {"koning"},
		"title_8":    {"Voorzitter"},
	}
	badUpdateRec := httptest.NewRecorder()
	handler.UpdateMembers(badUpdateRec, publicGroupMemberRequest(http.MethodPatch, 5, "", chair, badForm.Encode()))
	if badUpdateRec.Code != http.StatusBadRequest || !strings.Contains(badUpdateRec.Body.String(), "Kies een geldige rol.") {
		t.Fatalf("expected invalid role error, got %d: %s", badUpdateRec.Code, badUpdateRec.Body.String())
	}
	if len(groupUserStore.updated) != 1 {
		t.Fatalf("expected no update for invalid role")
	}

	// Remove the member as chair.
	deleteRec := httptest.NewRecorder()
	handler.DeleteMember(deleteRec, publicGroupMemberRequest(http.MethodDelete, 5, "8", chair, ""))
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting member, got %d: %s", deleteRec.Code, deleteRec.Body.String())
	}
	if len(groupUserStore.deleted) != 1 || groupUserStore.deleted[0] != "5:8" {
		t.Fatalf("unexpected deleted memberships: %+v", groupUserStore.deleted)
	}
	if strings.Contains(deleteRec.Body.String(), "Daan Visser") {
		t.Fatalf("expected removed member not to appear in response")
	}
	if !strings.Contains(deleteRec.Header().Get("HX-Trigger"), "Lid verwijderd") {
		t.Fatalf("expected remove member popup trigger")
	}
	if len(activityStore.Entries) != 3 || activityStore.Entries[2].Action != "member_removed" || !strings.Contains(activityStore.Entries[2].Summary, "Daan Visser") {
		t.Fatalf("unexpected activity after removing member: %+v", activityStore.Entries)
	}
}

func TestGroupMemberEndpointsForbiddenForNonChair(t *testing.T) {
	member := &store.User{ID: 8, FirstName: "Daan", LastName: "Visser", UserType: "lid"}
	outsider := &store.User{ID: 9, FirstName: "Geen", LastName: "Lid", UserType: "lid"}
	groupStore := &stubPublicGroupStore{group: publicGroupFixture()}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{
		{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter", User: store.User{ID: 7, FirstName: "Emma", LastName: "Smit"}},
		{GroupID: 5, UserID: 8, Status: "lid", User: *member},
	}}
	userStore := &stubPublicUserStore{users: []store.User{*member, *outsider}}
	activityStore := &handlertest.ActivityStore{}
	handler := NewGroupHandler(GroupHandlerParams{
		GroupStore:     groupStore,
		GroupUserStore: groupUserStore,
		UserStore:      userStore,
		ActivityStore:  activityStore,
	})

	cases := []struct {
		name string
		req  *http.Request
		call func(http.ResponseWriter, *http.Request)
	}{
		{"search as member", publicGroupUserSearchRequest(5, "daan", member), handler.SearchUsers},
		{"search as outsider", publicGroupUserSearchRequest(5, "daan", outsider), handler.SearchUsers},
		{"add as member", publicGroupMemberRequest(http.MethodPost, 5, "", member, "user_id=9"), handler.AddMember},
		{"update as member", publicGroupMemberRequest(http.MethodPatch, 5, "", member, "user_id=8&status_8=lid&function_8=voorzitter&title_8=Voorzitter"), handler.UpdateMembers},
		{"delete as member", publicGroupMemberRequest(http.MethodDelete, 5, "8", member, ""), handler.DeleteMember},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.call(rec, tc.req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
	if len(groupUserStore.created) != 0 || len(groupUserStore.updated) != 0 || len(groupUserStore.deleted) != 0 {
		t.Fatalf("expected no member mutations for forbidden requests: created=%+v updated=%+v deleted=%+v", groupUserStore.created, groupUserStore.updated, groupUserStore.deleted)
	}
	if len(activityStore.Entries) != 0 {
		t.Fatalf("expected no activity entries for forbidden requests, got %+v", activityStore.Entries)
	}
}

func TestParseGroupDetailsValidation(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name=+Groep+&prefix=+J.C.+&start_date=2026-09-01&email=+a%40b.nl+&website=+https%3A%2F%2Fsjb.local+&description=+Omschrijving+"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := req.ParseForm(); err != nil {
		t.Fatalf("parse form: %v", err)
	}
	details, err := ParseGroupDetails(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if details.Name != "Groep" || details.Prefix != "J.C." || details.Email != "a@b.nl" || details.Website != "https://sjb.local" || details.Description != "Omschrijving" {
		t.Fatalf("expected trimmed details, got %+v", details)
	}
	if details.StartDate.Format("2006-01-02") != "2026-09-01" || !details.EndDate.IsZero() {
		t.Fatalf("unexpected parsed dates: %+v", details)
	}

	longPrefixReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name=Groep&prefix="+strings.Repeat("a", 21)+"&start_date=2026-09-01"))
	longPrefixReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := ParseGroupDetails(longPrefixReq); err == nil || err.Error() != "De prefix mag maximaal 20 tekens bevatten." {
		t.Fatalf("expected prefix length validation error, got %v", err)
	}
}

func publicGroupListRequest(groupType string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/webalmanak/"+groupType, nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("groupType", groupType)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func publicJaarclubsRequest(jaarlaag string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/webalmanak/jaarclubs/"+jaarlaag, nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("jaarlaag", jaarlaag)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestPublicGroupRoutesFilterHiddenAndExtraGroups(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	visible := store.Group{ID: 5, Name: "Zichtbare Commissie", GroupType: "commissie", StartDate: start}
	hidden := store.Group{ID: 6, Name: "Geheime Commissie", GroupType: "commissie", Hidden: true, StartDate: start}
	extra := store.Group{ID: 7, Name: "Persoonlijke BEER", GroupType: "extra", Hidden: true, StartDate: start}

	t.Run("list filters hidden and extra", func(t *testing.T) {
		groupStore := &stubPublicGroupStore{byType: map[string][]store.Group{
			"commissie": {visible, hidden, extra},
		}}
		handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: &stubPublicGroupUserStore{}})
		rec := httptest.NewRecorder()
		handler.List(rec, publicGroupListRequest("commissie"))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Zichtbare Commissie") {
			t.Fatalf("expected visible group in list, got %q", body)
		}
		for _, forbidden := range []string{"Geheime Commissie", "Persoonlijke BEER"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("did not expect %q in public group list", forbidden)
			}
		}
	})

	for _, tc := range []struct {
		name  string
		group store.Group
	}{
		{"hidden group", hidden},
		{"extra group", extra},
	} {
		t.Run(tc.name+" show and edit are not found", func(t *testing.T) {
			group := tc.group
			groupStore := &stubPublicGroupStore{group: &group}
			handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: &stubPublicGroupUserStore{}})
			admin := &store.User{ID: 1, FirstName: "Beheerder", LastName: "Sint Jansbrug", UserType: "admin"}

			showRec := httptest.NewRecorder()
			handler.Show(showRec, publicGroupRequest(http.MethodGet, group.ID, admin))
			if showRec.Code != http.StatusNotFound {
				t.Fatalf("expected 404 showing %s, got %d", tc.name, showRec.Code)
			}

			editRec := httptest.NewRecorder()
			handler.Edit(editRec, publicGroupRequest(http.MethodGet, group.ID, admin))
			if editRec.Code != http.StatusNotFound {
				t.Fatalf("expected 404 editing %s, got %d", tc.name, editRec.Code)
			}
		})
	}

	t.Run("similar groups filter hidden and extra", func(t *testing.T) {
		groupStore := &stubPublicGroupStore{
			group:        &visible,
			similar:      []store.Group{hidden, extra, {ID: 8, Name: "Zustercommissie", GroupType: "commissie", StartDate: start}},
			similarTitle: "Commissies",
		}
		handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: &stubPublicGroupUserStore{}})
		rec := httptest.NewRecorder()
		handler.Show(rec, publicGroupRequest(http.MethodGet, visible.ID, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Zustercommissie") {
			t.Fatalf("expected visible similar group, got %q", body)
		}
		for _, forbidden := range []string{"Geheime Commissie", "Persoonlijke BEER"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("did not expect %q in similar groups sidebar", forbidden)
			}
		}
	})
}

func TestPublicJaarclubsAndCommissiesFilterHiddenAndExtra(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	visible := store.Group{ID: 5, Name: "Zichtbare Jaarclub", GroupType: "jaarclub", StartDate: start}
	hidden := store.Group{ID: 6, Name: "Geheime Jaarclub", GroupType: "jaarclub", Hidden: true, StartDate: start}
	extra := store.Group{ID: 7, Name: "Persoonlijke BEER", GroupType: "extra", StartDate: start}
	groupStore := &stubPublicGroupStore{
		jaarclubs:  []store.Group{visible, hidden, extra},
		commissies: []store.Group{visible, hidden, extra},
	}

	commissiesRec := httptest.NewRecorder()
	NewCommissiesHandler(GetCommissiesHandlerParams{GroupStore: groupStore}).ServeHTTP(commissiesRec, httptest.NewRequest(http.MethodGet, "/webalmanak/commissies", nil))
	if commissiesRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", commissiesRec.Code, commissiesRec.Body.String())
	}
	commissiesBody := commissiesRec.Body.String()
	if !strings.Contains(commissiesBody, "Zichtbare Jaarclub") {
		t.Fatalf("expected visible group in commissies page, got %q", commissiesBody)
	}
	for _, forbidden := range []string{"Geheime Jaarclub", "Persoonlijke BEER"} {
		if strings.Contains(commissiesBody, forbidden) {
			t.Fatalf("did not expect %q in commissies page", forbidden)
		}
	}

	jaarclubsRec := httptest.NewRecorder()
	NewJaarclubsHandler(GetJaarclubsHandlerParams{GroupStore: groupStore}).ServeHTTP(jaarclubsRec, publicJaarclubsRequest("0"))
	if jaarclubsRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", jaarclubsRec.Code, jaarclubsRec.Body.String())
	}
	jaarclubsBody := jaarclubsRec.Body.String()
	if !strings.Contains(jaarclubsBody, "Zichtbare Jaarclub") {
		t.Fatalf("expected visible group in jaarclubs page, got %q", jaarclubsBody)
	}
	for _, forbidden := range []string{"Geheime Jaarclub", "Persoonlijke BEER"} {
		if strings.Contains(jaarclubsBody, forbidden) {
			t.Fatalf("did not expect %q in jaarclubs page", forbidden)
		}
	}
}

func TestGroupUpdateByChairUpdatesHouseAddressAndPreservesAmbassadorFlag(t *testing.T) {
	lat, lon := 52.0083, 4.3583
	group := publicGroupFixture()
	group.GroupType = "huis"
	group.House = &store.House{
		GroupID:         5,
		AmbassadorHouse: true,
		PostalCode:      "2611 BC",
		Street:          "Oude Delft",
		HouseNumber:     "71B",
		Latitude:        &lat,
		Longitude:       &lon,
	}
	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid"}
	groupStore := &stubPublicGroupStore{group: group}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter"}}}
	geocoder := &stubGeocoder{coord: geocoding.Coordinates{Latitude: 52.0094827, Longitude: 4.3579335}}
	handler := NewGroupHandler(GroupHandlerParams{
		GroupStore:     groupStore,
		GroupUserStore: groupUserStore,
		ActivityStore:  &handlertest.ActivityStore{},
		Geocoder:       geocoder,
	})

	req := groupMultipartRequest(t, http.MethodPatch, "/webalmanak/groep/5/edit", map[string]string{
		"email":        "huis@sjb.local",
		"website":      "https://sjb.local/huis",
		"description":  "Bijgewerkt huis",
		"postal_code":  "2611 cd",
		"street":       "Oude Delft",
		"house_number": "54",
	})
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, chair))
	rec := httptest.NewRecorder()
	handler.Update(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(groupStore.saved) != 1 {
		t.Fatalf("expected 1 saved group, got %d", len(groupStore.saved))
	}
	saved := groupStore.saved[0]
	if saved.House == nil || !saved.House.AmbassadorHouse || saved.House.PostalCode != "2611 CD" || saved.House.Street != "Oude Delft" || saved.House.HouseNumber != "54" {
		t.Fatalf("unexpected updated house details: %+v", saved.House)
	}
	if saved.House.Latitude == nil || *saved.House.Latitude != 52.0094827 || saved.House.Longitude == nil || *saved.House.Longitude != 4.3579335 {
		t.Fatalf("unexpected updated house coordinates: %+v", saved.House)
	}
	if len(geocoder.calls) != 1 {
		t.Fatalf("expected 1 geocoder call, got %+v", geocoder.calls)
	}
}
