package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCSPMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		nonces := GetNonces(ctx)
		twNonce := GetTwNonce(ctx)
		htmxNonce := GetHtmxNonce(ctx)
		responseTargetsNonce := GetResponseTargetsNonce(ctx)

		if nonces.Tw != twNonce {
			t.Errorf("expected Tw nonce %q, got %q", nonces.Tw, twNonce)
		}
		if len(twNonce) != 32 {
			t.Errorf("expected Tw nonce length 32, got %d", len(twNonce))
		}

		if nonces.Htmx != htmxNonce {
			t.Errorf("expected Htmx nonce %q, got %q", nonces.Htmx, htmxNonce)
		}
		if len(htmxNonce) != 32 {
			t.Errorf("expected Htmx nonce length 32, got %d", len(htmxNonce))
		}

		if nonces.ResponseTargets != responseTargetsNonce {
			t.Errorf("expected ResponseTargets nonce %q, got %q", nonces.ResponseTargets, responseTargetsNonce)
		}
		if len(responseTargetsNonce) != 32 {
			t.Errorf("expected ResponseTargets nonce length 32, got %d", len(responseTargetsNonce))
		}
	})

	middleware := CSPMiddleware(next)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/", nil)

	middleware.ServeHTTP(recorder, request)

	csp := recorder.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Errorf("expected Content-Security-Policy header to be set")
	}
}
