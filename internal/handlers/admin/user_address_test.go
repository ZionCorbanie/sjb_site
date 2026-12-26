package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sjb_site/internal/geocoding"
	"sjb_site/internal/store"
)

func TestAdminUserPatchGeocodesStructuredAddress(t *testing.T) {
	userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{{
		ID: 7, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local", PhoneNumber: "0612345678", UserType: "lid",
	}}}}
	geocoder := &adminStubGeocoder{coord: geocoding.Coordinates{Latitude: 52.0094827, Longitude: 4.3579335}}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:     userStore,
		RoleStore:     newStubRoleStore(),
		ActivityStore: &stubAdminActivityStore{},
		Geocoder:      geocoder,
	})
	req := debtorUserPatchRequest(t, "7", map[string]string{
		"email":        "nieuw@sjb.local",
		"postal_code":  "2611cd",
		"street":       "Oude Delft",
		"house_number": "54",
	}, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Patch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 {
		t.Fatalf("expected 1 patch, got %d", len(userStore.patches))
	}
	patch := userStore.patches[0]
	if patch.PostalCode != "2611 CD" || patch.Street != "Oude Delft" || patch.HouseNumber != "54" || patch.Adres != "Oude Delft 54, 2611 CD" {
		t.Fatalf("unexpected structured address in patch: %+v", patch)
	}
	if !patch.AddressPresent || patch.Latitude == nil || *patch.Latitude != 52.0094827 || patch.Longitude == nil || *patch.Longitude != 4.3579335 {
		t.Fatalf("unexpected coordinates/presence in patch: %+v", patch)
	}
	if len(geocoder.calls) != 1 {
		t.Fatalf("expected 1 geocoder call, got %+v", geocoder.calls)
	}
}

func TestAdminUserPatchRejectsIncompleteAddress(t *testing.T) {
	userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{{
		ID: 7, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local", PhoneNumber: "0612345678", UserType: "lid",
	}}}}
	geocoder := &adminStubGeocoder{coord: geocoding.Coordinates{Latitude: 52, Longitude: 4}}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:     userStore,
		RoleStore:     newStubRoleStore(),
		ActivityStore: &stubAdminActivityStore{},
		Geocoder:      geocoder,
	})
	req := debtorUserPatchRequest(t, "7", map[string]string{
		"postal_code":  "2611 CD",
		"street":       "",
		"house_number": "54",
	}, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Patch(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Vul postcode, straatnaam en huisnummer in.") {
		t.Fatalf("expected incomplete address error, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 0 || len(geocoder.calls) != 0 {
		t.Fatalf("invalid address should not save or geocode")
	}
}

func TestAdminUserEditRendersStructuredAddressFields(t *testing.T) {
	userStore := &debtorAdminUserStore{stubAdminUserStore: &stubAdminUserStore{users: []store.User{{
		ID: 7, FirstName: "Daan", LastName: "Visser", Username: "daan.visser", Email: "daan@sjb.local", PhoneNumber: "0612345678", UserType: "lid",
		PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54", Image: "/static/img/placeholder-150x150.png",
	}}}}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:     userStore,
		RoleStore:     newStubRoleStore(),
		ActivityStore: &stubAdminActivityStore{},
	})
	req := withChiParams(httptest.NewRequest(http.MethodGet, "/admin/leden/7", nil), map[string]string{"userId": "7"})
	req = withAdminGroupUser(req, &store.User{ID: 1, UserType: "admin"})
	rec := httptest.NewRecorder()
	handler.Edit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`name="postal_code"`, `value="2611 CD"`,
		`name="street"`, `value="Oude Delft"`,
		`name="house_number"`, `value="54"`,
		"Postcode", "Straatnaam", "Huisnummer",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin user edit page", want)
		}
	}
	if strings.Contains(body, `name="address"`) {
		t.Fatalf("legacy free-text address field should no longer be rendered")
	}
}
