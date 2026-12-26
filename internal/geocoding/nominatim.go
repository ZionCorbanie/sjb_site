// Package geocoding turns structured addresses into coordinates using
// OpenStreetMap's Nominatim search API.
package geocoding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"sjb_site/internal/address"
)

// ErrNotFound is returned when Nominatim has no match for an address.
var ErrNotFound = errors.New("adres niet gevonden")

// ErrGeocoderUnavailable is returned when no geocoder is configured.
var ErrGeocoderUnavailable = errors.New("geocoder niet beschikbaar")

// ErrIncompleteAddress is returned when the address lacks one of its fields.
var ErrIncompleteAddress = errors.New("adres is onvolledig")

// Coordinates is a latitude/longitude pair on the WGS84 datum.
type Coordinates struct {
	Latitude  float64
	Longitude float64
}

// Geocoder resolves a structured address to coordinates.
type Geocoder interface {
	Geocode(ctx context.Context, addr address.Address) (Coordinates, error)
}

// NominatimConfig configures the OpenStreetMap Nominatim client.
type NominatimConfig struct {
	BaseURL     string
	UserAgent   string
	City        string
	HTTPClient  *http.Client
	MinInterval time.Duration
}

// Nominatim is a small Nominatim search client. It sends a descriptive
// User-Agent and throttles requests to respect the public usage policy.
type Nominatim struct {
	baseURL     string
	userAgent   string
	city        string
	client      *http.Client
	minInterval time.Duration

	mu          sync.Mutex
	lastRequest time.Time
}

const (
	defaultNominatimURL       = "https://nominatim.openstreetmap.org"
	defaultNominatimUserAgent = "SintJansbrugWoonkaart/1.0 (https://www.sintjansbrug.nl)"
	defaultNominatimCity      = "Delft"
)

// NewNominatim creates a Nominatim client and applies defaults for the public
// OpenStreetMap endpoint.
func NewNominatim(cfg NominatimConfig) *Nominatim {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultNominatimURL
	}
	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		userAgent = defaultNominatimUserAgent
	}
	city := strings.TrimSpace(cfg.City)
	if city == "" {
		city = defaultNominatimCity
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	interval := cfg.MinInterval
	if interval == 0 {
		interval = time.Second
	}
	return &Nominatim{
		baseURL:     baseURL,
		userAgent:   userAgent,
		city:        city,
		client:      client,
		minInterval: interval,
	}
}

type nominatimResult struct {
	Lat string `json:"lat"`
	Lon string `json:"lon"`
}

// Geocode resolves an address via Nominatim's structured search parameters.
func (n *Nominatim) Geocode(ctx context.Context, addr address.Address) (Coordinates, error) {
	if n == nil {
		return Coordinates{}, ErrGeocoderUnavailable
	}
	if !addr.Complete() {
		return Coordinates{}, ErrIncompleteAddress
	}
	if err := n.wait(ctx); err != nil {
		return Coordinates{}, err
	}

	endpoint, err := n.searchURL(addr)
	if err != nil {
		return Coordinates{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Coordinates{}, fmt.Errorf("nominatim request: %w", err)
	}
	req.Header.Set("User-Agent", n.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "nl")

	resp, err := n.client.Do(req)
	if err != nil {
		return Coordinates{}, fmt.Errorf("nominatim request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return Coordinates{}, fmt.Errorf("nominatim status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Coordinates{}, fmt.Errorf("nominatim response: %w", err)
	}
	var results []nominatimResult
	if err := json.Unmarshal(body, &results); err != nil {
		return Coordinates{}, fmt.Errorf("nominatim response: %w", err)
	}
	if len(results) == 0 {
		return Coordinates{}, ErrNotFound
	}
	lat, err := strconv.ParseFloat(results[0].Lat, 64)
	if err != nil {
		return Coordinates{}, fmt.Errorf("nominatim latitude: %w", err)
	}
	lon, err := strconv.ParseFloat(results[0].Lon, 64)
	if err != nil {
		return Coordinates{}, fmt.Errorf("nominatim longitude: %w", err)
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 || (lat == 0 && lon == 0) {
		return Coordinates{}, errors.New("nominatim gaf ongeldige coördinaten")
	}
	return Coordinates{Latitude: lat, Longitude: lon}, nil
}

func (n *Nominatim) searchURL(addr address.Address) (string, error) {
	base, err := url.Parse(n.baseURL)
	if err != nil {
		return "", fmt.Errorf("nominatim url: %w", err)
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/search"
	query := base.Query()
	query.Set("format", "jsonv2")
	query.Set("limit", "1")
	query.Set("addressdetails", "0")
	query.Set("countrycodes", "nl")
	query.Set("postalcode", addr.PostalCode)
	query.Set("street", strings.TrimSpace(addr.Street+" "+addr.HouseNumber))
	if n.city != "" {
		query.Set("city", n.city)
	}
	base.RawQuery = query.Encode()
	return base.String(), nil
}

func (n *Nominatim) wait(ctx context.Context) error {
	if n.minInterval <= 0 {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.lastRequest.IsZero() {
		remaining := n.minInterval - time.Since(n.lastRequest)
		if remaining > 0 {
			timer := time.NewTimer(remaining)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	n.lastRequest = time.Now()
	return nil
}
