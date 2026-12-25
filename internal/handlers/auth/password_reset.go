package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/hash"
	"sjb_site/internal/mail"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	authtemplates "sjb_site/internal/templates/auth"

	"github.com/go-chi/chi/v5"
)

const (
	defaultPasswordResetTTL = time.Hour
	passwordResetTokenSize  = 32
)

type PasswordResetHandler struct {
	userStore     store.UserStore
	resetStore    store.PasswordResetStore
	passwordHash  hash.PasswordHash
	mailer        mail.Mailer
	baseURL       string
	resetTTL      time.Duration
	now           func() time.Time
	generateToken func() (string, error)
	logger        *slog.Logger
}

type PasswordResetHandlerParams struct {
	UserStore      store.UserStore
	PasswordReset  store.PasswordResetStore
	PasswordHash   hash.PasswordHash
	Mailer         mail.Mailer
	BaseURL        string
	ResetTTL       time.Duration
	Now            func() time.Time
	TokenGenerator func() (string, error)
	Logger         *slog.Logger
}

func NewPasswordResetHandler(params PasswordResetHandlerParams) *PasswordResetHandler {
	ttl := params.ResetTTL
	if ttl <= 0 {
		ttl = defaultPasswordResetTTL
	}
	now := params.Now
	if now == nil {
		now = time.Now
	}
	tokenGenerator := params.TokenGenerator
	if tokenGenerator == nil {
		tokenGenerator = generatePasswordResetToken
	}
	logger := params.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &PasswordResetHandler{
		userStore:     params.UserStore,
		resetStore:    params.PasswordReset,
		passwordHash:  params.PasswordHash,
		mailer:        params.Mailer,
		baseURL:       strings.TrimRight(strings.TrimSpace(params.BaseURL), "/"),
		resetTTL:      ttl,
		now:           now,
		generateToken: tokenGenerator,
		logger:        logger,
	}
}

func generatePasswordResetToken() (string, error) {
	bytes := make([]byte, passwordResetTokenSize)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func hashPasswordResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func setPasswordResetHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
}

func (h *PasswordResetHandler) ShowForgotPassword(w http.ResponseWriter, r *http.Request) {
	setPasswordResetHeaders(w)
	handlers.RenderPage(w, r, "Wachtwoord vergeten - Sint Jansbrug", authtemplates.ForgotPasswordPage())
}

func (h *PasswordResetHandler) RequestReset(w http.ResponseWriter, r *http.Request) {
	setPasswordResetHeaders(w)

	username := strings.TrimSpace(r.FormValue("username"))
	if username == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, authtemplates.ForgotPasswordError("Vul je gebruikersnaam in."))
		return
	}

	// Generate the token before looking up the account so unknown usernames
	// and existing accounts go through the same response path.
	token, err := h.generateToken()
	if err != nil {
		h.logger.Error("Wachtwoordherstellink genereren mislukt", slog.Any("err", err))
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, authtemplates.ForgotPasswordError("Er ging iets mis. Probeer het later opnieuw."))
		return
	}

	user, err := h.userStore.GetUser(username)
	if err == nil && user != nil {
		h.sendResetMail(r, user, token)
	}

	// Always return the same confirmation for existing and unknown accounts to
	// avoid account enumeration.
	handlers.RenderTemplate(w, r, authtemplates.ForgotPasswordSuccess())
}

func (h *PasswordResetHandler) sendResetMail(r *http.Request, user *store.User, token string) {
	if strings.TrimSpace(user.Email) == "" {
		h.logger.Warn("Wachtwoordreset niet verstuurd: lid heeft geen e-mailadres", slog.Uint64("user_id", uint64(user.ID)))
		return
	}
	if h.resetStore == nil || h.mailer == nil {
		h.logger.Error("Wachtwoordreset niet verstuurd: opslag of mailer niet geconfigureerd", slog.Uint64("user_id", uint64(user.ID)))
		return
	}

	expiresAt := h.now().Add(h.resetTTL)
	tokenHash := hashPasswordResetToken(token)
	if err := h.resetStore.CreatePasswordResetToken(user.ID, tokenHash, expiresAt); err != nil {
		h.logger.Error("Wachtwoordreset-token opslaan mislukt", slog.Uint64("user_id", uint64(user.ID)), slog.Any("err", err))
		return
	}

	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" {
		name = user.Username
	}
	resetURL := h.buildResetURL(r, token)
	body := fmt.Sprintf(`Hallo %s,

Je hebt gevraagd om het wachtwoord van je account (%s) opnieuw in te stellen.
Open de volgende eenmalige link om een nieuw wachtwoord te kiezen:

%s

De link is geldig tot %s en kan maar één keer worden gebruikt.
Heb je dit niet aangevraagd? Negeer deze e-mail; je huidige wachtwoord blijft geldig.

Met Gevoelens van Broederlijcken Liiefde,
Sint Jansbrug
`, name, user.Username, resetURL, expiresAt.Format("02-01-2006 15:04 MST"))

	message := mail.Message{
		To:       strings.TrimSpace(user.Email),
		Subject:  "Wachtwoord opnieuw instellen - Sint Jansbrug",
		TextBody: body,
	}
	if err := h.mailer.SendMail(r.Context(), message); err != nil {
		// The request still receives the generic confirmation. The error is
		// logged without the token so production logs do not expose it.
		h.logger.Error("Wachtwoordreset-e-mail versturen mislukt", slog.Uint64("user_id", uint64(user.ID)), slog.Any("err", err))
	}
}

func (h *PasswordResetHandler) buildResetURL(r *http.Request, token string) string {
	base := h.baseURL
	if base == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); strings.EqualFold(forwarded, "https") {
			scheme = "https"
		} else if strings.EqualFold(forwarded, "http") {
			scheme = "http"
		}
		host := strings.TrimSpace(r.Host)
		if host == "" {
			host = "localhost"
		}
		base = scheme + "://" + host
	}
	return strings.TrimRight(base, "/") + "/wachtwoord-reset/" + url.PathEscape(token)
}

func (h *PasswordResetHandler) renderInvalidResetPage(w http.ResponseWriter, r *http.Request, status int) {
	handlers.RenderStatusTemplate(w, r, status, templates.Layout(
		authtemplates.PasswordResetInvalidPage(),
		"Herstellink ongeldig - Sint Jansbrug",
	))
}

func (h *PasswordResetHandler) ShowResetPassword(w http.ResponseWriter, r *http.Request) {
	setPasswordResetHeaders(w)
	token := chi.URLParam(r, "token")

	err := store.ErrPasswordResetTokenInvalid
	if h.resetStore != nil {
		err = h.resetStore.ValidatePasswordResetToken(hashPasswordResetToken(token))
	}
	if err != nil {
		if errors.Is(err, store.ErrPasswordResetTokenInvalid) {
			h.renderInvalidResetPage(w, r, http.StatusBadRequest)
			return
		}
		h.logger.Error("Wachtwoordherstellink controleren mislukt", slog.Any("err", err))
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, templates.Layout(
			authtemplates.PasswordResetError("Er ging iets mis. Probeer het later opnieuw."),
			"Wachtwoord opnieuw instellen - Sint Jansbrug",
		))
		return
	}

	handlers.RenderPage(w, r, "Wachtwoord opnieuw instellen - Sint Jansbrug", authtemplates.PasswordResetPage(token))
}

func (h *PasswordResetHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	setPasswordResetHeaders(w)
	token := chi.URLParam(r, "token")
	password := r.FormValue("password")
	passwordConfirm := r.FormValue("password_confirm")

	if password == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, authtemplates.PasswordResetError("Vul een nieuw wachtwoord in."))
		return
	}
	if password != passwordConfirm {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, authtemplates.PasswordResetError("De wachtwoorden komen niet overeen."))
		return
	}
	if h.resetStore == nil || h.passwordHash == nil {
		h.logger.Error("Wachtwoordreset niet mogelijk: opslag of hasher niet geconfigureerd")
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, authtemplates.PasswordResetError("Er ging iets mis. Probeer het later opnieuw."))
		return
	}

	passwordHash, err := h.passwordHash.GenerateFromPassword(password)
	if err != nil {
		h.logger.Error("Nieuw wachtwoord hashen mislukt", slog.Any("err", err))
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, authtemplates.PasswordResetError("Er ging iets mis. Probeer het later opnieuw."))
		return
	}

	err = h.resetStore.ConsumePasswordResetToken(hashPasswordResetToken(token), passwordHash)
	if err != nil {
		if errors.Is(err, store.ErrPasswordResetTokenInvalid) {
			handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, authtemplates.PasswordResetInvalidNotice())
			return
		}
		h.logger.Error("Wachtwoordreset opslaan mislukt", slog.Any("err", err))
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, authtemplates.PasswordResetError("Er ging iets mis. Probeer het later opnieuw."))
		return
	}

	handlers.RenderTemplate(w, r, authtemplates.PasswordResetSuccess())
}
