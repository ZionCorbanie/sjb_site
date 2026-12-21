package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/config"
	database "sjb_site/internal/store/db"
	"sjb_site/internal/store/dbstore"
)

type options struct {
	sync     bool
	hasRange bool
	from     time.Time
	to       time.Time
	hasDay   bool
	day      time.Time
	process  bool
	limit    int
}

func parseOptions(args []string, output io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet("beersync", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.BoolVar(&opts.sync, "sync", false, "synchroniseer accounts, artikelen en de correctieperiode en verwerk daarna openstaande taken")
	var fromRaw, toRaw, dayRaw string
	fs.StringVar(&fromRaw, "from", "", "startdatum voor backfill (YYYY-MM-DD)")
	fs.StringVar(&toRaw, "to", "", "einddatum voor backfill (YYYY-MM-DD)")
	fs.StringVar(&dayRaw, "day", "", "één kassadag opnieuw in de wachtrij zetten (YYYY-MM-DD)")
	fs.BoolVar(&opts.process, "process", false, "verwerk openstaande synchronisatietaken")
	fs.IntVar(&opts.limit, "limit", 0, "maximaal aantal taken om te verwerken (0 = alles)")

	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if fs.NArg() > 0 {
		return opts, fmt.Errorf("Onverwachte argumenten: %s", strings.Join(fs.Args(), " "))
	}
	if opts.limit < 0 {
		return opts, errors.New("-limit mag niet negatief zijn")
	}
	if (strings.TrimSpace(fromRaw) == "") != (strings.TrimSpace(toRaw) == "") {
		return opts, errors.New("Geef zowel -from als -to op voor een backfill")
	}
	if strings.TrimSpace(fromRaw) != "" {
		from, err := beerdomain.ParseDate(strings.TrimSpace(fromRaw))
		if err != nil {
			return opts, fmt.Errorf("Ongeldige -from: %w", err)
		}
		to, err := beerdomain.ParseDate(strings.TrimSpace(toRaw))
		if err != nil {
			return opts, fmt.Errorf("Ongeldige -to: %w", err)
		}
		if to.Before(from) {
			return opts, errors.New("De einddatum mag niet voor de startdatum liggen.")
		}
		opts.hasRange = true
		opts.from = from
		opts.to = to
	}
	if strings.TrimSpace(dayRaw) != "" {
		day, err := beerdomain.ParseDate(strings.TrimSpace(dayRaw))
		if err != nil {
			return opts, fmt.Errorf("Ongeldige -day: %w", err)
		}
		opts.hasDay = true
		opts.day = day
	}
	if !opts.sync && !opts.hasRange && !opts.hasDay && !opts.process {
		return opts, errors.New("Kies minimaal één actie: -sync, -from/-to, -day of -process")
	}
	return opts, nil
}

func execute(ctx context.Context, opts options, engine *beerdomain.Engine, now time.Time, logger *slog.Logger) error {
	if opts.sync {
		if err := engine.SyncNow(ctx, now); err != nil {
			return fmt.Errorf("synchroniseren: %w", err)
		}
		logger.Info("BEER-synchronisatie uitgevoerd")
	}
	if opts.hasRange {
		if err := engine.EnqueueBackfill(opts.from, opts.to, now); err != nil {
			return fmt.Errorf("backfill in wachtrij zetten: %w", err)
		}
		logger.Info("BEER-backfill in wachtrij gezet",
			slog.String("from", beerdomain.FormatDate(opts.from)),
			slog.String("to", beerdomain.FormatDate(opts.to)),
		)
	}
	if opts.hasDay {
		if err := engine.EnqueueDay(opts.day, now); err != nil {
			return fmt.Errorf("kassadag in wachtrij zetten: %w", err)
		}
		logger.Info("BEER-kassadag in wachtrij gezet", slog.String("day", beerdomain.FormatDate(opts.day)))
	}
	if opts.process {
		processed, err := engine.ProcessDue(ctx, now, opts.limit)
		if err != nil {
			return fmt.Errorf("wachtrij verwerken: %w", err)
		}
		logger.Info("BEER-wachtrij verwerkt", slog.Int("processed", processed))
	}
	return nil
}

func buildEngine(cfg *config.Config, beerStore *dbstore.BeerStore, logger *slog.Logger) (*beerdomain.Engine, error) {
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
		return nil, err
	}
	return beerdomain.NewEngine(beerdomain.EngineParams{
		Store:          beerStore,
		POS:            client,
		Logger:         logger,
		SyncTime:       cfg.BeerSyncTime,
		CorrectionDays: cfg.BeerCorrectionDays,
	}), nil
}

func run(ctx context.Context, args []string, logger *slog.Logger) error {
	opts, err := parseOptions(args, os.Stderr)
	if err != nil {
		return err
	}
	cfg := config.MustLoadConfig()
	db := database.MustOpen(cfg.DatabaseName)
	beerStore := dbstore.NewBeerStore(dbstore.BeerStoreParams{DB: db})
	engine, err := buildEngine(cfg, beerStore, logger)
	if err != nil {
		return err
	}
	return execute(ctx, opts, engine, time.Now(), logger)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], logger); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		logger.Error("beersync mislukt", slog.Any("err", err))
		os.Exit(1)
	}
}
