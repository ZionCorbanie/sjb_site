package main

import (
	"context"
	"log/slog"
	"os"

	beerdomain "sjb_site/internal/beer"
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

	var posClient beerdomain.POS
	if cfg.POSURL != "" || cfg.POSDatabase != "" || cfg.POSUsername != "" || cfg.POSPassword != "" || cfg.POSAppToken != "" {
		client, err := beerdomain.NewRESTClient(beerdomain.RESTConfig{
			BaseURL:  cfg.POSURL,
			Database: cfg.POSDatabase,
			Username: cfg.POSUsername,
			Password: cfg.POSPassword,
			AppToken: cfg.POSAppToken,
			AppName:  cfg.POSAppName,
			Timeout:  cfg.POSTimeout,
		})
		if err != nil {
			logger.Warn("POS-koppeling niet geconfigureerd", slog.Any("err", err))
		} else {
			posClient = client
		}
	}

	beerEngine := beerdomain.NewEngine(beerdomain.EngineParams{
		Store:          stores.beer,
		POS:            posClient,
		Logger:         logger,
		SyncTime:       cfg.BeerSyncTime,
		CorrectionDays: cfg.BeerCorrectionDays,
	})
	if cfg.BeerSyncEnabled && beerEngine.Configured() {
		go beerEngine.Run(context.Background(), cfg.BeerWorkerInterval)
	}

	router := newRouter(routerDeps{
		stores:            stores,
		auth:              auth,
		passwordHash:      passwordHash,
		sessionCookieName: cfg.SessionCookieName,
		development:       development,
		beerEngine:        beerEngine,
	})

	runServer(logger, cfg.Port, router)
}
