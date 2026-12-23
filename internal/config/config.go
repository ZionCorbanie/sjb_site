package config

import (
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port              string `envconfig:"PORT" default:":4000"`
	DatabaseName      string `envconfig:"DATABASE_NAME" default:"sjb_site"`
	SessionCookieName string `envconfig:"SESSION_COOKIE_NAME" default:"session"`

	POSURL      string        `envconfig:"POS_URL"`
	POSDatabase string        `envconfig:"POS_DATABASE"`
	POSUsername string        `envconfig:"POS_USERNAME"`
	POSPassword string        `envconfig:"POS_PASSWORD"`
	POSAppToken string        `envconfig:"POS_APP_TOKEN"`
	POSAppName  string        `envconfig:"POS_APP_NAME" default:"SintJansbrug"`
	POSTimeout  time.Duration `envconfig:"POS_TIMEOUT" default:"2m"`

	BeerSyncEnabled    bool          `envconfig:"BEER_SYNC_ENABLED" default:"true"`
	BeerSyncTime       string        `envconfig:"BEER_SYNC_TIME" default:"10:15"`
	BeerCorrectionDays int           `envconfig:"BEER_CORRECTION_DAYS" default:"7"`
	BeerWorkerInterval time.Duration `envconfig:"BEER_WORKER_INTERVAL" default:"1m"`

	// Mail and password reset. MAIL_DRIVER defaults to "log" in development
	// and "smtp" in production when left empty.
	MailDriver       string        `envconfig:"MAIL_DRIVER"`
	SMTPHost         string        `envconfig:"SMTP_HOST"`
	SMTPPort         int           `envconfig:"SMTP_PORT"`
	SMTPUsername     string        `envconfig:"SMTP_USERNAME"`
	SMTPPassword     string        `envconfig:"SMTP_PASSWORD"`
	SMTPFrom         string        `envconfig:"SMTP_FROM"`
	SMTPTLSMode      string        `envconfig:"SMTP_TLS_MODE" default:"starttls"`
	SMTPTimeout      time.Duration `envconfig:"SMTP_TIMEOUT" default:"10s"`
	AppBaseURL       string        `envconfig:"APP_BASE_URL"`
	PasswordResetTTL time.Duration `envconfig:"PASSWORD_RESET_TTL" default:"1h"`

	// MediaRoot is the mounted storage directory containing album directories.
	MediaRoot         string        `envconfig:"MEDIA_ROOT" default:"./media"`
	MediaScanInterval time.Duration `envconfig:"MEDIA_SCAN_INTERVAL" default:"5m"`
}

func loadConfig() (*Config, error) {
	var cfg Config
	err := envconfig.Process("", &cfg)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func MustLoadConfig() *Config {
	cfg, err := loadConfig()
	if err != nil {
		panic(err)
	}
	return cfg
}
