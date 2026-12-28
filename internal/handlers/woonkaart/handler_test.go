package woonkaart

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
)

type memberStoreStub struct {
	members []store.User
	err     error
	calls   int
}

func (s *memberStoreStub) GetWoonkaartMembers() ([]store.User, error) {
	s.calls++
	return s.members, s.err
}

type houseStoreStub struct {
	houses []store.Group
	err    error
	calls  int
}

func (s *houseStoreStub) GetWoonkaartHouses() ([]store.Group, error) {
	s.calls++
	return s.houses, s.err
}

func float64Ptr(value float64) *float64 {
	return &value
}

func woonkaartRequest(user *store.User) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/leden/woonkaart", nil)
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, user))
	}
	return req
}

func TestHandlerRendersMemberAndHouseMarkers(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	memberStore := &memberStoreStub{members: []store.User{
		{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid", Latitude: float64Ptr(52.0093), Longitude: float64Ptr(4.3609)},
		{ID: 8, FirstName: "Oud", LastName: "Lid", UserType: "oud_lid", Latitude: float64Ptr(52.0133), Longitude: float64Ptr(4.3559)},
		{ID: 9, FirstName: "Nog", LastName: "Geen adres", UserType: "lid"},
	}}
	houseStore := &houseStoreStub{houses: []store.Group{
		{ID: 10, Name: "Huis aan de Oude Delft", GroupType: "huis", House: &store.House{PostalCode: "2611 BC", Street: "Oude Delft", HouseNumber: "71B", Latitude: float64Ptr(52.0083), Longitude: float64Ptr(4.3583)}},
		{ID: 11, Name: "Fort Fox", GroupType: "huis", House: &store.House{AmbassadorHouse: true, PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54", Latitude: float64Ptr(52.0094), Longitude: float64Ptr(4.3579)}},
	}}
	handler := NewHandler(HandlerParams{MemberStore: memberStore, HouseStore: houseStore, Now: func() time.Time { return now }})

	rec := httptest.NewRecorder()
	handler.Index(rec, woonkaartRequest(&store.User{ID: 7, UserType: "lid"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if memberStore.calls != 1 || houseStore.calls != 1 {
		t.Fatalf("store calls member=%d house=%d, want 1 each", memberStore.calls, houseStore.calls)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`id="woonkaart"`,
		`/static/script/leaflet.js`,
		`/static/css/leaflet.css`,
		`/static/script/woonkaart.js`,
		`/static/img/sjb-kippebrug.svg`,
		`"kind":"member"`,
		`"name":"Emma Smit"`,
		`"url":"/webalmanak/leden/7"`,
		`"kind":"house"`,
		`"kind":"ambassador_house"`,
		`"name":"Fort Fox"`,
		`"url":"/webalmanak/groep/11"`,
		`"kind":"sint_jansbrug"`,
		"Zie je jezelf niet staan?",
		"Update je adres in de Webalmanak",
		`href="/webalmanak/leden/7/edit"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in woonkaart response, got %s", want, body)
		}
	}
	if strings.Contains(body, "Niet alle adressen staan op de kaart") || strings.Contains(body, "Nog niet alle adressen zijn bekend") {
		t.Fatalf("woonkaart response should not contain the missing address callout")
	}
	for _, forbidden := range []string{`"name":"Oud Lid"`, `"id":"member-8"`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("old member should not appear on the map, found %q", forbidden)
		}
	}
}

func TestHandlerReturnsErrorWhenStoresFail(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	handler := NewHandler(HandlerParams{
		MemberStore: &memberStoreStub{err: errors.New("db kapot")},
		HouseStore:  &houseStoreStub{},
		Now:         func() time.Time { return now },
	})
	rec := httptest.NewRecorder()
	handler.Index(rec, woonkaartRequest(&store.User{ID: 7, UserType: "lid"}))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on member store error, got %d", rec.Code)
	}

	handler = NewHandler(HandlerParams{
		MemberStore: &memberStoreStub{},
		HouseStore:  &houseStoreStub{err: errors.New("db kapot")},
		Now:         func() time.Time { return now },
	})
	rec = httptest.NewRecorder()
	handler.Index(rec, woonkaartRequest(&store.User{ID: 7, UserType: "lid"}))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on house store error, got %d", rec.Code)
	}
}
