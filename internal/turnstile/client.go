// Package turnstile verifies Cloudflare Turnstile tokens submitted by forms.
package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// VerifyEndpoint is Cloudflare's siteverify endpoint.
const VerifyEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// ErrNotConfigured is returned when no secret key is available.
var ErrNotConfigured = errors.New("cloudflare turnstile is niet geconfigureerd")

// Verifier verifies a Turnstile response token. remoteIP is optional and may
// be empty.
type Verifier interface {
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
}

// Config configures the Cloudflare Turnstile siteverify client.
type Config struct {
	SecretKey  string
	Endpoint   string
	HTTPClient *http.Client
}

// Client checks Turnstile tokens against Cloudflare's siteverify API.
type Client struct {
	secretKey  string
	endpoint   string
	httpClient *http.Client
}

// NewClient creates a Turnstile verification client.
func NewClient(cfg Config) *Client {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = VerifyEndpoint
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		secretKey:  strings.TrimSpace(cfg.SecretKey),
		endpoint:   endpoint,
		httpClient: httpClient,
	}
}

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify validates token with Cloudflare. An empty or rejected token returns
// (false, nil); transport and response errors are returned as errors.
func (c *Client) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	if c == nil || c.secretKey == "" {
		return false, ErrNotConfigured
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return false, nil
	}

	form := url.Values{}
	form.Set("secret", c.secretKey)
	form.Set("response", token)
	if ip := strings.TrimSpace(remoteIP); ip != "" && net.ParseIP(ip) != nil {
		form.Set("remoteip", ip)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("turnstile request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("turnstile request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return false, fmt.Errorf("turnstile response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("turnstile status %d", resp.StatusCode)
	}

	var result siteverifyResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return false, fmt.Errorf("turnstile response: %w", err)
	}
	if !result.Success {
		return false, nil
	}
	return true, nil
}
