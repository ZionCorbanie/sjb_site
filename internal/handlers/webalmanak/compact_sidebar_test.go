package webalmanak

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sjb_site/internal/store"
)

type compactSearchableUserStore struct {
	*stubPublicUserStore
	entries []store.DirectoryEntry
	cohort  *store.UserCohort
}

func (s *compactSearchableUserStore) SearchDirectory(string) (*[]store.DirectoryEntry, error) {
	return &s.entries, nil
}

func (s *compactSearchableUserStore) GetUsersByJaarlaag(int) (*store.UserCohort, error) {
	return s.cohort, nil
}

func compactSearchRequest(values string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/webalmanak/leden", strings.NewReader(values))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestUserSearchCompactReturnsCompactFragments(t *testing.T) {
	userStore := &compactSearchableUserStore{
		stubPublicUserStore: &stubPublicUserStore{},
		cohort: &store.UserCohort{Year: 2026, Users: []store.User{
			{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"},
		}},
		entries: []store.DirectoryEntry{{
			User:   store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"},
			Groups: []store.Group{{ID: 5, Name: "Feestcommissie"}},
		}},
	}
	handler := NewUserHandler(UserHandlerParams{UserStore: userStore})

	emptyRec := httptest.NewRecorder()
	handler.Search(emptyRec, compactSearchRequest("search=&compact=1"))
	if emptyRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", emptyRec.Code)
	}
	emptyBody := emptyRec.Body.String()
	for _, want := range []string{"Jaarlaag 2026 · 1 lid", "Emma Smit", `href="/webalmanak/leden/7"`} {
		if !strings.Contains(emptyBody, want) {
			t.Fatalf("expected %q in compact cohort response, got %s", want, emptyBody)
		}
	}
	if strings.Contains(emptyBody, "data-collapsible") || strings.Contains(emptyBody, "grid-cols-3") {
		t.Fatalf("compact cohort response should not use the full directory grid")
	}

	searchRec := httptest.NewRecorder()
	handler.Search(searchRec, compactSearchRequest("search=emma&compact=1"))
	if searchRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", searchRec.Code)
	}
	searchBody := searchRec.Body.String()
	for _, want := range []string{"1 lid gevonden", "voor", "emma", "Emma Smit", "Via Feestcommissie", `href="/webalmanak/leden/7"`} {
		if !strings.Contains(searchBody, want) {
			t.Fatalf("expected %q in compact search response, got %s", want, searchBody)
		}
	}
	if strings.Contains(searchBody, "rounded-xl border-2") {
		t.Fatalf("compact search response should not render large search cards")
	}
}
