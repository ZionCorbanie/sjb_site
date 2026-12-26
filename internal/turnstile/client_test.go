package turnstile

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientVerifyPostsFormAndAcceptsValidToken(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/siteverify" {
			t.Errorf("path = %q, want /siteverify", r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for key, want := range map[string]string{
			"secret":   "secret-key",
			"response": "token-123",
			"remoteip": "203.0.113.5",
		} {
			if got := r.Form.Get(key); got != want {
				t.Errorf("form %s = %q, want %q", key, got, want)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":true}`)
	}))
	defer server.Close()

	client := NewClient(Config{
		SecretKey:  "secret-key",
		Endpoint:   server.URL + "/siteverify",
		HTTPClient: server.Client(),
	})
	valid, err := client.Verify(context.Background(), "token-123", "203.0.113.5")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !valid {
		t.Fatalf("Verify = false, want true")
	}
	if requests.Load() != 1 {
		t.Fatalf("requests = %d, want 1", requests.Load())
	}
}

func TestClientVerifyRejectsInvalidTokenWithoutError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"success":false,"error-codes":["invalid-input-response"]}`)
	}))
	defer server.Close()

	client := NewClient(Config{SecretKey: "secret-key", Endpoint: server.URL, HTTPClient: server.Client()})
	valid, err := client.Verify(context.Background(), "bad-token", "")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if valid {
		t.Fatalf("Verify = true, want false")
	}
}

func TestClientVerifySkipsRequestForEmptyToken(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, `{"success":true}`)
	}))
	defer server.Close()

	client := NewClient(Config{SecretKey: "secret-key", Endpoint: server.URL, HTTPClient: server.Client()})
	valid, err := client.Verify(context.Background(), "  ", "")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if valid {
		t.Fatalf("Verify = true, want false")
	}
	if requests.Load() != 0 {
		t.Fatalf("empty token should not call siteverify")
	}
}

func TestClientVerifyErrors(t *testing.T) {
	t.Run("not configured", func(t *testing.T) {
		client := NewClient(Config{})
		_, err := client.Verify(context.Background(), "token", "")
		if !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("Verify error = %v, want ErrNotConfigured", err)
		}
	})

	t.Run("http error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "down")
		}))
		defer server.Close()
		client := NewClient(Config{SecretKey: "secret-key", Endpoint: server.URL, HTTPClient: server.Client()})
		_, err := client.Verify(context.Background(), "token", "")
		if err == nil || !strings.Contains(err.Error(), "turnstile status 503") {
			t.Fatalf("Verify error = %v, want status error", err)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, "{")
		}))
		defer server.Close()
		client := NewClient(Config{SecretKey: "secret-key", Endpoint: server.URL, HTTPClient: server.Client()})
		_, err := client.Verify(context.Background(), "token", "")
		if err == nil || !strings.Contains(err.Error(), "turnstile response") {
			t.Fatalf("Verify error = %v, want response error", err)
		}
	})
}
