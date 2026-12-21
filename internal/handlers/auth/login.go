package auth

import (
	b64 "encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/hash"
	"sjb_site/internal/store"
	authtemplates "sjb_site/internal/templates/auth"
)

type LoginHandler struct {
	userStore         store.UserStore
	sessionStore      store.SessionStore
	passwordhash      hash.PasswordHash
	sessionCookieName string
}

type LoginHandlerParams struct {
	UserStore         store.UserStore
	SessionStore      store.SessionStore
	PasswordHash      hash.PasswordHash
	SessionCookieName string
}

func NewLoginHandler(params LoginHandlerParams) *LoginHandler {
	return &LoginHandler{
		userStore:         params.UserStore,
		sessionStore:      params.SessionStore,
		passwordhash:      params.PasswordHash,
		sessionCookieName: params.SessionCookieName,
	}
}

func safeRedirectTarget(target string) string {
	if target == "" || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return "/"
	}
	return target
}

func (h *LoginHandler) Show(w http.ResponseWriter, r *http.Request) {
	target := safeRedirectTarget(r.URL.Query().Get("redirect"))
	handlers.RenderPage(w, r, "Sint Jansbrug - Login", authtemplates.Login(target))
}

func (h *LoginHandler) Login(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	user, err := h.userStore.GetUser(username)
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusUnauthorized, authtemplates.LoginError())
		return
	}

	passwordIsValid, err := h.passwordhash.ComparePasswordAndHash(password, user.Password)
	if err != nil || !passwordIsValid {
		handlers.RenderStatusTemplate(w, r, http.StatusUnauthorized, authtemplates.LoginError())
		return
	}

	session, err := h.sessionStore.CreateSession(&store.Session{
		UserID: user.ID,
	})
	if err != nil {
		http.Error(w, "Error creating session", http.StatusInternalServerError)
		return
	}

	cookieValue := b64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%s:%d", session.SessionID, user.ID))

	cookie := http.Cookie{
		Name:     h.sessionCookieName,
		Value:    cookieValue,
		Expires:  time.Now().Add(365 * 24 * time.Hour),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
	http.SetCookie(w, &cookie)

	w.Header().Set("HX-Redirect", safeRedirectTarget(r.URL.Query().Get("redirect")))
	w.WriteHeader(http.StatusOK)
}

func (h *LoginHandler) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:    h.sessionCookieName,
		MaxAge:  -1,
		Expires: time.Now().Add(-100 * time.Hour),
		Path:    "/",
	})

	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusOK)
}
