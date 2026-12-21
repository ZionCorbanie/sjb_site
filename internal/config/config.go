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
