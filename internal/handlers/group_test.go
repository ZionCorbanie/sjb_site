package handlers

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type stubPublicGroupStore struct {
	group       *store.Group
	parent      *store.Group
	saved       []store.Group
	savedParent []uint
}

func (s *stubPublicGroupStore) CreateGroup(group *store.Group) error {
	return s.SaveGroup(group, 0)
}

func (s *stubPublicGroupStore) GetGroupsByType(groupType string) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubPublicGroupStore) GetGroup(groupId string) (*store.Group, error) {
	if s.group == nil || groupId != strconv.FormatUint(uint64(s.group.ID), 10) {
		return nil, errors.New("not found")
	}
	found := *s.group
	return &found, nil
}

func (s *stubPublicGroupStore) GetJaarclubs(jaarlaag int) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubPublicGroupStore) GetCommissies() (*[]store.Group, error) {
	return &[]store.Group{}, nil
}

func (s *stubPublicGroupStore) GetSimilarGroups(group *store.Group) (*[]store.Group, string, error) {
	return &[]store.Group{}, "", nil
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
	members []store.GroupUser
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
	return &[]store.GroupUser{}, nil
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
	return nil
}

func (s *stubPublicGroupUserStore) UpdateGroupUser(member *store.GroupUser) error {
	return nil
}

func (s *stubPublicGroupUserStore) DeleteGroupUser(groupID uint, userID uint) error {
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

func publicGroupFixture() *store.Group {
	return &store.Group{
		ID:          5,
		Name:        "Activiteitencommissie",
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
			}
		})
	}
}

func TestGroupUpdateByChairPreservesStructure(t *testing.T) {
	chair := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid"}
	groupStore := &stubPublicGroupStore{
		group:  publicGroupFixture(),
		parent: &store.Group{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
	}
	groupUserStore := &stubPublicGroupUserStore{members: []store.GroupUser{{GroupID: 5, UserID: 7, Status: "lid", Function: "voorzitter"}}}
	activityStore := &stubActivityStore{}
	handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: groupUserStore, ActivityStore: activityStore})

	req := groupMultipartRequest(t, http.MethodPatch, "/webalmanak/groep/5/edit", map[string]string{
		"name":        "Activiteitencommissie 2026",
		"start_date":  "2026-09-01",
		"end_date":    "2027-09-01",
		"email":       "nieuw@sjb.local",
		"website":     "https://sjb.local/activiteiten",
		"description": "Bijgewerkte omschrijving",
		"group_type":  "overkoepelend",
		"parent_id":   "0",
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
	if saved.ID != 5 || saved.Name != "Activiteitencommissie 2026" || saved.GroupType != "commissie" {
		t.Fatalf("unexpected saved group: %+v", saved)
	}
	if saved.Email != "nieuw@sjb.local" || saved.Description != "Bijgewerkte omschrijving" {
		t.Fatalf("unexpected updated details: %+v", saved)
	}
	if saved.EndDate.Format("2006-01-02") != "2027-09-01" {
		t.Fatalf("unexpected end date: %v", saved.EndDate)
	}
	if saved.Image != "/static/img/placeholder-group.png" {
		t.Fatalf("expected old image to be preserved, got %q", saved.Image)
	}
	if len(groupStore.savedParent) != 1 || groupStore.savedParent[0] != 1 {
		t.Fatalf("expected existing parent group to be preserved, got %+v", groupStore.savedParent)
	}
	if len(activityStore.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %d", len(activityStore.entries))
	}
	entry := activityStore.entries[0]
	if entry.EntityType != "group" || entry.Action != "updated" || entry.EntityID != 5 || !strings.Contains(entry.Summary, "Activiteitencommissie 2026") {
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
	handler := NewGroupHandler(GroupHandlerParams{GroupStore: groupStore, GroupUserStore: groupUserStore, ActivityStore: &stubActivityStore{}})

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
		{"missing name", map[string]string{"name": "", "start_date": "2026-09-01"}, "Vul een naam voor de groep in."},
		{"bad start", map[string]string{"name": "Test", "start_date": "morgen"}, "Kies een geldige startdatum."},
		{"bad end", map[string]string{"name": "Test", "start_date": "2026-09-01", "end_date": "2027-09-01"}, ""},
		{"end before start", map[string]string{"name": "Test", "start_date": "2026-09-10", "end_date": "2026-09-01"}, "De einddatum mag niet voor de startdatum liggen."},
	} {
		if tc.name == "bad end" {
			continue
		}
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

func TestParseGroupDetailsValidation(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("name=+Groep+&start_date=2026-09-01&email=+a%40b.nl+&website=+https%3A%2F%2Fsjb.local+&description=+Omschrijving+"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := req.ParseForm(); err != nil {
		t.Fatalf("parse form: %v", err)
	}
	details, err := ParseGroupDetails(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if details.Name != "Groep" || details.Email != "a@b.nl" || details.Website != "https://sjb.local" || details.Description != "Omschrijving" {
		t.Fatalf("expected trimmed details, got %+v", details)
	}
	if details.StartDate.Format("2006-01-02") != "2026-09-01" || !details.EndDate.IsZero() {
		t.Fatalf("unexpected parsed dates: %+v", details)
	}
}
