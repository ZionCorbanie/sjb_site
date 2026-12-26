package geocoding

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"sjb_site/internal/address"
)

func TestNominatimGeocodeBuildsStructuredSearch(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/search" {
			t.Errorf("path = %q, want /search", r.URL.Path)
		}
		query := r.URL.Query()
		want := map[string]string{
			"format":         "jsonv2",
			"limit":          "1",
			"addressdetails": "0",
			"countrycodes":   "nl",
			"postalcode":     "2611 CD",
			"street":         "Oude Delft 54",
			"city":           "Delft",
		}
		for key, value := range want {
			if got := query.Get(key); got != value {
				t.Errorf("query %s = %q, want %q", key, got, value)
			}
		}
		if got := r.Header.Get("User-Agent"); got != "test-agent/1.0" {
			t.Errorf("User-Agent = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		fmt.Fprint(w, `[{"lat":"52.0094827","lon":"4.3579335","display_name":"Oude Delft 54"}]`)
	}))
	defer server.Close()

	client := NewNominatim(NominatimConfig{
		BaseURL:     server.URL + "/",
		UserAgent:   "test-agent/1.0",
		City:        "Delft",
		MinInterval: -1,
		HTTPClient:  server.Client(),
	})
	coords, err := client.Geocode(context.Background(), address.FromFields("2611cd", "Oude Delft", "54"))
	if err != nil {
		t.Fatalf("Geocode: %v", err)
	}
	if coords.Latitude != 52.0094827 || coords.Longitude != 4.3579335 {
		t.Fatalf("unexpected coordinates: %+v", coords)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests = %d, want 1", requests.Load())
	}
}

func TestNominatimGeocodeErrors(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantErr    error
		wantErrSub string
	}{
		{name: "no result", status: http.StatusOK, body: "[]", wantErr: ErrNotFound},
		{name: "http error", status: http.StatusServiceUnavailable, body: "down", wantErrSub: "nominatim status 503"},
		{name: "invalid json", status: http.StatusOK, body: "{", wantErrSub: "nominatim response"},
		{name: "invalid coordinates", status: http.StatusOK, body: `[{"lat":"999","lon":"4.3"}]`, wantErrSub: "ongeldige coördinaten"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client := NewNominatim(NominatimConfig{BaseURL: server.URL, MinInterval: -1, HTTPClient: server.Client()})
			_, err := client.Geocode(context.Background(), address.FromFields("2611 CD", "Oude Delft", "54"))
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("Geocode error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErrSub != "" && (err == nil || !contains(err.Error(), tc.wantErrSub)) {
				t.Fatalf("Geocode error = %v, want containing %q", err, tc.wantErrSub)
			}
		})
	}
}

func TestNominatimIncompleteAddressDoesNotCallServer(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, "[]")
	}))
	defer server.Close()
	client := NewNominatim(NominatimConfig{BaseURL: server.URL, MinInterval: -1, HTTPClient: server.Client()})
	if _, err := client.Geocode(context.Background(), address.FromFields("2611 CD", "Oude Delft", "")); !errors.Is(err, ErrIncompleteAddress) {
		t.Fatalf("expected ErrIncompleteAddress, got %v", err)
	}
	if requests.Load() != 0 {
		t.Fatalf("incomplete address should not call server")
	}
}

func TestNominatimThrottlesRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"lat":"52.0","lon":"4.3"}]`)
	}))
	defer server.Close()
	client := NewNominatim(NominatimConfig{
		BaseURL:     server.URL,
		MinInterval: 25 * time.Millisecond,
		HTTPClient:  server.Client(),
	})
	addr := address.FromFields("2611 CD", "Oude Delft", "54")
	if _, err := client.Geocode(context.Background(), addr); err != nil {
		t.Fatalf("first Geocode: %v", err)
	}
	start := time.Now()
	if _, err := client.Geocode(context.Background(), addr); err != nil {
		t.Fatalf("second Geocode: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 15*time.Millisecond {
		t.Fatalf("second request was not throttled, elapsed %v", elapsed)
	}
}

func contains(value, sub string) bool {
	for i := 0; i+len(sub) <= len(value); i++ {
		if value[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
