package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	afschrijfdomain "sjb_site/internal/afschrijfmap"
	agendadomain "sjb_site/internal/agenda"
	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/config"
	"sjb_site/internal/geocoding"
	sitehandlers "sjb_site/internal/handlers"
	"sjb_site/internal/hash/passwordhash"
	"sjb_site/internal/mail"
	mediafiles "sjb_site/internal/media"
	m "sjb_site/internal/middleware"
	database "sjb_site/internal/store/db"
	"sjb_site/internal/turnstile"
	"time"
)

/*
* Set to production at build time
* used to determine what assets to load
 */

// mediaRoot is relative to the process working directory. In the containers
// the working directory is /app, so media is always stored in /app/media.
const mediaRoot = "./media"

func init() {
	os.Setenv("env", os.Getenv("ENVIRONMENT"))
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.MustLoadConfig()
	development := os.Getenv("ENVIRONMENT") == "development"

	turnstileSiteKey := strings.TrimSpace(cfg.TurnstileSiteKey)
	turnstileSecretKey := strings.TrimSpace(cfg.TurnstileSecretKey)
	if (turnstileSiteKey == "") != (turnstileSecretKey == "") {
		logger.Error("Cloudflare Turnstile-configuratie is onvolledig",
			slog.Bool("site_key_ingesteld", turnstileSiteKey != ""),
			slog.Bool("secret_key_ingesteld", turnstileSecretKey != ""))
		os.Exit(1)
	}
	var turnstileVerifier turnstile.Verifier
	if turnstileSecretKey != "" {
		turnstileVerifier = turnstile.NewClient(turnstile.Config{SecretKey: turnstileSecretKey})
	} else {
		logger.Warn("Cloudflare Turnstile is niet geconfigureerd; captcha op de loginpagina is uitgeschakeld")
	}

	mailDriver := strings.ToLower(strings.TrimSpace(cfg.MailDriver))
	if mailDriver == "" {
		mailDriver = "log"
	}
	mailer, err := mail.New(mail.Config{
		Driver:       mailDriver,
		SMTPHost:     cfg.SMTPHost,
		SMTPPort:     cfg.SMTPPort,
		SMTPUsername: cfg.SMTPUsername,
		SMTPPassword: cfg.SMTPPassword,
		SMTPFrom:     cfg.SMTPFrom,
		SMTPTLSMode:  cfg.SMTPTLSMode,
		SMTPTimeout:  cfg.SMTPTimeout,
	}, logger)
	if err != nil {
		logger.Error("E-mailconfiguratie is ongeldig", slog.String("driver", mailDriver), slog.Any("err", err))
		os.Exit(1)
	}
	logger.Info("E-maildriver geconfigureerd", slog.String("driver", mailDriver))

	db := database.MustOpen(cfg.DatabaseName)
	passwordHash := passwordhash.NewHPasswordHash()
	mediaService, err := mediafiles.NewService(mediaRoot)
	if err != nil {
		logger.Error("Mediacatalogus-configuratie is ongeldig", slog.Any("err", err))
		os.Exit(1)
	}
	if err := mediaService.EnsureLayout(); err != nil {
		logger.Error("Mediacatalogus-indeling voorbereiden mislukt", slog.Any("err", err))
		os.Exit(1)
	}
	uploadsRoot := filepath.Join(mediaRoot, mediafiles.UploadsDirectory)
	if err := sitehandlers.ConfigureUploadsRoot(uploadsRoot); err != nil {
		logger.Error("Uploadmap in de mediaopslag voorbereiden mislukt", slog.Any("err", err))
		os.Exit(1)
	}
	if err := sitehandlers.MigrateLegacyUploads("static/uploads"); err != nil {
		logger.Warn("Bestaande uploads migreren naar de mediaopslag mislukt", slog.Any("err", err))
	}
	if optimized, err := sitehandlers.OptimizeUploadedImages(); err != nil {
		logger.Warn("Bestaande uploadafbeeldingen optimaliseren mislukt", slog.Any("err", err))
	} else if optimized > 0 {
		logger.Info("Bestaande uploadafbeeldingen geoptimaliseerd", slog.Int("count", optimized))
	}

	if development {
		if err := database.SeedDev(db, passwordHash); err != nil {
			logger.Error("Failed to seed development database", slog.Any("err", err))
		}
	}

	stores := newAppStores(db, passwordHash)
	if err := sitehandlers.MigrateProfileImages(stores.users); err != nil {
		logger.Warn("Bestaande profielfoto's verwerken naar JPEG mislukt", slog.Any("err", err))
	}
	go func() {
		cleanup := func() {
			deleted, err := stores.afschrijf.DeleteStaleReservations(time.Now().Add(-afschrijfdomain.StaleReservationRetention))
			if err != nil {
				logger.Warn("Opruimen van afgewezen en geannuleerde afschrijfmap-reserveringen mislukt", slog.Any("err", err))
				return
			}
			if deleted > 0 {
				logger.Info("Afgewezen en geannuleerde afschrijfmap-reserveringen opgeruimd", slog.Int64("count", deleted))
			}
		}
		cleanup()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			cleanup()
		}
	}()
	auth := m.NewAuthMiddleware(stores.sessions, cfg.SessionCookieName, stores.roles)
	mediaProcessor := mediafiles.NewProcessor(mediaService, mediafiles.NewFFmpegThumbnailer(), logger)
	mediaProcessor.Start(context.Background())
	if albums, err := stores.mediaAlbums.ListAlbums(); err != nil {
		logger.Warn("Bestaande media-albums laden voor achtergrondverwerking mislukt", slog.Any("err", err))
	} else {
		for _, album := range *albums {
			mediaProcessor.Enqueue(album.Directory)
		}
	}
	if cfg.MediaScanInterval > 0 {
		go func() {
			ticker := time.NewTicker(cfg.MediaScanInterval)
			defer ticker.Stop()
			for range ticker.C {
				albums, err := stores.mediaAlbums.ListAlbums()
				if err != nil {
					logger.Warn("Media-albums herscannen mislukt", slog.Any("err", err))
					continue
				}
				for _, album := range *albums {
					mediaProcessor.Enqueue(album.Directory)
				}
			}
		}()
	}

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

	agendaNotifier := agendadomain.NewReminderNotifier(agendadomain.ReminderNotifierParams{
		Store:             stores.calendar,
		NotificationStore: stores.notifications,
		Mailer:            mailer,
		BaseURL:           cfg.AppBaseURL,
		Logger:            logger,
	})
	go agendaNotifier.Run(context.Background(), time.Minute)

	geocoder := geocoding.NewNominatim(geocoding.NominatimConfig{
		BaseURL:   cfg.NominatimURL,
		UserAgent: cfg.NominatimUserAgent,
		City:      cfg.NominatimCity,
	})

	router := newRouter(routerDeps{
		stores:             stores,
		auth:               auth,
		passwordHash:       passwordHash,
		sessionCookieName:  cfg.SessionCookieName,
		development:        development,
		beerEngine:         beerEngine,
		mailer:             mailer,
		appBaseURL:         cfg.AppBaseURL,
		passwordResetTTL:   cfg.PasswordResetTTL,
		turnstileSiteKey:   turnstileSiteKey,
		turnstileVerifier:  turnstileVerifier,
		mediaFiles:         mediaService,
		mediaProcessor:     mediaProcessor,
		bromtolThumbnailer: mediafiles.NewPDPopplerThumbnailer(),
		geocoder:           geocoder,
	})

	runServer(logger, cfg.Port, router)
}
