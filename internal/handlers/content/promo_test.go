package content

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type promoTestStore struct {
	promos    []store.Promo
	active    []store.Promo
	activeErr error
}

func (s *promoTestStore) SavePromo(*store.Promo) error { return nil }
func (s *promoTestStore) GetActivePromos() (*[]store.Promo, error) {
	if s.activeErr != nil {
		return nil, s.activeErr
	}
	list := append([]store.Promo(nil), s.active...)
	return &list, nil
}
func (s *promoTestStore) GetAllPromos() (*[]store.Promo, error) {
	list := append([]store.Promo(nil), s.promos...)
	return &list, nil
}
func (s *promoTestStore) GetPromo(promoID string) (*store.Promo, error) {
	for i := range s.promos {
		if strconv.FormatUint(uint64(s.promos[i].ID), 10) == promoID {
			promo := s.promos[i]
			return &promo, nil
		}
	}
	return nil, errors.New("not found")
}
func (s *promoTestStore) PatchPromo(store.Promo) error { return nil }
func (s *promoTestStore) DeletePromo(string) error     { return nil }
func (s *promoTestStore) DeleteInactivePromos() error  { return nil }

type promoTestCommentStore struct {
	comments  []store.PromoComment
	nextID    uint
	created   []store.PromoComment
	deleted   []string
	createErr error
	listErr   error
}

func (s *promoTestCommentStore) CreatePromoComment(comment *store.PromoComment) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.nextID++
	comment.ID = s.nextID
	s.comments = append(s.comments, *comment)
	s.created = append(s.created, *comment)
	return nil
}

func (s *promoTestCommentStore) GetPromoComments(promoID string) (*[]store.PromoComment, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	comments := []store.PromoComment{}
	for _, comment := range s.comments {
		if strconv.FormatUint(uint64(comment.PromoID), 10) == promoID {
			comments = append(comments, comment)
		}
	}
	return &comments, nil
}

func (s *promoTestCommentStore) GetPromoComment(commentID string) (*store.PromoComment, error) {
	for i := range s.comments {
		if strconv.FormatUint(uint64(s.comments[i].ID), 10) == commentID {
			comment := s.comments[i]
			return &comment, nil
		}
	}
	return nil, errors.New("not found")
}

func (s *promoTestCommentStore) DeletePromoComment(commentID string) error {
	id, err := strconv.ParseUint(commentID, 10, 64)
	if err != nil {
		return errors.New("invalid comment id")
	}
	kept := make([]store.PromoComment, 0, len(s.comments))
	found := false
	for _, comment := range s.comments {
		if comment.ID == uint(id) {
			found = true
			continue
		}
		kept = append(kept, comment)
	}
	if !found {
		return errors.New("not found")
	}
	s.comments = kept
	s.deleted = append(s.deleted, commentID)
	return nil
}

type promoTestActivityStore struct {
	entries []store.ActivityLog
}

func (s *promoTestActivityStore) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}
func (s *promoTestActivityStore) GetActivities(store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return nil, 0, nil
}
func (s *promoTestActivityStore) GetRecentActivities(int) (*[]store.ActivityLog, error) {
	return nil, nil
}

func promoRequest(method, target string, form url.Values, params map[string]string, user *store.User) *http.Request {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	ctx := req.Context()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	rctx := chi.NewRouteContext()
	for key, value := range params {
		rctx.URLParams.Add(key, value)
	}
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	return req.WithContext(ctx)
}

func TestPromoShowRendersAllActivePromos(t *testing.T) {
	promoStore := &promoTestStore{active: []store.Promo{
		{ID: 1, Title: "Borreltijd!", Image: "/static/img/borrel.jpg"},
		{ID: 2, Title: "Lustrumfeest", Image: "/static/img/lustrum.jpg"},
	}}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore})

	rec := httptest.NewRecorder()
	handler.Show(rec, promoRequest(http.MethodGet, "/promo", nil, nil, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"data-promo-carousel",
		"data-promo-track",
		"overflow-x-auto",
		"Borreltijd!",
		"Lustrumfeest",
		`hx-get="/promo/1"`,
		`hx-get="/promo/2"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in promo widget, got %s", want, body)
		}
	}
}

func TestPromoShowRendersErrorStateOnStoreError(t *testing.T) {
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: &promoTestStore{activeErr: errors.New("database down")}})
	rec := httptest.NewRecorder()
	handler.Show(rec, promoRequest(http.MethodGet, "/promo", nil, nil, nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	for _, want := range []string{"Promoties konden niet worden geladen.", `hx-get="/promo"`, `hx-target="#prikbord"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("expected %q in promo error response, got %s", want, rec.Body.String())
		}
	}
}

var promoSlideLinkPattern = regexp.MustCompile(`data-promo-slide[^>]*hx-get="/promo/(\d+)"`)

func TestPromoShowShufflesPromosSoFirstPromoVaries(t *testing.T) {
	promoStore := &promoTestStore{active: []store.Promo{
		{ID: 1, Title: "Borreltijd!", Image: "/static/img/borrel.jpg"},
		{ID: 2, Title: "Lustrumfeest", Image: "/static/img/lustrum.jpg"},
		{ID: 3, Title: "Open dag", Image: "/static/img/opendag.jpg"},
	}}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore})

	firstPromos := map[string]bool{}
	for attempt := 0; attempt < 30; attempt++ {
		rec := httptest.NewRecorder()
		handler.Show(rec, promoRequest(http.MethodGet, "/promo", nil, nil, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		matches := promoSlideLinkPattern.FindAllStringSubmatch(rec.Body.String(), -1)
		if len(matches) != 3 {
			t.Fatalf("expected 3 promo slides, got %d", len(matches))
		}
		firstPromos[matches[0][1]] = true
	}
	if len(firstPromos) < 2 {
		t.Fatalf("expected randomized first promo, always got %v", firstPromos)
	}
}

func TestPromoPopupRendersCommentsSection(t *testing.T) {
	promoStore := &promoTestStore{promos: []store.Promo{
		{ID: 4, Title: "Borreltijd!", Description: "Kom gezellig langs.", Image: "/static/img/borrel.jpg"},
	}}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore})

	rec := httptest.NewRecorder()
	handler.Popup(rec, promoRequest(http.MethodGet, "/promo/4", nil, map[string]string{"promoId": "4"}, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Borreltijd!",
		"Kom gezellig langs.",
		`hx-post="/promo/4/comments"`,
		`id="promo-comments-4"`,
		"Reacties",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in promo popup, got %s", want, body)
		}
	}
}

func TestPromoCommentListAndCreate(t *testing.T) {
	promoStore := &promoTestStore{promos: []store.Promo{{ID: 4, Title: "Borreltijd!"}}}
	commentStore := &promoTestCommentStore{comments: []store.PromoComment{{
		ID:       9,
		Content:  "Bestaande reactie",
		AuthorID: 8,
		Author:   store.User{ID: 8, FirstName: "Daan", LastName: "Visser", Username: "daan.visser"},
		PromoID:  4,
	}}}
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}
	handler := NewPromoHandler(PromoHandlerParams{PromoStore: promoStore, PromoCommentStore: commentStore})

	listRec := httptest.NewRecorder()
	handler.Comments(listRec, promoRequest(http.MethodGet, "/promo/4/comments", nil, map[string]string{"promoId": "4"}, user))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "Bestaande reactie") {
		t.Fatalf("unexpected comments list: status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	createRec := httptest.NewRecorder()
	handler.CreateComment(createRec, promoRequest(http.MethodPost, "/promo/4/comments",
		url.Values{"content": {"  Leuk feest!  "}},
		map[string]string{"promoId": "4"}, user))
	if createRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", createRec.Code, createRec.Body.String())
	}
	if len(commentStore.created) != 1 {
		t.Fatalf("created comments = %d, want 1", len(commentStore.created))
	}
	created := commentStore.created[0]
	if created.Content != "Leuk feest!" || created.AuthorID != 7 || created.PromoID != 4 {
		t.Fatalf("unexpected created promo comment: %+v", created)
	}
	if created.Date.IsZero() {
		t.Fatalf("expected comment date to be set")
	}
	if !strings.Contains(createRec.Body.String(), "Leuk feest!") || !strings.Contains(createRec.Body.String(), "Emma Smit") {
		t.Fatalf("expected new comment in rendered response: %s", createRec.Body.String())
	}

	emptyRec := httptest.NewRecorder()
	handler.CreateComment(emptyRec, promoRequest(http.MethodPost, "/promo/4/comments",
		url.Values{"content": {"   "}}, map[string]string{"promoId": "4"}, user))
	if emptyRec.Code != http.StatusBadRequest || !strings.Contains(emptyRec.Body.String(), "Reactie mag niet leeg zijn") {
		t.Fatalf("unexpected empty comment response: status=%d body=%s", emptyRec.Code, emptyRec.Body.String())
	}

	longRec := httptest.NewRecorder()
	handler.CreateComment(longRec, promoRequest(http.MethodPost, "/promo/4/comments",
		url.Values{"content": {strings.Repeat("a", 129)}}, map[string]string{"promoId": "4"}, user))
	if longRec.Code != http.StatusBadRequest || !strings.Contains(longRec.Body.String(), "maximaal 128") {
		t.Fatalf("unexpected long comment response: status=%d body=%s", longRec.Code, longRec.Body.String())
	}

	exactRec := httptest.NewRecorder()
	handler.CreateComment(exactRec, promoRequest(http.MethodPost, "/promo/4/comments",
		url.Values{"content": {strings.Repeat("a", 128)}}, map[string]string{"promoId": "4"}, user))
	if exactRec.Code != http.StatusOK {
		t.Fatalf("128 character comment status = %d, want 200: %s", exactRec.Code, exactRec.Body.String())
	}

	missingPromoRec := httptest.NewRecorder()
	handler.CreateComment(missingPromoRec, promoRequest(http.MethodPost, "/promo/99/comments",
		url.Values{"content": {"Hallo"}}, map[string]string{"promoId": "99"}, user))
	if missingPromoRec.Code != http.StatusNotFound {
		t.Fatalf("missing promo status = %d, want 404", missingPromoRec.Code)
	}

	unauthorizedRec := httptest.NewRecorder()
	handler.CreateComment(unauthorizedRec, promoRequest(http.MethodPost, "/promo/4/comments",
		url.Values{"content": {"Hallo"}}, map[string]string{"promoId": "4"}, nil))
	if unauthorizedRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", unauthorizedRec.Code)
	}
}

func TestPromoCommentDeletePermissions(t *testing.T) {
	promoStore := &promoTestStore{promos: []store.Promo{{ID: 4, Title: "Borreltijd!"}}}
	commentStore := &promoTestCommentStore{comments: []store.PromoComment{
		{
			ID:       10,
			Content:  "Mijn reactie",
			AuthorID: 7,
			Author:   store.User{ID: 7, FirstName: "Emma", LastName: "Smit"},
			PromoID:  4,
		},
		{
			ID:       11,
			Content:  "Andermans reactie",
			AuthorID: 8,
			Author:   store.User{ID: 8, FirstName: "Daan", LastName: "Visser"},
			PromoID:  4,
		},
	}}
	activityStore := &promoTestActivityStore{}
	handler := NewPromoHandler(PromoHandlerParams{
		PromoStore:        promoStore,
		PromoCommentStore: commentStore,
		ActivityStore:     activityStore,
	})
	member := &store.User{ID: 7, UserType: "lid", FirstName: "Emma", LastName: "Smit"}
	otherMember := &store.User{ID: 8, UserType: "lid", FirstName: "Daan", LastName: "Visser"}
	admin := &store.User{ID: 1, UserType: "admin", FirstName: "Beheerder", LastName: "SJB"}

	forbiddenRec := httptest.NewRecorder()
	handler.DeleteComment(forbiddenRec, promoRequest(http.MethodDelete, "/promo/4/comments/10", nil,
		map[string]string{"promoId": "4", "commentId": "10"}, otherMember))
	if forbiddenRec.Code != http.StatusForbidden {
		t.Fatalf("other member delete status = %d, want 403", forbiddenRec.Code)
	}

	wrongPromoRec := httptest.NewRecorder()
	handler.DeleteComment(wrongPromoRec, promoRequest(http.MethodDelete, "/promo/99/comments/10", nil,
		map[string]string{"promoId": "99", "commentId": "10"}, member))
	if wrongPromoRec.Code != http.StatusNotFound {
		t.Fatalf("wrong promo delete status = %d, want 404", wrongPromoRec.Code)
	}

	ownerRec := httptest.NewRecorder()
	handler.DeleteComment(ownerRec, promoRequest(http.MethodDelete, "/promo/4/comments/10", nil,
		map[string]string{"promoId": "4", "commentId": "10"}, member))
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner delete status = %d, want 200: %s", ownerRec.Code, ownerRec.Body.String())
	}
	if len(commentStore.deleted) != 1 || commentStore.deleted[0] != "10" {
		t.Fatalf("deleted comments = %v, want [10]", commentStore.deleted)
	}

	adminRec := httptest.NewRecorder()
	handler.DeleteComment(adminRec, promoRequest(http.MethodDelete, "/promo/4/comments/11", nil,
		map[string]string{"promoId": "4", "commentId": "11"}, admin))
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin delete status = %d, want 200: %s", adminRec.Code, adminRec.Body.String())
	}
	if len(activityStore.entries) != 1 || activityStore.entries[0].EntityType != "comment" || activityStore.entries[0].Action != "deleted" {
		t.Fatalf("expected admin deletion activity log, got %+v", activityStore.entries)
	}
}
