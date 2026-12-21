package main

import (
	"log/slog"
	"os"

	"sjb_site/internal/config"
	"sjb_site/internal/hash/passwordhash"
	m "sjb_site/internal/middleware"
	database "sjb_site/internal/store/db"
)

/*
* Set to production at build time
* used to determine what assets to load
 */

func init() {
	os.Setenv("env", os.Getenv("ENVIRONMENT"))
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.MustLoadConfig()

	db := database.MustOpen(cfg.DatabaseName)
	passwordHash := passwordhash.NewHPasswordHash()

	development := os.Getenv("ENVIRONMENT") == "development"
	if development {
		if err := database.SeedDev(db, passwordHash); err != nil {
			logger.Error("Failed to seed development database", slog.Any("err", err))
		}
	}

	stores := newAppStores(db, passwordHash)
	auth := m.NewAuthMiddleware(stores.sessions, cfg.SessionCookieName, stores.roles)

	router := newRouter(routerDeps{
		stores:            stores,
		auth:              auth,
		passwordHash:      passwordHash,
		sessionCookieName: cfg.SessionCookieName,
		development:       development,
	})

	runServer(logger, cfg.Port, router)
}
