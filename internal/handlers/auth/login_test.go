package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type stubUserStore struct {
	user        *store.User
	err         error
	gotUsername string
}

func (s *stubUserStore) CreateUser(string, string) error { return nil }

func (s *stubUserStore) GetUser(username string) (*store.User, error) {
	s.gotUsername = username
	return s.user, s.err
}

func (s *stubUserStore) GetUserById(string) (*store.User, error) { return nil, nil }

func (s *stubUserStore) SearchUsers(string) (*[]store.User, error) { return nil, nil }

func (s *stubUserStore) SearchDirectory(string) (*[]store.DirectoryEntry, error) {
	return nil, nil
}

func (s *stubUserStore) GetUsersByJaarlaag(int) (*store.UserCohort, error) { return nil, nil }

func (s *stubUserStore) PatchUser(store.User) error { return nil }

func (s *stubUserStore) DeleteUser(string) error { return nil }

type stubSessionStore struct {
	session *store.Session
	created *store.Session
	err     error
}

func (s *stubSessionStore) CreateSession(session *store.Session) (*store.Session, error) {
	s.created = session
	return s.session, s.err
}

func (s *stubSessionStore) GetUserFromSession(string, string) (*store.User, error) {
	return nil, nil
}

type stubPasswordHash struct {
	matches     bool
	err         error
	calls       int
	password    string
	encodedHash string
}

func (s *stubPasswordHash) ComparePasswordAndHash(password, encodedHash string) (bool, error) {
	s.calls++
	s.password = password
	s.encodedHash = encodedHash
	return s.matches, s.err
}

func (s *stubPasswordHash) GenerateFromPassword(string) (string, error) { return "", nil }

type stubTurnstileVerifier struct {
	valid    bool
	err      error
	calls    int
	token    string
	remoteIP string
}

func (s *stubTurnstileVerifier) Verify(_ context.Context, token, remoteIP string) (bool, error) {
	s.calls++
	s.token = token
	s.remoteIP = remoteIP
	return s.valid, s.err
}

func TestLoginPageUsesFixedWidthFormContainer(t *testing.T) {
	handler := NewLoginHandler(LoginHandlerParams{})
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()
	handler.Show(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="flex min-h-full w-full flex-col justify-center px-6 py-12 lg:px-8"`) {
		t.Fatalf("login page container should span the available width")
	}
	if !strings.Contains(body, `class="mt-10 mx-auto w-full max-w-sm"`) {
		t.Fatalf("login form container should have a fixed max width at all breakpoints")
	}
	if strings.Contains(body, `class="mt-10 sm:mx-auto sm:w-full sm:max-w-sm"`) {
		t.Fatalf("login form container still uses breakpoint-dependent width classes")
	}
}

func TestLoginPageLoadsTurnstileOnlyWhenConfigured(t *testing.T) {
	renderPage := func(t *testing.T, siteKey string) string {
		t.Helper()
		handler := NewLoginHandler(LoginHandlerParams{TurnstileSiteKey: siteKey})
		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		rec := httptest.NewRecorder()
		handler.Show(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	body := renderPage(t, "  site-key  ")
	for _, want := range []string{
		`src="https://challenges.cloudflare.com/turnstile/v0/api.js"`,
		`class="cf-turnstile"`,
		`data-sitekey="site-key"`,
		`data-language="nl"`,
		`hx-on::response-error`,
		`window.turnstile.reset()`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in configured login page, got %s", want, body)
		}
	}

	withoutCaptcha := renderPage(t, "")
	for _, forbidden := range []string{
		"challenges.cloudflare.com",
		"cf-turnstile",
		"data-sitekey",
	} {
		if strings.Contains(withoutCaptcha, forbidden) {
			t.Fatalf("unconfigured login page must not contain %q", forbidden)
		}
	}
}

func TestLoginRequiresValidTurnstileToken(t *testing.T) {
	user := &store.User{ID: 1, Email: "test@example.com", Password: "password"}

	t.Run("valid token logs in", func(t *testing.T) {
		userStore := &stubUserStore{user: user}
		sessionStore := &stubSessionStore{session: &store.Session{UserID: user.ID, SessionID: "sessionId"}}
		passwordHash := &stubPasswordHash{matches: true}
		verifier := &stubTurnstileVerifier{valid: true}

		handler := NewLoginHandler(LoginHandlerParams{
			UserStore:         userStore,
			SessionStore:      sessionStore,
			PasswordHash:      passwordHash,
			SessionCookieName: "session",
			TurnstileVerifier: verifier,
		})
		form := url.Values{"username": {"test@example.com"}, "password": {"password"}, "cf-turnstile-response": {"token-123"}}
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "203.0.113.5:4321"
		rec := httptest.NewRecorder()

		handler.Login(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("HX-Redirect") != "/" {
			t.Fatalf("HX-Redirect = %q, want /", rec.Header().Get("HX-Redirect"))
		}
		if verifier.calls != 1 || verifier.token != "token-123" || verifier.remoteIP != "203.0.113.5" {
			t.Fatalf("verifier call = calls:%d token:%q remoteIP:%q", verifier.calls, verifier.token, verifier.remoteIP)
		}
		if userStore.gotUsername != "test@example.com" || passwordHash.calls != 1 || sessionStore.created == nil {
			t.Fatalf("login did not continue after valid captcha: username=%q passwordCalls=%d session=%+v", userStore.gotUsername, passwordHash.calls, sessionStore.created)
		}
	})

	t.Run("rejected token stops before credential lookup", func(t *testing.T) {
		userStore := &stubUserStore{user: user}
		sessionStore := &stubSessionStore{session: &store.Session{UserID: user.ID, SessionID: "sessionId"}}
		passwordHash := &stubPasswordHash{matches: true}
		verifier := &stubTurnstileVerifier{valid: false}

		handler := NewLoginHandler(LoginHandlerParams{
			UserStore:         userStore,
			SessionStore:      sessionStore,
			PasswordHash:      passwordHash,
			SessionCookieName: "session",
			TurnstileVerifier: verifier,
		})
		form := url.Values{"username": {"test@example.com"}, "password": {"password"}, "cf-turnstile-response": {"bad-token"}}
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		handler.Login(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "De captcha-controle is mislukt.") {
			t.Fatalf("unexpected captcha error body: %s", rec.Body.String())
		}
		if verifier.calls != 1 || verifier.token != "bad-token" {
			t.Fatalf("verifier call = calls:%d token:%q", verifier.calls, verifier.token)
		}
		if userStore.gotUsername != "" || passwordHash.calls != 0 || sessionStore.created != nil {
			t.Fatalf("credentials should not be checked after failed captcha")
		}
	})

	t.Run("verification error rejects login", func(t *testing.T) {
		userStore := &stubUserStore{user: user}
		verifier := &stubTurnstileVerifier{err: errors.New("siteverify down")}
		handler := NewLoginHandler(LoginHandlerParams{
			UserStore:         userStore,
			PasswordHash:      &stubPasswordHash{matches: true},
			SessionCookieName: "session",
			TurnstileVerifier: verifier,
		})
		form := url.Values{"username": {"test@example.com"}, "password": {"password"}, "cf-turnstile-response": {"token-123"}}
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		handler.Login(rec, req)

		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "De captcha-controle is mislukt.") {
			t.Fatalf("unexpected response: status=%d body=%s", rec.Code, rec.Body.String())
		}
		if userStore.gotUsername != "" {
			t.Fatalf("user lookup should not happen after verification error")
		}
	})

	t.Run("missing token is rejected without calling verifier", func(t *testing.T) {
		userStore := &stubUserStore{user: user}
		verifier := &stubTurnstileVerifier{valid: true}
		handler := NewLoginHandler(LoginHandlerParams{
			UserStore:         userStore,
			PasswordHash:      &stubPasswordHash{matches: true},
			SessionCookieName: "session",
			TurnstileVerifier: verifier,
		})
		form := url.Values{"username": {"test@example.com"}, "password": {"password"}}
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		handler.Login(rec, req)

		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "De captcha-controle is mislukt.") {
			t.Fatalf("unexpected response: status=%d body=%s", rec.Code, rec.Body.String())
		}
		if verifier.calls != 0 {
			t.Fatalf("verifier called %d times for missing token, want 0", verifier.calls)
		}
		if userStore.gotUsername != "" {
			t.Fatalf("user lookup should not happen without captcha token")
		}
	})
}

func TestLogin(t *testing.T) {
	user := &store.User{ID: 1, Email: "test@example.com", Password: "password"}

	testCases := []struct {
		name                         string
		email                        string
		password                     string
		expectedStatusCode           int
		getUserResult                *store.User
		comparePasswordAndHashResult bool
		getUserError                 error
		createSessionResult          *store.Session
		expectedCookie               *http.Cookie
	}{
		{
			name:                         "success",
			email:                        user.Email,
			password:                     user.Password,
			comparePasswordAndHashResult: true,
			getUserResult:                user,
			createSessionResult:          &store.Session{UserID: 1, SessionID: "sessionId"},
			expectedStatusCode:           http.StatusOK,
			expectedCookie: &http.Cookie{
				Name:     "session",
				Value:    base64.StdEncoding.EncodeToString([]byte("sessionId:1")),
				HttpOnly: true,
			},
		},
		{
			name:               "fail - user not found",
			email:              user.Email,
			password:           user.Password,
			getUserResult:      nil,
			getUserError:       gorm.ErrRecordNotFound,
			expectedStatusCode: http.StatusUnauthorized,
		},
		{
			name:                         "fail - invalid password",
			email:                        user.Email,
			password:                     user.Password,
			getUserResult:                user,
			comparePasswordAndHashResult: false,
			expectedStatusCode:           http.StatusUnauthorized,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			userStore := &stubUserStore{user: tc.getUserResult, err: tc.getUserError}
			sessionStore := &stubSessionStore{session: tc.createSessionResult}
			passwordHash := &stubPasswordHash{matches: tc.comparePasswordAndHashResult}

			handler := NewLoginHandler(LoginHandlerParams{
				UserStore:         userStore,
				SessionStore:      sessionStore,
				PasswordHash:      passwordHash,
				SessionCookieName: "session",
			})
			body := bytes.NewBufferString("username=" + tc.email + "&password=" + tc.password)
			req, _ := http.NewRequest("POST", "/", body)
			req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
			rr := httptest.NewRecorder()

			handler.Login(rr, req)

			if rr.Code != tc.expectedStatusCode {
				t.Errorf("handler returned wrong status code: got %v want %v", rr.Code, tc.expectedStatusCode)
			}
			if userStore.gotUsername != tc.email {
				t.Errorf("GetUser called with %q, want %q", userStore.gotUsername, tc.email)
			}
			if tc.getUserResult != nil {
				if passwordHash.calls != 1 {
					t.Errorf("ComparePasswordAndHash called %d times, want 1", passwordHash.calls)
				}
				if passwordHash.password != tc.password || passwordHash.encodedHash != tc.getUserResult.Password {
					t.Errorf("ComparePasswordAndHash called with (%q, %q), want (%q, %q)", passwordHash.password, passwordHash.encodedHash, tc.password, tc.getUserResult.Password)
				}
			} else if passwordHash.calls != 0 {
				t.Errorf("ComparePasswordAndHash called %d times, want 0", passwordHash.calls)
			}
			if tc.createSessionResult != nil {
				if sessionStore.created == nil || sessionStore.created.UserID != tc.getUserResult.ID {
					t.Errorf("CreateSession called with %+v, want UserID %d", sessionStore.created, tc.getUserResult.ID)
				}
			} else if sessionStore.created != nil {
				t.Errorf("unexpected CreateSession call with %+v", sessionStore.created)
			}

			cookies := rr.Result().Cookies()
			if tc.expectedCookie != nil {
				if len(cookies) == 0 {
					t.Fatalf("handler did not set a session cookie")
				}
				sessionCookie := cookies[0]
				if tc.expectedCookie.Name != sessionCookie.Name {
					t.Errorf("handler returned wrong cookie name: got %v want %v", sessionCookie.Name, tc.expectedCookie.Name)
				}
				if tc.expectedCookie.Value != sessionCookie.Value {
					t.Errorf("handler returned wrong cookie value: got %v want %v", sessionCookie.Value, tc.expectedCookie.Value)
				}
				if tc.expectedCookie.HttpOnly != sessionCookie.HttpOnly {
					t.Errorf("handler returned wrong cookie HttpOnly: got %v want %v", sessionCookie.HttpOnly, tc.expectedCookie.HttpOnly)
				}
			} else if len(cookies) != 0 {
				t.Errorf("handler returned unexpected cookies: got %v", cookies)
			}
		})
	}
}
