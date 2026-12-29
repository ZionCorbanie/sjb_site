package main

import (
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	m "sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

func silenceRouterLogs(t *testing.T) {
	t.Helper()
	previous := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(previous) })
}

type routerSessionStore struct {
	users map[string]*store.User
}

func (s *routerSessionStore) CreateSession(session *store.Session) (*store.Session, error) {
	return session, nil
}

func (s *routerSessionStore) GetUserFromSession(sessionID string, userID string) (*store.User, error) {
	user, ok := s.users[sessionID+":"+userID]
	if !ok {
		return nil, errors.New("session not found")
	}
	return user, nil
}

func routerTestAuth() *m.AuthMiddleware {
	return m.NewAuthMiddleware(nil, "session")
}

func routerSessionCookie(sessionID string, userID uint) *http.Cookie {
	value := base64.StdEncoding.EncodeToString([]byte(sessionID + ":" + strconv.FormatUint(uint64(userID), 10)))
	return &http.Cookie{Name: "session", Value: value}
}

func TestRouterRegistersBeerMemberAndAdminRoutes(t *testing.T) {
	silenceRouterLogs(t)
	router := newRouter(routerDeps{
		auth:              routerTestAuth(),
		sessionCookieName: "session",
	})

	found := map[string]bool{}
	if err := chi.Walk(router, func(method string, route string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		found[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}

	want := []string{
		"GET /leden/beer-en-pas",
		"GET /leden/beer-en-pas/export.csv",
		"GET /leden/beer-en-pas/groep/{groupId}",
		"GET /leden/beer-en-pas/groep/{groupId}/export.csv",
		"GET /admin/pas/",
		"POST /admin/pas/sync",
		"POST /admin/pas/sync-day",
		"POST /admin/testmail",
		"GET /vandaag",
		"GET /meldingen/",
		"GET /meldingen/teller",
		"GET /meldingen/popup",
		"POST /meldingen/gelezen",
		"GET /meldingen/{notificationId}/open",
		"GET /agenda/",
		"GET /agenda/export.ics",
		"GET /agenda/{day}",
		"GET /agenda/{eventId}/popup",
		"GET /agenda/{eventId}/agenda.ics",
		"POST /agenda/{eventId}/aanwezigheid",
		"GET /agenda/{eventId}/reacties",
		"POST /agenda/{eventId}/reacties",
		"DELETE /agenda/{eventId}/reacties/{commentId}",
		"GET /admin/agenda/",
		"GET /admin/agenda/nieuw",
		"POST /admin/agenda/",
		"GET /admin/agenda/{eventId}",
		"POST /admin/agenda/{eventId}",
		"DELETE /admin/agenda/{eventId}",
		"GET /media/",
		"GET /fotowidget",
		"GET /media/fotos",
		"GET /media/fotos/{albumId}",
		"GET /media/muziek",
		"GET /media/muziek/bestand/{trackId}",
		"GET /media/muziek/bestand/{trackId}/download",
		"GET /media/bestand/{albumId}/*",
		"GET /media/thumbnail/{albumId}/{thumbnail}",
		"GET /media/foto/{albumId}/*",
		"POST /media/reactie/{albumId}",
		"GET /media/bromtol/",
		"GET /media/bromtol/{bromtolId}/pdf",
		"GET /media/bromtol/{bromtolId}/thumbnail",
		"GET /media/bromtol/beheer/",
		"GET /media/bromtol/beheer/nieuw",
		"POST /media/bromtol/beheer/",
		"GET /media/bromtol/beheer/{bromtolId}",
		"POST /media/bromtol/beheer/{bromtolId}",
		"POST /media/bromtol/beheer/{bromtolId}/delete",
		"GET /media/beheer/",
		"GET /media/beheer/nieuw",
		"POST /media/beheer/",
		"GET /media/beheer/upload",
		"POST /media/beheer/upload",
		"GET /media/beheer/{albumId}",
		"POST /media/beheer/{albumId}",
		"POST /media/beheer/{albumId}/bestanden",
		"POST /media/beheer/{albumId}/bestanden/hernoemen",
		"POST /media/beheer/{albumId}/bestanden/verwijderen",
		"POST /media/beheer/{albumId}/thumbnail",
		"POST /media/beheer/{albumId}/publication",
		"POST /media/beheer/{albumId}/delete",
		"GET /leden/woonkaart",
		"GET /leden/downloads",
		"GET /leden/downloads/bestand/{downloadId}",
		"GET /promo/",
		"GET /promo/{promoId}",
		"GET /promo/{promoId}/comments",
		"POST /promo/{promoId}/comments",
		"DELETE /promo/{promoId}/comments/{commentId}",
		"GET /admin/downloads/",
		"GET /admin/downloads/koppen/nieuw",
		"POST /admin/downloads/koppen",
		"GET /admin/downloads/koppen/{sectionId}",
		"POST /admin/downloads/koppen/{sectionId}",
		"POST /admin/downloads/koppen/{sectionId}/delete",
		"POST /admin/downloads/koppen/{sectionId}/omhoog",
		"POST /admin/downloads/koppen/{sectionId}/omlaag",
		"GET /admin/downloads/koppen/{sectionId}/downloads/nieuw",
		"POST /admin/downloads/koppen/{sectionId}/downloads",
		"GET /admin/downloads/documenten/{downloadId}",
		"POST /admin/downloads/documenten/{downloadId}",
		"POST /admin/downloads/documenten/{downloadId}/delete",
		"POST /admin/downloads/documenten/{downloadId}/omhoog",
		"POST /admin/downloads/documenten/{downloadId}/omlaag",
		"GET /admin/muziek/",
		"GET /admin/muziek/koppen/nieuw",
		"POST /admin/muziek/koppen",
		"GET /admin/muziek/koppen/{sectionId}",
		"POST /admin/muziek/koppen/{sectionId}",
		"POST /admin/muziek/koppen/{sectionId}/delete",
		"POST /admin/muziek/koppen/{sectionId}/omhoog",
		"POST /admin/muziek/koppen/{sectionId}/omlaag",
		"GET /admin/muziek/koppen/{sectionId}/nummers/nieuw",
		"POST /admin/muziek/koppen/{sectionId}/nummers",
		"GET /admin/muziek/nummers/{trackId}",
		"POST /admin/muziek/nummers/{trackId}",
		"POST /admin/muziek/nummers/{trackId}/delete",
		"POST /admin/muziek/nummers/{trackId}/omhoog",
		"POST /admin/muziek/nummers/{trackId}/omlaag",
		"GET /leden/afschrijfmap/",
		"GET /leden/afschrijfmap/nieuw",
		"POST /leden/afschrijfmap/nieuw",
		"POST /leden/afschrijfmap/voorbeeld",
		"GET /leden/afschrijfmap/mijn",
		"GET /leden/afschrijfmap/mijn/{reservationId}/bewerken",
		"POST /leden/afschrijfmap/mijn/{reservationId}",
		"POST /leden/afschrijfmap/mijn/{reservationId}/annuleren",
		"GET /leden/afschrijfmap/object/{resourceId}",
		"GET /leden/afschrijfmap/reservatie/{reservationId}",
		"GET /leden/afschrijfmap/blokkade/{blockId}",
		"GET /admin/afschrijfmap/",
		"POST /admin/afschrijfmap/reservaties/{reservationId}/goedkeuren",
		"POST /admin/afschrijfmap/reservaties/{reservationId}/afwijzen",
		"POST /admin/afschrijfmap/reservaties/{reservationId}/annuleren",
		"GET /admin/afschrijfmap/objecten",
		"GET /admin/afschrijfmap/objecten/nieuw",
		"POST /admin/afschrijfmap/objecten",
		"GET /admin/afschrijfmap/objecten/{resourceId}",
		"POST /admin/afschrijfmap/objecten/{resourceId}",
		"POST /admin/afschrijfmap/objecten/{resourceId}/delete",
		"GET /admin/afschrijfmap/blokkades",
		"GET /admin/afschrijfmap/blokkades/nieuw",
		"POST /admin/afschrijfmap/blokkades",
		"POST /admin/afschrijfmap/blokkades/{blockId}/delete",
		"POST /admin/afschrijfmap/blokkades/{blockId}/reeks/delete",
	}
	for _, route := range want {
		if !found[route] {
			t.Errorf("expected route %q to be registered; routes=%v", route, found)
		}
	}
	for _, removed := range []string{"GET /leden/tradities", "GET /leden/bromtol", "GET /leden/help"} {
		if found[removed] {
			t.Errorf("removed route %q should no longer be registered", removed)
		}
	}
}

func TestRouterRegistersPublicPasswordResetRoutes(t *testing.T) {
	silenceRouterLogs(t)
	router := newRouter(routerDeps{
		auth:              routerTestAuth(),
		sessionCookieName: "session",
	})

	found := map[string]bool{}
	if err := chi.Walk(router, func(method string, route string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		found[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}

	for _, route := range []string{
		"GET /wachtwoord-vergeten",
		"POST /wachtwoord-vergeten",
		"GET /wachtwoord-reset/{token}",
		"POST /wachtwoord-reset/{token}",
	} {
		if !found[route] {
			t.Errorf("expected route %q to be registered", route)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/wachtwoord-vergeten", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /wachtwoord-vergeten status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "" {
		t.Fatalf("password reset page should be public, got redirect to %q", location)
	}
	if body := rec.Body.String(); !strings.Contains(body, "Wachtwoord vergeten") || !strings.Contains(body, `hx-post="/wachtwoord-vergeten"`) {
		t.Fatalf("unexpected password reset page body")
	}
}

func TestRouterRequiresLoginForBeerRoutes(t *testing.T) {
	silenceRouterLogs(t)
	router := newRouter(routerDeps{
		auth:              routerTestAuth(),
		sessionCookieName: "session",
	})

	cases := []struct {
		method string
		target string
		path   string
	}{
		{method: http.MethodGet, target: "/leden/beer-en-pas", path: "/leden/beer-en-pas"},
		{method: http.MethodGet, target: "/leden/beer-en-pas?from=2026-12-01&to=2026-12-31", path: "/leden/beer-en-pas"},
		{method: http.MethodGet, target: "/leden/beer-en-pas/export.csv?from=2026-12-01&to=2026-12-31", path: "/leden/beer-en-pas/export.csv"},
		{method: http.MethodGet, target: "/leden/beer-en-pas/groep/5", path: "/leden/beer-en-pas/groep/5"},
		{method: http.MethodGet, target: "/leden/beer-en-pas/groep/5/export.csv?from=2026-12-01&to=2026-12-31", path: "/leden/beer-en-pas/groep/5/export.csv"},
		{method: http.MethodGet, target: "/admin/pas", path: "/admin/pas"},
		{method: http.MethodPost, target: "/admin/pas/sync", path: "/admin/pas/sync"},
		{method: http.MethodPost, target: "/admin/pas/sync-day", path: "/admin/pas/sync-day"},
		{method: http.MethodPost, target: "/admin/testmail", path: "/admin/testmail"},
		{method: http.MethodGet, target: "/fotowidget", path: "/fotowidget"},
		{method: http.MethodGet, target: "/media", path: "/media"},
		{method: http.MethodGet, target: "/media/fotos", path: "/media/fotos"},
		{method: http.MethodGet, target: "/media/fotos/7", path: "/media/fotos/7"},
		{method: http.MethodGet, target: "/media/muziek", path: "/media/muziek"},
		{method: http.MethodGet, target: "/media/muziek/bestand/5", path: "/media/muziek/bestand/5"},
		{method: http.MethodGet, target: "/media/muziek/bestand/5/download", path: "/media/muziek/bestand/5/download"},
		{method: http.MethodGet, target: "/media/bestand/7/foto.jpg", path: "/media/bestand/7/foto.jpg"},
		{method: http.MethodGet, target: "/media/thumbnail/7/thumb.jpg", path: "/media/thumbnail/7/thumb.jpg"},
		{method: http.MethodGet, target: "/media/foto/7/foto.jpg", path: "/media/foto/7/foto.jpg"},
		{method: http.MethodGet, target: "/media/bromtol", path: "/media/bromtol"},
		{method: http.MethodGet, target: "/media/bromtol/7/pdf", path: "/media/bromtol/7/pdf"},
		{method: http.MethodGet, target: "/media/bromtol/7/thumbnail", path: "/media/bromtol/7/thumbnail"},
		{method: http.MethodGet, target: "/media/bromtol/beheer", path: "/media/bromtol/beheer"},
		{method: http.MethodGet, target: "/media/bromtol/beheer/nieuw", path: "/media/bromtol/beheer/nieuw"},
		{method: http.MethodPost, target: "/media/bromtol/beheer", path: "/media/bromtol/beheer"},
		{method: http.MethodPost, target: "/media/bromtol/beheer/7/delete", path: "/media/bromtol/beheer/7/delete"},
		{method: http.MethodGet, target: "/media/beheer", path: "/media/beheer"},
		{method: http.MethodGet, target: "/media/beheer/upload", path: "/media/beheer/upload"},
		{method: http.MethodPost, target: "/media/beheer/upload", path: "/media/beheer/upload"},
		{method: http.MethodPost, target: "/media/beheer/7/bestanden", path: "/media/beheer/7/bestanden"},
		{method: http.MethodPost, target: "/media/beheer/7/bestanden/hernoemen", path: "/media/beheer/7/bestanden/hernoemen"},
		{method: http.MethodPost, target: "/media/beheer/7/bestanden/verwijderen", path: "/media/beheer/7/bestanden/verwijderen"},
		{method: http.MethodPost, target: "/media/beheer/7/thumbnail", path: "/media/beheer/7/thumbnail"},
		{method: http.MethodPost, target: "/media/beheer/7/publication", path: "/media/beheer/7/publication"},
		{method: http.MethodGet, target: "/leden/woonkaart", path: "/leden/woonkaart"},
		{method: http.MethodGet, target: "/leden/downloads", path: "/leden/downloads"},
		{method: http.MethodGet, target: "/leden/downloads/bestand/5", path: "/leden/downloads/bestand/5"},
		{method: http.MethodGet, target: "/admin/downloads", path: "/admin/downloads"},
		{method: http.MethodGet, target: "/admin/downloads/koppen/nieuw", path: "/admin/downloads/koppen/nieuw"},
		{method: http.MethodPost, target: "/admin/downloads/koppen", path: "/admin/downloads/koppen"},
		{method: http.MethodGet, target: "/leden/afschrijfmap", path: "/leden/afschrijfmap"},
		{method: http.MethodGet, target: "/leden/afschrijfmap/nieuw", path: "/leden/afschrijfmap/nieuw"},
		{method: http.MethodPost, target: "/leden/afschrijfmap/nieuw", path: "/leden/afschrijfmap/nieuw"},
		{method: http.MethodPost, target: "/leden/afschrijfmap/voorbeeld", path: "/leden/afschrijfmap/voorbeeld"},
		{method: http.MethodGet, target: "/leden/afschrijfmap/mijn", path: "/leden/afschrijfmap/mijn"},
		{method: http.MethodGet, target: "/admin/afschrijfmap", path: "/admin/afschrijfmap"},
		{method: http.MethodGet, target: "/admin/afschrijfmap/objecten", path: "/admin/afschrijfmap/objecten"},
		{method: http.MethodPost, target: "/admin/afschrijfmap/blokkades", path: "/admin/afschrijfmap/blokkades"},
		{method: http.MethodGet, target: "/admin/muziek", path: "/admin/muziek"},
		{method: http.MethodGet, target: "/admin/muziek/koppen/nieuw", path: "/admin/muziek/koppen/nieuw"},
		{method: http.MethodPost, target: "/admin/muziek/koppen", path: "/admin/muziek/koppen"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusFound {
				t.Fatalf("expected 302 redirect, got %d: %s", rec.Code, rec.Body.String())
			}
			wantLocation := "/login?redirect=" + tc.path
			if location := rec.Header().Get("Location"); location != wantLocation {
				t.Fatalf("Location = %q, want %q", location, wantLocation)
			}
		})
	}
}

func TestRouterForbidsMediaManagementWithoutPermission(t *testing.T) {
	silenceRouterLogs(t)
	auth := m.NewAuthMiddleware(&routerSessionStore{
		users: map[string]*store.User{
			"sess-1:7": {ID: 7, UserType: "lid"},
		},
	}, "session")
	router := newRouter(routerDeps{
		auth:              auth,
		sessionCookieName: "session",
	})

	for _, target := range []string{
		"/media/beheer",
		"/media/bromtol/beheer",
		"/media/bromtol/beheer/nieuw",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.AddCookie(routerSessionCookie("sess-1", 7))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s status = %d, want 403 for member without media permission", target, rec.Code)
		}
	}
}

func TestRouterRedirectsNonAdminAwayFromAdminBeerActions(t *testing.T) {
	silenceRouterLogs(t)
	auth := m.NewAuthMiddleware(&routerSessionStore{
		users: map[string]*store.User{
			"sess-1:7": {ID: 7, UserType: "lid"},
		},
	}, "session")
	router := newRouter(routerDeps{
		auth:              auth,
		sessionCookieName: "session",
	})

	cases := []struct {
		method string
		target string
	}{
		{method: http.MethodGet, target: "/admin/pas"},
		{method: http.MethodPost, target: "/admin/pas/sync"},
		{method: http.MethodPost, target: "/admin/pas/sync-day"},
		{method: http.MethodPost, target: "/admin/testmail"},
		{method: http.MethodGet, target: "/admin/downloads"},
		{method: http.MethodGet, target: "/admin/downloads/koppen/nieuw"},
		{method: http.MethodPost, target: "/admin/downloads/koppen"},
		{method: http.MethodGet, target: "/admin/afschrijfmap"},
		{method: http.MethodGet, target: "/admin/afschrijfmap/objecten"},
		{method: http.MethodPost, target: "/admin/afschrijfmap/blokkades"},
		{method: http.MethodGet, target: "/admin/muziek"},
		{method: http.MethodGet, target: "/admin/muziek/koppen/nieuw"},
		{method: http.MethodPost, target: "/admin/muziek/koppen"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			req.AddCookie(routerSessionCookie("sess-1", 7))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusFound {
				t.Fatalf("expected 302 redirect, got %d: %s", rec.Code, rec.Body.String())
			}
			if location := rec.Header().Get("Location"); location != "/" {
				t.Fatalf("Location = %q, want %q", location, "/")
			}
		})
	}
}
