package auth

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/mail"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type resetTestClock struct {
	now time.Time
}

func (c *resetTestClock) Now() time.Time {
	return c.now
}

func (c *resetTestClock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

type resetUserStore struct {
	*stubUserStore
	users map[string]*store.User
}

func (s *resetUserStore) GetUser(username string) (*store.User, error) {
	user, ok := s.users[username]
	if !ok {
		return nil, errors.New("not found")
	}
	found := *user
	return &found, nil
}

type resetRecordingMailer struct {
	messages []mail.Message
	err      error
}

func (m *resetRecordingMailer) SendMail(ctx context.Context, message mail.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.err != nil {
		return m.err
	}
	m.messages = append(m.messages, message)
	return nil
}

type resetPasswordHash struct {
	generated []string
	result    string
	err       error
}

func (h *resetPasswordHash) ComparePasswordAndHash(string, string) (bool, error) {
	return false, nil
}

func (h *resetPasswordHash) GenerateFromPassword(password string) (string, error) {
	h.generated = append(h.generated, password)
	if h.err != nil {
		return "", h.err
	}
	if h.result != "" {
		return h.result, nil
	}
	return "hashed:" + password, nil
}

type fakeResetToken struct {
	userID    uint
	expiresAt time.Time
	usedAt    *time.Time
}

type fakeCreatedResetToken struct {
	userID    uint
	tokenHash string
	expiresAt time.Time
}

type fakePasswordResetStore struct {
	now        func() time.Time
	tokens     map[string]*fakeResetToken
	created    []fakeCreatedResetToken
	createErr  error
	checkErr   error
	consumeErr error

	validateCalls      int
	consumeCalls       int
	successfulConsumes int
	passwordByUser     map[uint]string
	consumedHashes     []string
}

func newFakePasswordResetStore(now func() time.Time) *fakePasswordResetStore {
	return &fakePasswordResetStore{
		now:            now,
		tokens:         make(map[string]*fakeResetToken),
		passwordByUser: make(map[uint]string),
	}
}

func (s *fakePasswordResetStore) CreatePasswordResetToken(userID uint, tokenHash string, expiresAt time.Time) error {
	if s.createErr != nil {
		return s.createErr
	}
	now := s.now()
	for _, token := range s.tokens {
		if token.userID == userID && token.usedAt == nil {
			usedAt := now
			token.usedAt = &usedAt
		}
	}
	s.tokens[tokenHash] = &fakeResetToken{userID: userID, expiresAt: expiresAt}
	s.created = append(s.created, fakeCreatedResetToken{userID: userID, tokenHash: tokenHash, expiresAt: expiresAt})
	return nil
}

func (s *fakePasswordResetStore) active(tokenHash string) *fakeResetToken {
	token, ok := s.tokens[tokenHash]
	if !ok || token.usedAt != nil || !token.expiresAt.After(s.now()) {
		return nil
	}
	return token
}

func (s *fakePasswordResetStore) ValidatePasswordResetToken(tokenHash string) error {
	s.validateCalls++
	if s.checkErr != nil {
		return s.checkErr
	}
	if s.active(tokenHash) == nil {
		return store.ErrPasswordResetTokenInvalid
	}
	return nil
}

func (s *fakePasswordResetStore) ConsumePasswordResetToken(tokenHash string, newPasswordHash string) error {
	s.consumeCalls++
	if s.consumeErr != nil {
		return s.consumeErr
	}
	token := s.active(tokenHash)
	if token == nil {
		return store.ErrPasswordResetTokenInvalid
	}
	usedAt := s.now()
	token.usedAt = &usedAt
	s.successfulConsumes++
	s.passwordByUser[token.userID] = newPasswordHash
	s.consumedHashes = append(s.consumedHashes, newPasswordHash)
	return nil
}

func sequenceTokenGenerator(tokens ...string) func() (string, error) {
	index := 0
	return func() (string, error) {
		if index >= len(tokens) {
			return "", errors.New("no more test tokens")
		}
		token := tokens[index]
		index++
		return token, nil
	}
}

func resetTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func resetFormRequest(t *testing.T, method, target string, values url.Values) *http.Request {
	t.Helper()
	var body io.Reader
	if values != nil {
		body = strings.NewReader(values.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	if values != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req
}

func resetTokenRequest(t *testing.T, method, token string, values url.Values) *http.Request {
	t.Helper()
	req := resetFormRequest(t, method, "/wachtwoord-reset/"+token, values)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("token", token)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func extractResetTokenFromMail(t *testing.T, message mail.Message) string {
	t.Helper()
	const marker = "/wachtwoord-reset/"
	index := strings.Index(message.TextBody, marker)
	if index < 0 {
		t.Fatalf("mail body does not contain reset link: %q", message.TextBody)
	}
	rest := message.TextBody[index+len(marker):]
	end := strings.IndexAny(rest, "\r\n \t")
	if end < 0 {
		return rest
	}
	return rest[:end]
}

func newResetTestHandler(
	clock *resetTestClock,
	users map[string]*store.User,
	resetStore *fakePasswordResetStore,
	mailer mail.Mailer,
	passwordHash *resetPasswordHash,
	generator func() (string, error),
	baseURL string,
	ttl time.Duration,
) *PasswordResetHandler {
	if resetStore != nil && resetStore.now == nil {
		resetStore.now = clock.Now
	}
	return NewPasswordResetHandler(PasswordResetHandlerParams{
		UserStore:      &resetUserStore{stubUserStore: &stubUserStore{}, users: users},
		PasswordReset:  resetStore,
		PasswordHash:   passwordHash,
		Mailer:         mailer,
		BaseURL:        baseURL,
		ResetTTL:       ttl,
		Now:            clock.Now,
		TokenGenerator: generator,
		Logger:         resetTestLogger(),
	})
}

func TestGeneratePasswordResetTokenIsRandomURLSafeAndHashed(t *testing.T) {
	first, err := generatePasswordResetToken()
	if err != nil {
		t.Fatalf("generate first token: %v", err)
	}
	second, err := generatePasswordResetToken()
	if err != nil {
		t.Fatalf("generate second token: %v", err)
	}
	if first == second {
		t.Fatalf("generated tokens should differ")
	}
	if len(first) != 43 {
		t.Fatalf("token length = %d, want 43", len(first))
	}
	if strings.ContainsAny(first, "+/=") {
		t.Fatalf("token %q is not URL safe", first)
	}
	hash := hashPasswordResetToken(first)
	if len(hash) != 64 || hash == first || hash != hashPasswordResetToken(first) {
		t.Fatalf("unexpected token hash %q", hash)
	}
	if hash == hashPasswordResetToken(second) {
		t.Fatalf("different tokens should have different hashes")
	}
}

func TestShowForgotPasswordPage(t *testing.T) {
	handler := newResetTestHandler(&resetTestClock{now: time.Now()}, nil, nil, nil, nil, nil, "", 0)
	rec := httptest.NewRecorder()
	handler.ShowForgotPassword(rec, httptest.NewRequest(http.MethodGet, "/wachtwoord-vergeten", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Wachtwoord vergeten",
		`hx-post="/wachtwoord-vergeten"`,
		`hx-indicator="#forgot-password-spinner"`,
		`hx-disabled-elt="#forgot-password-submit"`,
		`id="forgot-password-submit"`,
		`id="forgot-password-spinner"`,
		"htmx-indicator",
		"animate-spin",
		"border-t-white",
		`name="username"`,
		`href="/login"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page does not contain %q", want)
		}
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q, want no-referrer", got)
	}
	buttonStart := strings.Index(body, `id="forgot-password-submit"`)
	if buttonStart < 0 {
		t.Fatalf("submit button not found in page")
	}
	buttonBody := body[buttonStart:]
	textIndex := strings.Index(buttonBody, "Herstellink aanvragen")
	spinnerIndex := strings.Index(buttonBody, `id="forgot-password-spinner"`)
	if textIndex < 0 || spinnerIndex < 0 || spinnerIndex < textIndex {
		t.Fatalf("spinner should be placed after the button text")
	}
}

func TestPasswordResetRequestStoresHashSendsLinkAndResetsOnce(t *testing.T) {
	clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	users := map[string]*store.User{
		"sanne.bakker": {
			ID:        7,
			FirstName: "Sanne",
			LastName:  "Bakker",
			Username:  "sanne.bakker",
			Email:     "sanne@example.nl",
		},
	}
	rawToken := "raw-token-123"
	resetStore := newFakePasswordResetStore(clock.Now)
	mailer := &resetRecordingMailer{}
	hasher := &resetPasswordHash{}
	handler := newResetTestHandler(clock, users, resetStore, mailer, hasher, sequenceTokenGenerator(rawToken), "https://sintjansbrug.nl/", time.Hour)

	req := resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"  sanne.bakker  "}})
	rec := httptest.NewRecorder()
	handler.RequestReset(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "eenmalige link") {
		t.Fatalf("expected generic confirmation, got %q", rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	if len(mailer.messages) != 1 {
		t.Fatalf("sent %d mails, want 1", len(mailer.messages))
	}
	message := mailer.messages[0]
	if message.To != "sanne@example.nl" {
		t.Fatalf("mail To = %q, want sanne@example.nl", message.To)
	}
	if !strings.Contains(message.Subject, "Wachtwoord opnieuw instellen") {
		t.Fatalf("unexpected mail subject %q", message.Subject)
	}
	wantLink := "https://sintjansbrug.nl/wachtwoord-reset/" + rawToken
	if !strings.Contains(message.TextBody, wantLink) {
		t.Fatalf("mail body %q does not contain %q", message.TextBody, wantLink)
	}
	if !strings.Contains(message.TextBody, "Sanne Bakker") {
		t.Fatalf("mail body should greet the member by name")
	}

	if len(resetStore.created) != 1 {
		t.Fatalf("created %d tokens, want 1", len(resetStore.created))
	}
	created := resetStore.created[0]
	if created.userID != 7 {
		t.Fatalf("token user ID = %d, want 7", created.userID)
	}
	if created.tokenHash == rawToken || created.tokenHash != hashPasswordResetToken(rawToken) {
		t.Fatalf("stored token hash = %q, want SHA-256 hash", created.tokenHash)
	}
	if _, storedRaw := resetStore.tokens[rawToken]; storedRaw {
		t.Fatalf("raw token must not be stored")
	}
	wantExpiry := clock.now.Add(time.Hour)
	if !created.expiresAt.Equal(wantExpiry) {
		t.Fatalf("token expiry = %v, want %v", created.expiresAt, wantExpiry)
	}

	getReq := resetTokenRequest(t, http.MethodGet, rawToken, nil)
	getRec := httptest.NewRecorder()
	handler.ShowResetPassword(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("reset page status = %d, want 200: %s", getRec.Code, getRec.Body.String())
	}
	getBody := getRec.Body.String()
	for _, want := range []string{"Nieuw wachtwoord kiezen", `hx-post="/wachtwoord-reset/` + rawToken + `"`, `name="password"`, `name="password_confirm"`} {
		if !strings.Contains(getBody, want) {
			t.Fatalf("reset page does not contain %q", want)
		}
	}

	resetRec := httptest.NewRecorder()
	handler.ResetPassword(resetRec, resetTokenRequest(t, http.MethodPost, rawToken, url.Values{
		"password":         {"nieuw-wachtwoord"},
		"password_confirm": {"nieuw-wachtwoord"},
	}))
	if resetRec.Code != http.StatusOK {
		t.Fatalf("reset status = %d, want 200: %s", resetRec.Code, resetRec.Body.String())
	}
	if !strings.Contains(resetRec.Body.String(), "Je wachtwoord is aangepast.") {
		t.Fatalf("expected success response, got %q", resetRec.Body.String())
	}
	if len(hasher.generated) != 1 || hasher.generated[0] != "nieuw-wachtwoord" {
		t.Fatalf("hashed passwords = %v, want [nieuw-wachtwoord]", hasher.generated)
	}
	if resetStore.successfulConsumes != 1 {
		t.Fatalf("successful consumes = %d, want 1", resetStore.successfulConsumes)
	}
	if resetStore.passwordByUser[7] != "hashed:nieuw-wachtwoord" {
		t.Fatalf("saved password hash = %q, want hashed:nieuw-wachtwoord", resetStore.passwordByUser[7])
	}

	// The token can only be used once, both for viewing and for submitting.
	reuseRec := httptest.NewRecorder()
	handler.ResetPassword(reuseRec, resetTokenRequest(t, http.MethodPost, rawToken, url.Values{
		"password":         {"nog-een-wachtwoord"},
		"password_confirm": {"nog-een-wachtwoord"},
	}))
	if reuseRec.Code != http.StatusBadRequest {
		t.Fatalf("reuse status = %d, want 400: %s", reuseRec.Code, reuseRec.Body.String())
	}
	if !strings.Contains(reuseRec.Body.String(), "ongeldig of verlopen") {
		t.Fatalf("expected invalid link notice, got %q", reuseRec.Body.String())
	}
	if resetStore.successfulConsumes != 1 || resetStore.passwordByUser[7] != "hashed:nieuw-wachtwoord" {
		t.Fatalf("reused token changed password: consumes=%d password=%q", resetStore.successfulConsumes, resetStore.passwordByUser[7])
	}

	viewReuseRec := httptest.NewRecorder()
	handler.ShowResetPassword(viewReuseRec, resetTokenRequest(t, http.MethodGet, rawToken, nil))
	if viewReuseRec.Code != http.StatusBadRequest {
		t.Fatalf("used token view status = %d, want 400", viewReuseRec.Code)
	}
	if !strings.Contains(viewReuseRec.Body.String(), "Herstellink ongeldig") || !strings.Contains(viewReuseRec.Body.String(), `href="/wachtwoord-vergeten"`) {
		t.Fatalf("expected invalid link page with request link, got %q", viewReuseRec.Body.String())
	}
}

func TestPasswordResetRequestDoesNotEnumerateAccounts(t *testing.T) {
	clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	users := map[string]*store.User{
		"bekend.lid": {ID: 3, FirstName: "Bekend", LastName: "Lid", Username: "bekend.lid", Email: "bekend@example.nl"},
	}
	resetStore := newFakePasswordResetStore(clock.Now)
	mailer := &resetRecordingMailer{}
	handler := newResetTestHandler(clock, users, resetStore, mailer, &resetPasswordHash{}, sequenceTokenGenerator("known-token", "unknown-token", "failure-token"), "", time.Hour)

	knownRec := httptest.NewRecorder()
	handler.RequestReset(knownRec, resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"bekend.lid"}}))
	unknownRec := httptest.NewRecorder()
	handler.RequestReset(unknownRec, resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"bestaat.niet"}}))

	if knownRec.Code != http.StatusOK || unknownRec.Code != http.StatusOK {
		t.Fatalf("statuses known=%d unknown=%d, want both 200", knownRec.Code, unknownRec.Code)
	}
	if knownRec.Body.String() != unknownRec.Body.String() {
		t.Fatalf("response differs between existing and unknown accounts:\nknown=%q\nunknown=%q", knownRec.Body.String(), unknownRec.Body.String())
	}
	if len(mailer.messages) != 1 {
		t.Fatalf("sent %d mails, want only 1 for existing account", len(mailer.messages))
	}

	emptyRec := httptest.NewRecorder()
	handler.RequestReset(emptyRec, resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"   "}}))
	if emptyRec.Code != http.StatusBadRequest || !strings.Contains(emptyRec.Body.String(), "Vul je gebruikersnaam in.") {
		t.Fatalf("empty username status=%d body=%q", emptyRec.Code, emptyRec.Body.String())
	}
	if len(mailer.messages) != 1 {
		t.Fatalf("empty username should not send mail")
	}

	// A mail transport failure is logged server-side but still returns the
	// same generic confirmation to the visitor.
	mailer.err = errors.New("smtp server onbereikbaar")
	failRec := httptest.NewRecorder()
	handler.RequestReset(failRec, resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"bekend.lid"}}))
	if failRec.Code != http.StatusOK || failRec.Body.String() != knownRec.Body.String() {
		t.Fatalf("mail failure response status=%d body=%q, want generic confirmation", failRec.Code, failRec.Body.String())
	}
	if strings.Contains(failRec.Body.String(), "known-token") || strings.Contains(failRec.Body.String(), "unknown-token") {
		t.Fatalf("response must not contain reset token")
	}
}

func TestPasswordResetRejectsExpiredAndSupersededTokens(t *testing.T) {
	clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	users := map[string]*store.User{
		"lid": {ID: 9, FirstName: "Test", LastName: "Lid", Username: "lid", Email: "lid@example.nl"},
	}
	resetStore := newFakePasswordResetStore(clock.Now)
	mailer := &resetRecordingMailer{}
	hasher := &resetPasswordHash{}
	handler := newResetTestHandler(clock, users, resetStore, mailer, hasher, sequenceTokenGenerator("first-token", "second-token"), "https://sintjansbrug.nl", time.Hour)

	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		handler.RequestReset(rec, resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"lid"}}))
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d", i+1, rec.Code)
		}
	}
	if len(mailer.messages) != 2 {
		t.Fatalf("sent %d mails, want 2", len(mailer.messages))
	}
	firstToken := extractResetTokenFromMail(t, mailer.messages[0])
	secondToken := extractResetTokenFromMail(t, mailer.messages[1])
	if firstToken != "first-token" || secondToken != "second-token" {
		t.Fatalf("tokens = %q, %q", firstToken, secondToken)
	}

	firstStoreToken := resetStore.tokens[hashPasswordResetToken(firstToken)]
	if firstStoreToken == nil || firstStoreToken.usedAt == nil {
		t.Fatalf("previous token should be invalidated after a new request")
	}
	secondStoreToken := resetStore.tokens[hashPasswordResetToken(secondToken)]
	if secondStoreToken == nil || secondStoreToken.usedAt != nil {
		t.Fatalf("newest token should still be active")
	}

	supersededRec := httptest.NewRecorder()
	handler.ShowResetPassword(supersededRec, resetTokenRequest(t, http.MethodGet, firstToken, nil))
	if supersededRec.Code != http.StatusBadRequest {
		t.Fatalf("superseded token status = %d, want 400", supersededRec.Code)
	}
	activeRec := httptest.NewRecorder()
	handler.ShowResetPassword(activeRec, resetTokenRequest(t, http.MethodGet, secondToken, nil))
	if activeRec.Code != http.StatusOK {
		t.Fatalf("latest token status = %d, want 200", activeRec.Code)
	}

	clock.Advance(time.Hour + time.Second)
	expiredViewRec := httptest.NewRecorder()
	handler.ShowResetPassword(expiredViewRec, resetTokenRequest(t, http.MethodGet, secondToken, nil))
	if expiredViewRec.Code != http.StatusBadRequest {
		t.Fatalf("expired token view status = %d, want 400", expiredViewRec.Code)
	}
	expiredSubmitRec := httptest.NewRecorder()
	handler.ResetPassword(expiredSubmitRec, resetTokenRequest(t, http.MethodPost, secondToken, url.Values{
		"password":         {"nieuw-wachtwoord"},
		"password_confirm": {"nieuw-wachtwoord"},
	}))
	if expiredSubmitRec.Code != http.StatusBadRequest || !strings.Contains(expiredSubmitRec.Body.String(), "ongeldig of verlopen") {
		t.Fatalf("expired submit status=%d body=%q", expiredSubmitRec.Code, expiredSubmitRec.Body.String())
	}
	if resetStore.successfulConsumes != 0 || len(resetStore.passwordByUser) != 0 {
		t.Fatalf("expired token must not reset password: consumes=%d passwords=%v", resetStore.successfulConsumes, resetStore.passwordByUser)
	}
}

func TestPasswordResetValidatesPasswordsAndKeepsTokenOnValidationErrors(t *testing.T) {
	clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	users := map[string]*store.User{
		"lid": {ID: 9, FirstName: "Test", LastName: "Lid", Username: "lid", Email: "lid@example.nl"},
	}
	resetStore := newFakePasswordResetStore(clock.Now)
	token := "valid-token"
	if err := resetStore.CreatePasswordResetToken(9, hashPasswordResetToken(token), clock.now.Add(time.Hour)); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	hasher := &resetPasswordHash{}
	handler := newResetTestHandler(clock, users, resetStore, &resetRecordingMailer{}, hasher, nil, "", time.Hour)

	cases := []struct {
		name    string
		fields  url.Values
		wantMsg string
	}{
		{name: "empty password", fields: url.Values{"password": {""}, "password_confirm": {""}}, wantMsg: "Vul een nieuw wachtwoord in."},
		{name: "mismatch", fields: url.Values{"password": {"abc"}, "password_confirm": {"def"}}, wantMsg: "De wachtwoorden komen niet overeen."},
		{name: "empty confirmation", fields: url.Values{"password": {"abc"}, "password_confirm": {""}}, wantMsg: "De wachtwoorden komen niet overeen."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ResetPassword(rec, resetTokenRequest(t, http.MethodPost, token, tc.fields))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Fatalf("status=%d body=%q, want 400 with %q", rec.Code, rec.Body.String(), tc.wantMsg)
			}
			if len(hasher.generated) != 0 || resetStore.consumeCalls != 0 || resetStore.successfulConsumes != 0 {
				t.Fatalf("validation failure must not hash or consume: hashed=%v consumes=%d", hasher.generated, resetStore.consumeCalls)
			}
			if err := resetStore.ValidatePasswordResetToken(hashPasswordResetToken(token)); err != nil {
				t.Fatalf("token should stay valid after validation error: %v", err)
			}
		})
	}

	// After validation errors the still-valid token can be used successfully.
	successRec := httptest.NewRecorder()
	handler.ResetPassword(successRec, resetTokenRequest(t, http.MethodPost, token, url.Values{
		"password":         {"geldig-wachtwoord"},
		"password_confirm": {"geldig-wachtwoord"},
	}))
	if successRec.Code != http.StatusOK || resetStore.passwordByUser[9] != "hashed:geldig-wachtwoord" {
		t.Fatalf("success after validation errors failed: status=%d body=%q passwords=%v", successRec.Code, successRec.Body.String(), resetStore.passwordByUser)
	}
}

func TestPasswordResetHandlesHashAndStoreErrorsWithoutLeakingDetails(t *testing.T) {
	clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	users := map[string]*store.User{
		"lid": {ID: 9, FirstName: "Test", LastName: "Lid", Username: "lid", Email: "lid@example.nl"},
	}
	setup := func(hasher *resetPasswordHash, resetStore *fakePasswordResetStore) *PasswordResetHandler {
		token := "valid-token"
		if err := resetStore.CreatePasswordResetToken(9, hashPasswordResetToken(token), clock.now.Add(time.Hour)); err != nil {
			t.Fatalf("seed token: %v", err)
		}
		return newResetTestHandler(clock, users, resetStore, &resetRecordingMailer{}, hasher, nil, "", time.Hour)
	}

	t.Run("hash failure", func(t *testing.T) {
		resetStore := newFakePasswordResetStore(clock.Now)
		hasher := &resetPasswordHash{err: errors.New("hash apparaat kapot")}
		handler := setup(hasher, resetStore)
		rec := httptest.NewRecorder()
		handler.ResetPassword(rec, resetTokenRequest(t, http.MethodPost, "valid-token", url.Values{
			"password":         {"nieuw"},
			"password_confirm": {"nieuw"},
		}))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Er ging iets mis") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "hash apparaat kapot") {
			t.Fatalf("internal error leaked to response")
		}
		if resetStore.consumeCalls != 0 || resetStore.successfulConsumes != 0 {
			t.Fatalf("token must not be consumed on hash error")
		}
	})

	t.Run("consume failure", func(t *testing.T) {
		resetStore := newFakePasswordResetStore(clock.Now)
		resetStore.consumeErr = errors.New("database kapot")
		handler := setup(&resetPasswordHash{}, resetStore)
		rec := httptest.NewRecorder()
		handler.ResetPassword(rec, resetTokenRequest(t, http.MethodPost, "valid-token", url.Values{
			"password":         {"nieuw"},
			"password_confirm": {"nieuw"},
		}))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Er ging iets mis") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "database kapot") {
			t.Fatalf("internal error leaked to response")
		}
	})

	t.Run("validate failure", func(t *testing.T) {
		resetStore := newFakePasswordResetStore(clock.Now)
		resetStore.checkErr = errors.New("database kapot")
		handler := newResetTestHandler(clock, users, resetStore, &resetRecordingMailer{}, &resetPasswordHash{}, nil, "", time.Hour)
		rec := httptest.NewRecorder()
		handler.ShowResetPassword(rec, resetTokenRequest(t, http.MethodGet, "valid-token", nil))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Er ging iets mis") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "database kapot") {
			t.Fatalf("internal error leaked to response")
		}
	})
}

func TestPasswordResetFallsBackToRequestHostAndForwardedScheme(t *testing.T) {
	cases := []struct {
		name       string
		host       string
		forwarded  string
		tls        bool
		wantPrefix string
	}{
		{name: "request host http", host: "test.sintjansbrug.nl", wantPrefix: "http://test.sintjansbrug.nl/wachtwoord-reset/"},
		{name: "forwarded https", host: "test.sintjansbrug.nl", forwarded: "https, http", wantPrefix: "https://test.sintjansbrug.nl/wachtwoord-reset/"},
		{name: "tls", host: "sintjansbrug.nl", tls: true, wantPrefix: "https://sintjansbrug.nl/wachtwoord-reset/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
			users := map[string]*store.User{
				"lid": {ID: 9, FirstName: "Test", LastName: "Lid", Username: "lid", Email: "lid@example.nl"},
			}
			mailer := &resetRecordingMailer{}
			handler := newResetTestHandler(clock, users, newFakePasswordResetStore(clock.Now), mailer, &resetPasswordHash{}, sequenceTokenGenerator("fallback-token"), "", time.Hour)

			req := resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"lid"}})
			req.Host = tc.host
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-Proto", tc.forwarded)
			}
			if tc.tls {
				req.TLS = &tls.ConnectionState{}
			}
			rec := httptest.NewRecorder()
			handler.RequestReset(rec, req)
			if rec.Code != http.StatusOK || len(mailer.messages) != 1 {
				t.Fatalf("status=%d mails=%d", rec.Code, len(mailer.messages))
			}
			want := tc.wantPrefix + "fallback-token"
			if !strings.Contains(mailer.messages[0].TextBody, want) {
				t.Fatalf("mail body %q does not contain %q", mailer.messages[0].TextBody, want)
			}
		})
	}
}

func TestPasswordResetDevelopmentLogMailerLogsLink(t *testing.T) {
	clock := &resetTestClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	users := map[string]*store.User{
		"sanne.bakker": {ID: 7, FirstName: "Sanne", LastName: "Bakker", Username: "sanne.bakker", Email: "sanne@example.nl"},
	}
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	mailer := mail.NewLogMailer(logger)
	handler := newResetTestHandler(clock, users, newFakePasswordResetStore(clock.Now), mailer, &resetPasswordHash{}, sequenceTokenGenerator("dev-log-token"), "http://localhost:4000", time.Hour)

	rec := httptest.NewRecorder()
	handler.RequestReset(rec, resetFormRequest(t, http.MethodPost, "/wachtwoord-vergeten", url.Values{"username": {"sanne.bakker"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	logged := output.String()
	for _, want := range []string{"http://localhost:4000/wachtwoord-reset/dev-log-token", `"to":"sanne@example.nl"`} {
		if !strings.Contains(logged, want) {
			t.Fatalf("development log %q does not contain %q", logged, want)
		}
	}
	if strings.Contains(rec.Body.String(), "dev-log-token") {
		t.Fatalf("response must not expose reset token")
	}
}
