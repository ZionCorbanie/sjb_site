package woonkaart

import (
	"encoding/json"
	"html"
	"os"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"
)

func ptr(value float64) *float64 {
	return &value
}

func TestNewPublicPageViewBuildsMarkersAndFiltersOldMembers(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ended := now.Add(-24 * time.Hour)
	future := now.Add(24 * time.Hour)
	members := []store.User{
		{ID: 1, FirstName: "Emma", LastName: "Smit", UserType: "lid", Latitude: ptr(52.0093), Longitude: ptr(4.3609)},
		{ID: 2, FirstName: "Beheerder", LastName: "Sint Jansbrug", UserType: "admin", Latitude: ptr(51.9919), Longitude: ptr(4.3704)},
		{ID: 3, FirstName: "Oud", LastName: "Lid", UserType: "oud_lid", Latitude: ptr(52.0133), Longitude: ptr(4.3559)},
		{ID: 4, FirstName: "Verlopen", LastName: "Lid", UserType: "lid", EndDate: ended, Latitude: ptr(52.0), Longitude: ptr(4.36)},
		{ID: 5, FirstName: "Toekomst", LastName: "Lid", UserType: "lid", EndDate: future, Latitude: ptr(52.01), Longitude: ptr(4.36)},
		{ID: 6, FirstName: "Geen", LastName: "Adres", UserType: "lid"},
	}
	houses := []store.Group{
		{ID: 10, Name: "Huis aan de Oude Delft", GroupType: "huis", House: &store.House{PostalCode: "2611 BC", Street: "Oude Delft", HouseNumber: "71B", Latitude: ptr(52.0083), Longitude: ptr(4.3583)}},
		{ID: 11, Name: "Fort Fox", GroupType: "huis", House: &store.House{AmbassadorHouse: true, PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54", Latitude: ptr(52.0094), Longitude: ptr(4.3579)}},
		{ID: 12, Name: "Huis zonder adres", GroupType: "huis", House: nil},
		{ID: 13, Name: "Commissie", GroupType: "commissie", House: &store.House{Latitude: ptr(52.0), Longitude: ptr(4.3)}},
	}

	view := NewPublicPageView(members, houses, now)
	if view.MemberCount != 3 {
		t.Fatalf("MemberCount = %d, want 3 (current members with coordinates)", view.MemberCount)
	}
	if view.HouseCount != 1 || view.AmbassadorHouseCount != 1 {
		t.Fatalf("unexpected house counts: house=%d ambassador=%d", view.HouseCount, view.AmbassadorHouseCount)
	}

	var points []MapPoint
	if err := json.Unmarshal([]byte(view.PointsJSON), &points); err != nil {
		t.Fatalf("unmarshal points JSON: %v", err)
	}
	if len(points) != 6 {
		t.Fatalf("points = %d, want 6 (SJB + 2 houses + 3 members): %+v", len(points), points)
	}

	byID := make(map[string]MapPoint, len(points))
	for _, point := range points {
		byID[point.ID] = point
	}
	sjb, ok := byID["sint-jansbrug"]
	if !ok || sjb.Kind != PointKindSintJansbrug || sjb.Name != SintJansbrugName || sjb.URL != "/pand" ||
		sjb.Latitude != SintJansbrugLatitude || sjb.Longitude != SintJansbrugLongitude {
		t.Fatalf("unexpected SJB point: %+v", sjb)
	}
	member, ok := byID["member-1"]
	if !ok || member.Kind != PointKindMember || member.Name != "Emma Smit" || member.URL != "/webalmanak/leden/1" {
		t.Fatalf("unexpected member point: %+v", member)
	}
	if _, ok := byID["member-2"]; !ok {
		t.Fatalf("expected admin member to be included")
	}
	if _, ok := byID["member-3"]; ok {
		t.Fatalf("old member should be excluded")
	}
	if _, ok := byID["member-4"]; ok {
		t.Fatalf("member with ended membership should be excluded")
	}
	if _, ok := byID["member-5"]; !ok {
		t.Fatalf("member with future end date should be included")
	}
	if _, ok := byID["member-6"]; ok {
		t.Fatalf("member without coordinates should not have a marker")
	}
	house, ok := byID["house-10"]
	if !ok || house.Kind != PointKindHouse || house.Name != "Huis aan de Oude Delft" || house.URL != "/webalmanak/groep/10" {
		t.Fatalf("unexpected house point: %+v", house)
	}
	ambassador, ok := byID["house-11"]
	if !ok || ambassador.Kind != PointKindAmbassadorHouse || ambassador.Name != "Fort Fox" {
		t.Fatalf("unexpected ambassador house point: %+v", ambassador)
	}
	if _, ok := byID["house-12"]; ok {
		t.Fatalf("house without coordinates should not have a marker")
	}
	if _, ok := byID["house-13"]; ok {
		t.Fatalf("non-house group should not have a marker")
	}
}

func TestPublicPageRendersMapAndData(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	members := []store.User{{ID: 7, FirstName: "Emma", LastName: "Smit", UserType: "lid", Latitude: ptr(52.0093), Longitude: ptr(4.3609)}}
	houses := []store.Group{{ID: 11, Name: "Fort Fox", GroupType: "huis", House: &store.House{AmbassadorHouse: true, Latitude: ptr(52.0094), Longitude: ptr(4.3579)}}}
	view := NewPublicPageView(members, houses, now)

	body := html.UnescapeString(templatetest.Render(t, PublicPage(view)))
	for _, want := range []string{
		`id="woonkaart"`,
		`data-woonkaart-theme="light"`,
		`id="woonkaart-map-theme"`,
		`feColorMatrix`,
		`flood-color="#d4d4d4"`,
		`flood-color="#c7d5db"`,
		`data-woonkaart-points=`,
		`aria-describedby="woonkaart-zoom-hint"`,
		`id="woonkaart-zoom-hint"`,
		"Ctrl",
		"+ scrollen om te zoomen",
		`/static/img/sjb-kippebrug.svg`,
		`/static/script/leaflet.js`,
		`/static/css/leaflet.css`,
		`/static/script/woonkaart.js`,
		`"url":"/webalmanak/leden/7"`,
		`"url":"/webalmanak/groep/11"`,
		`"kind":"ambassador_house"`,
		`"kind":"sint_jansbrug"`,
		"Emma Smit",
		"Fort Fox",
		"Verenigingshuizen (0)",
		"Ambassadeurshuizen (1)",
		"Leden (1)",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered woonkaart page, got %s", want, body)
		}
	}
}

func TestWoonkaartUsesLightThemeAndCtrlWheelZoom(t *testing.T) {
	js, err := os.ReadFile("../../../static/script/woonkaart.js")
	if err != nil {
		t.Fatalf("read woonkaart.js: %v", err)
	}
	jsSource := string(js)
	for _, want := range []string{
		"scrollWheelZoom: false",
		"enableCtrlWheelZoom(map, container)",
		"event.ctrlKey",
		"event.preventDefault()",
		"{ passive: false }",
		"map.setZoom(nextZoom)",
	} {
		if !strings.Contains(jsSource, want) {
			t.Fatalf("expected %q in woonkaart.js", want)
		}
	}

	css, err := os.ReadFile("../../../static/css/input.css")
	if err != nil {
		t.Fatalf("read input.css: %v", err)
	}
	cssSource := string(css)
	for _, want := range []string{
		".woonkaart-map .leaflet-tile-pane",
		`filter: url("#woonkaart-map-theme");`,
		".woonkaart-map .leaflet-control-zoom",
		".woonkaart-map .leaflet-control-attribution",
	} {
		if !strings.Contains(cssSource, want) {
			t.Fatalf("expected %q in input.css", want)
		}
	}

	templateSource, err := os.ReadFile("public.templ")
	if err != nil {
		t.Fatalf("read public.templ: %v", err)
	}
	for _, want := range []string{
		`id="woonkaart-map-theme"`,
		`type="saturate" values="0"`,
		`flood-color="#ffffff"`,
		`flood-color="#d4d4d4"`,
		`flood-color="#c7d5db"`,
	} {
		if !strings.Contains(string(templateSource), want) {
			t.Fatalf("expected %q in woonkaart template", want)
		}
	}
}

func TestPublicPageDoesNotRenderMissingAddressCallout(t *testing.T) {
	view := PublicPageView{}
	body := templatetest.Render(t, PublicPage(view))
	for _, forbidden := range []string{
		"Niet alle adressen staan op de kaart",
		"Nog niet alle adressen zijn bekend",
		"hebben nog geen volledig adres",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("did not expect missing address callout %q in woonkaart page", forbidden)
		}
	}
}
