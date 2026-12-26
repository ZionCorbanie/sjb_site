package config

import (
	"strings"
	"testing"
	"time"
)

func TestEnvHelpers(t *testing.T) {
	t.Setenv("CONFIG_TEST_STRING", "")
	if got := envString("CONFIG_TEST_STRING", "fallback"); got != "" {
		t.Fatalf("explicit empty string env should override fallback, got %q", got)
	}
	if got := envString("CONFIG_TEST_UNSET", "fallback"); got != "fallback" {
		t.Fatalf("unset string env = %q, want fallback", got)
	}

	t.Setenv("CONFIG_TEST_DURATION", "90s")
	if got, err := durationEnv("CONFIG_TEST_DURATION", time.Minute); err != nil || got != 90*time.Second {
		t.Fatalf("durationEnv = %v, %v", got, err)
	}
	if got, err := durationEnv("CONFIG_TEST_DURATION_UNSET", time.Minute); err != nil || got != time.Minute {
		t.Fatalf("durationEnv fallback = %v, %v", got, err)
	}

	t.Setenv("CONFIG_TEST_INT", "42")
	if got, err := intEnv("CONFIG_TEST_INT", 7); err != nil || got != 42 {
		t.Fatalf("intEnv = %d, %v", got, err)
	}
	t.Setenv("CONFIG_TEST_BOOL", "false")
	if got, err := boolEnv("CONFIG_TEST_BOOL", true); err != nil || got {
		t.Fatalf("boolEnv = %v, %v", got, err)
	}
}

func TestLoadConfigReadsOverridesAndRejectsInvalidValues(t *testing.T) {
	t.Setenv("NOMINATIM_CITY", "Rotterdam")
	t.Setenv("BEER_SYNC_TIME", "11:30")
	t.Setenv("TURNSTILE_SITE_KEY", "site-key")
	t.Setenv("TURNSTILE_SECRET_KEY", "secret-key")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.NominatimCity != "Rotterdam" || cfg.BeerSyncTime != "11:30" {
		t.Fatalf("unexpected config overrides: city=%q sync=%q", cfg.NominatimCity, cfg.BeerSyncTime)
	}
	if cfg.TurnstileSiteKey != "site-key" || cfg.TurnstileSecretKey != "secret-key" {
		t.Fatalf("unexpected turnstile config: site=%q secret=%q", cfg.TurnstileSiteKey, cfg.TurnstileSecretKey)
	}
	if !cfg.BeerSyncEnabled || cfg.POSAppName != "SintJansbrug" || cfg.MediaRoot != "./media" {
		t.Fatalf("unexpected config defaults: %+v", cfg)
	}

	t.Setenv("POS_TIMEOUT", "geen-duur")
	if _, err := loadConfig(); err == nil || !strings.Contains(err.Error(), "POS_TIMEOUT") {
		t.Fatalf("expected POS_TIMEOUT parse error, got %v", err)
	}
}
