package middleware

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestLoggerRedactsPasswordResetToken(t *testing.T) {
	var output bytes.Buffer
	logger := log.New(&output, "", 0)
	mw := newRequestLogger(logger)

	gotPath := ""
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "https://sintjansbrug.nl/wachtwoord-reset/geheim-token?extra=1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if gotPath != "/wachtwoord-reset/geheim-token" {
		t.Fatalf("handler path = %q, want original token path", gotPath)
	}
	logged := output.String()
	if strings.Contains(logged, "geheim-token") {
		t.Fatalf("access log leaked reset token: %q", logged)
	}
	if !strings.Contains(logged, "/wachtwoord-reset/redacted") {
		t.Fatalf("access log does not contain redacted path: %q", logged)
	}
}

func TestRequestLoggerKeepsOtherPathsUnchanged(t *testing.T) {
	var output bytes.Buffer
	logger := log.New(&output, "", 0)
	mw := newRequestLogger(logger)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "https://sintjansbrug.nl/leden/beer-en-pas?tab=week", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	logged := output.String()
	for _, want := range []string{"/leden/beer-en-pas?tab=week", "GET", "200"} {
		if !strings.Contains(logged, want) {
			t.Fatalf("access log %q does not contain %q", logged, want)
		}
	}
}
