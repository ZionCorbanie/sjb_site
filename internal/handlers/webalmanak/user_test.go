package webalmanak

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/address"
	"sjb_site/internal/geocoding"
	"sjb_site/internal/handlers"
	"sjb_site/internal/handlers/handlertest"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type recordingPublicUserStore struct {
	*stubPublicUserStore
	patches []store.User
}

func (s *recordingPublicUserStore) PatchUser(user store.User) error {
	s.patches = append(s.patches, user)
	return nil
}

func TestUserPatchPreservesDebtorNumber(t *testing.T) {
	debtor := uint(501)
	base := &stubPublicUserStore{users: []store.User{{
		ID:           7,
		FirstName:    "Daan",
		LastName:     "Visser",
		Email:        "daan@sjb.local",
		PhoneNumber:  "0612345678",
		Adres:        "Oude Delft 1",
		DebtorNumber: &debtor,
		UserType:     "lid",
	}}}
	userStore := &recordingPublicUserStore{stubPublicUserStore: base}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:      userStore,
		GroupUserStore: &stubPublicGroupUserStore{},
		ActivityStore:  &handlertest.ActivityStore{},
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range map[string]string{
		"email":   "nieuw@sjb.local",
		"phone":   "0698765432",
		"address": "Nieuwe Delft 2",
	} {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/webalmanak/leden/7/edit", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, middleware.UserKey, &store.User{ID: 7, UserType: "lid"})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	handler.Patch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 {
		t.Fatalf("expected 1 patch, got %+v", userStore.patches)
	}
	patch := userStore.patches[0]
	if patch.ID != 7 || patch.Email != "nieuw@sjb.local" || patch.PhoneNumber != "0698765432" || patch.Adres != "Nieuwe Delft 2" {
		t.Fatalf("unexpected profile patch: %+v", patch)
	}
	if patch.DebtorNumber == nil || *patch.DebtorNumber != 501 || patch.ClearDebtorNumber {
		t.Fatalf("expected debtor number to be preserved, got %+v", patch)
	}
}

func TestUserShowFiltersHiddenAndExtraGroups(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	user := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit", UserType: "lid"}
	groupUserStore := &stubPublicGroupUserStore{userGroups: []store.GroupUser{
		{GroupID: 1, UserID: 7, Status: "lid", Function: "voorzitter", Group: store.Group{ID: 1, Name: "Zichtbare Commissie", GroupType: "commissie", StartDate: start}},
		{GroupID: 2, UserID: 7, Status: "lid", Function: "penningmeester", Group: store.Group{ID: 2, Name: "Geheime Groep", GroupType: "commissie", Hidden: true, StartDate: start}},
		{GroupID: 3, UserID: 7, Status: "lid", Function: "penningmeester", Group: store.Group{ID: 3, Name: "Persoonlijke BEER", GroupType: "extra", Hidden: true, StartDate: start}},
	}}
	handler := NewUserHandler(UserHandlerParams{
		UserStore:      &stubPublicUserStore{users: []store.User{user}},
		GroupUserStore: groupUserStore,
		ActivityStore:  &handlertest.ActivityStore{},
	})
	req := httptest.NewRequest(http.MethodGet, "/webalmanak/leden/7", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	handler.Show(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Zichtbare Commissie") {
		t.Fatalf("expected visible group on member profile, got %q", body)
	}
	for _, forbidden := range []string{"Geheime Groep", "Persoonlijke BEER"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("did not expect %q on public member profile", forbidden)
		}
	}
}

type stubGeocoder struct {
	calls []address.Address
	coord geocoding.Coordinates
	err   error
}

func (s *stubGeocoder) Geocode(ctx context.Context, addr address.Address) (geocoding.Coordinates, error) {
	s.calls = append(s.calls, addr)
	if s.err != nil {
		return geocoding.Coordinates{}, s.err
	}
	return s.coord, nil
}

func userAddressPatchRequest(t *testing.T, fields map[string]string) *http.Request {
	t.Helper()
	base := map[string]string{
		"email": "nieuw@sjb.local",
		"phone": "0698765432",
	}
	for key, value := range fields {
		base[key] = value
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range base {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPatch, "/webalmanak/leden/7/edit", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, middleware.UserKey, &store.User{ID: 7, UserType: "lid"})
	return req.WithContext(ctx)
}

func newAddressTestUserHandler(userStore store.UserStore, geocoder geocoding.Geocoder) *UserHandler {
	return NewUserHandler(UserHandlerParams{
		UserStore:      userStore,
		GroupUserStore: &stubPublicGroupUserStore{},
		ActivityStore:  &handlertest.ActivityStore{},
		Geocoder:       geocoder,
	})
}

func TestUserPatchGeocodesStructuredAddress(t *testing.T) {
	base := &stubPublicUserStore{users: []store.User{{
		ID: 7, FirstName: "Emma", LastName: "Smit", Email: "oud@sjb.local", PhoneNumber: "0611111111", UserType: "lid",
	}}}
	userStore := &recordingPublicUserStore{stubPublicUserStore: base}
	geocoder := &stubGeocoder{coord: geocoding.Coordinates{Latitude: 52.0094827, Longitude: 4.3579335}}
	handler := newAddressTestUserHandler(userStore, geocoder)

	rec := httptest.NewRecorder()
	handler.Patch(rec, userAddressPatchRequest(t, map[string]string{
		"postal_code":  " 2611cd ",
		"street":       " Oude Delft ",
		"house_number": " 54 ",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 {
		t.Fatalf("expected 1 patch, got %d", len(userStore.patches))
	}
	patch := userStore.patches[0]
	if patch.PostalCode != "2611 CD" || patch.Street != "Oude Delft" || patch.HouseNumber != "54" {
		t.Fatalf("unexpected structured address in patch: %+v", patch)
	}
	if patch.Adres != "Oude Delft 54, 2611 CD" {
		t.Fatalf("Adres = %q, want formatted address", patch.Adres)
	}
	if !patch.AddressPresent || patch.Latitude == nil || patch.Longitude == nil || *patch.Latitude != 52.0094827 || *patch.Longitude != 4.3579335 {
		t.Fatalf("unexpected coordinates/presence in patch: %+v", patch)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0] != (address.Address{PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54"}) {
		t.Fatalf("unexpected geocoder calls: %+v", geocoder.calls)
	}
}

func TestUserPatchRejectsIncompleteAddress(t *testing.T) {
	base := &stubPublicUserStore{users: []store.User{{
		ID: 7, FirstName: "Emma", LastName: "Smit", Email: "oud@sjb.local", PhoneNumber: "0611111111", UserType: "lid",
	}}}
	userStore := &recordingPublicUserStore{stubPublicUserStore: base}
	geocoder := &stubGeocoder{}
	handler := newAddressTestUserHandler(userStore, geocoder)

	rec := httptest.NewRecorder()
	handler.Patch(rec, userAddressPatchRequest(t, map[string]string{
		"postal_code":  "2611 CD",
		"street":       "",
		"house_number": "54",
	}))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Vul postcode, straatnaam en huisnummer in.") {
		t.Fatalf("expected incomplete address error, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 0 || len(geocoder.calls) != 0 {
		t.Fatalf("invalid address should not save or geocode: patches=%+v calls=%+v", userStore.patches, geocoder.calls)
	}
}

func TestUserPatchPreservesCoordinatesForUnchangedAddressAndClearsEmpty(t *testing.T) {
	lat, lon := 52.0093, 4.3609
	base := &stubPublicUserStore{users: []store.User{{
		ID: 7, FirstName: "Emma", LastName: "Smit", Email: "oud@sjb.local", PhoneNumber: "0611111111", UserType: "lid",
		PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54", Latitude: &lat, Longitude: &lon,
	}}}
	userStore := &recordingPublicUserStore{stubPublicUserStore: base}
	geocoder := &stubGeocoder{coord: geocoding.Coordinates{Latitude: 1, Longitude: 2}}
	handler := newAddressTestUserHandler(userStore, geocoder)

	rec := httptest.NewRecorder()
	handler.Patch(rec, userAddressPatchRequest(t, map[string]string{
		"postal_code": "2611 CD", "street": "Oude Delft", "house_number": "54",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 || len(geocoder.calls) != 0 {
		t.Fatalf("unchanged address should preserve coordinates without geocoding: patches=%+v calls=%+v", userStore.patches, geocoder.calls)
	}
	if userStore.patches[0].Latitude == nil || *userStore.patches[0].Latitude != lat {
		t.Fatalf("expected existing coordinates to be preserved: %+v", userStore.patches[0])
	}

	userStore.patches = nil
	rec = httptest.NewRecorder()
	handler.Patch(rec, userAddressPatchRequest(t, map[string]string{
		"postal_code": "", "street": "", "house_number": "",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 clearing address, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 || !userStore.patches[0].AddressPresent {
		t.Fatalf("expected address clear to be persisted: %+v", userStore.patches)
	}
	cleared := userStore.patches[0]
	if cleared.PostalCode != "" || cleared.Street != "" || cleared.HouseNumber != "" || cleared.Adres != "" || cleared.Latitude != nil || cleared.Longitude != nil {
		t.Fatalf("expected address and coordinates to be cleared: %+v", cleared)
	}
}

func TestUserEditRendersStructuredAddressFields(t *testing.T) {
	userStore := &stubPublicUserStore{users: []store.User{{
		ID: 7, FirstName: "Emma", LastName: "Smit", Email: "emma@sjb.local", PhoneNumber: "0612345678", UserType: "lid",
		PostalCode: "2611 CD", Street: "Oude Delft", HouseNumber: "54", Image: "/static/img/placeholder-150x150.png",
	}}}
	handler := newAddressTestUserHandler(userStore, nil)
	req := httptest.NewRequest(http.MethodGet, "/webalmanak/leden/7/edit", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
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
			t.Fatalf("expected %q in user edit page", want)
		}
	}
	if strings.Contains(body, `name="address"`) {
		t.Fatalf("legacy free-text address field should no longer be rendered")
	}
}

func TestUserPatchProcessesProfilePictureToJPEG(t *testing.T) {
	temp := t.TempDir()
	uploadsDir := filepath.Join(temp, "uploads")
	legacyDir := filepath.Join(temp, "legacy-uploads")
	if err := handlers.ConfigureUploadsRoot(uploadsDir); err != nil {
		t.Fatalf("ConfigureUploadsRoot: %v", err)
	}
	if err := handlers.ConfigureLegacyUploadsRoot(legacyDir); err != nil {
		t.Fatalf("ConfigureLegacyUploadsRoot: %v", err)
	}
	t.Cleanup(func() {
		_ = handlers.ConfigureUploadsRoot("static/uploads")
		_ = handlers.ConfigureLegacyUploadsRoot("static/uploads")
	})

	oldPath := filepath.Join(uploadsDir, "user", "oud.png")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte("oude-upload"), 0o644); err != nil {
		t.Fatalf("write old image: %v", err)
	}

	base := &stubPublicUserStore{users: []store.User{{
		ID: 7, FirstName: "Emma", LastName: "Smit", Email: "oud@sjb.local", PhoneNumber: "0611111111", UserType: "lid",
		Image: "/static/uploads/user/oud.png",
	}}}
	userStore := &recordingPublicUserStore{stubPublicUserStore: base}
	handler := newAddressTestUserHandler(userStore, nil)

	var imageBuf bytes.Buffer
	if err := png.Encode(&imageBuf, image.NewRGBA(image.Rect(0, 0, 300, 200))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range map[string]string{
		"email": "nieuw@sjb.local",
		"phone": "0698765432",
	} {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	part, err := writer.CreateFormFile("image", "avatar.png")
	if err != nil {
		t.Fatalf("create image part: %v", err)
	}
	if _, err := part.Write(imageBuf.Bytes()); err != nil {
		t.Fatalf("write image part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPatch, "/webalmanak/leden/7/edit", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("userId", "7")
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, middleware.UserKey, &store.User{ID: 7, UserType: "lid"})
	rec := httptest.NewRecorder()
	handler.Patch(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(userStore.patches) != 1 {
		t.Fatalf("expected 1 patch, got %d", len(userStore.patches))
	}
	imagePath := userStore.patches[0].Image
	if !strings.HasPrefix(imagePath, "/static/uploads/user/") || !strings.HasSuffix(imagePath, ".jpg") {
		t.Fatalf("unexpected saved profile image path %q", imagePath)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old profile image should be removed, stat err=%v", err)
	}
	stored, err := os.ReadFile(filepath.Join(uploadsDir, "user", filepath.Base(imagePath)))
	if err != nil {
		t.Fatalf("read processed profile image: %v", err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(stored))
	if err != nil || config.Width != 512 || config.Height != 512 {
		t.Fatalf("processed profile image config=%+v err=%v, want 512x512", config, err)
	}
}
