package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port              string `env:"PORT" default:":4000"`
	DatabaseName      string `env:"DATABASE_NAME" default:"sjb_site"`
	SessionCookieName string `env:"SESSION_COOKIE_NAME" default:"session"`

	POSURL      string        `env:"POS_URL"`
	POSDatabase string        `env:"POS_DATABASE"`
	POSUsername string        `env:"POS_USERNAME"`
	POSPassword string        `env:"POS_PASSWORD"`
	POSAppToken string        `env:"POS_APP_TOKEN"`
	POSAppName  string        `env:"POS_APP_NAME" default:"SintJansbrug"`
	POSTimeout  time.Duration `env:"POS_TIMEOUT" default:"2m"`

	BeerSyncEnabled    bool          `env:"BEER_SYNC_ENABLED" default:"true"`
	BeerSyncTime       string        `env:"BEER_SYNC_TIME" default:"10:15"`
	BeerCorrectionDays int           `env:"BEER_CORRECTION_DAYS" default:"7"`
	BeerWorkerInterval time.Duration `env:"BEER_WORKER_INTERVAL" default:"1m"`

	// Mail and password reset. MAIL_DRIVER defaults to "log" in development
	// and "smtp" in production when left empty.
	MailDriver       string        `env:"MAIL_DRIVER"`
	SMTPHost         string        `env:"SMTP_HOST"`
	SMTPPort         int           `env:"SMTP_PORT"`
	SMTPUsername     string        `env:"SMTP_USERNAME"`
	SMTPPassword     string        `env:"SMTP_PASSWORD"`
	SMTPFrom         string        `env:"SMTP_FROM"`
	SMTPTLSMode      string        `env:"SMTP_TLS_MODE" default:"starttls"`
	SMTPTimeout      time.Duration `env:"SMTP_TIMEOUT" default:"10s"`
	AppBaseURL       string        `env:"APP_BASE_URL"`
	PasswordResetTTL time.Duration `env:"PASSWORD_RESET_TTL" default:"1h"`

	// Cloudflare Turnstile protects the login form. Leave both keys empty to
	// disable captcha verification.
	TurnstileSiteKey   string `env:"TURNSTILE_SITE_KEY"`
	TurnstileSecretKey string `env:"TURNSTILE_SECRET_KEY"`

	// MediaRoot is the mounted storage directory containing album directories.
	MediaRoot         string        `env:"MEDIA_ROOT" default:"./media"`
	MediaScanInterval time.Duration `env:"MEDIA_SCAN_INTERVAL" default:"5m"`

	// OpenStreetMap Nominatim is used to geocode member and house addresses for
	// the woonkaart. Override the URL or user agent if needed.
	NominatimURL       string `env:"NOMINATIM_URL" default:"https://nominatim.openstreetmap.org"`
	NominatimUserAgent string `env:"NOMINATIM_USER_AGENT" default:"SintJansbrugWoonkaart/1.0 (https://www.sintjansbrug.nl)"`
	NominatimCity      string `env:"NOMINATIM_CITY" default:"Delft"`
}

func loadConfig() (*Config, error) {
	cfg := &Config{
		Port:               envString("PORT", ":4000"),
		DatabaseName:       envString("DATABASE_NAME", "sjb_site"),
		SessionCookieName:  envString("SESSION_COOKIE_NAME", "session"),
		POSURL:             envString("POS_URL", ""),
		POSDatabase:        envString("POS_DATABASE", ""),
		POSUsername:        envString("POS_USERNAME", ""),
		POSPassword:        envString("POS_PASSWORD", ""),
		POSAppToken:        envString("POS_APP_TOKEN", ""),
		POSAppName:         envString("POS_APP_NAME", "SintJansbrug"),
		BeerSyncTime:       envString("BEER_SYNC_TIME", "10:15"),
		MailDriver:         envString("MAIL_DRIVER", ""),
		SMTPHost:           envString("SMTP_HOST", ""),
		SMTPUsername:       envString("SMTP_USERNAME", ""),
		SMTPPassword:       envString("SMTP_PASSWORD", ""),
		SMTPFrom:           envString("SMTP_FROM", ""),
		SMTPTLSMode:        envString("SMTP_TLS_MODE", "starttls"),
		AppBaseURL:         envString("APP_BASE_URL", ""),
		TurnstileSiteKey:   envString("TURNSTILE_SITE_KEY", ""),
		TurnstileSecretKey: envString("TURNSTILE_SECRET_KEY", ""),
		MediaRoot:          envString("MEDIA_ROOT", "./media"),
		NominatimURL:       envString("NOMINATIM_URL", "https://nominatim.openstreetmap.org"),
		NominatimUserAgent: envString("NOMINATIM_USER_AGENT", "SintJansbrugWoonkaart/1.0 (https://www.sintjansbrug.nl)"),
		NominatimCity:      envString("NOMINATIM_CITY", "Delft"),
	}

	var err error
	if cfg.POSTimeout, err = durationEnv("POS_TIMEOUT", 2*time.Minute); err != nil {
		return nil, err
	}
	if cfg.BeerSyncEnabled, err = boolEnv("BEER_SYNC_ENABLED", true); err != nil {
		return nil, err
	}
	if cfg.BeerCorrectionDays, err = intEnv("BEER_CORRECTION_DAYS", 7); err != nil {
		return nil, err
	}
	if cfg.BeerWorkerInterval, err = durationEnv("BEER_WORKER_INTERVAL", time.Minute); err != nil {
		return nil, err
	}
	if cfg.SMTPPort, err = intEnv("SMTP_PORT", 0); err != nil {
		return nil, err
	}
	if cfg.SMTPTimeout, err = durationEnv("SMTP_TIMEOUT", 10*time.Second); err != nil {
		return nil, err
	}
	if cfg.PasswordResetTTL, err = durationEnv("PASSWORD_RESET_TTL", time.Hour); err != nil {
		return nil, err
	}
	if cfg.MediaScanInterval, err = durationEnv("MEDIA_SCAN_INTERVAL", 5*time.Minute); err != nil {
		return nil, err
	}
	return cfg, nil
}

func envString(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

func intEnv(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return int(parsed), nil
}

func boolEnv(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

func MustLoadConfig() *Config {
	cfg, err := loadConfig()
	if err != nil {
		panic(err)
	}
	return cfg
}
