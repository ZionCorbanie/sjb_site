package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/config"
	"sjb_site/internal/store"
	"sjb_site/internal/store/dbstore"
	"sjb_site/internal/testutil/beerfake"
)

type cliTurnoverCall struct {
	from     time.Time
	till     time.Time
	onlyPaid bool
}

type cliFakePOS struct {
	mu sync.Mutex

	clients  []beerdomain.POSClient
	articles []beerdomain.POSArticle

	clientsErr  error
	articlesErr error
	turnoverErr error

	clientCalls   int
	articleCalls  int
	turnoverCalls []cliTurnoverCall
}

func (f *cliFakePOS) GetClients(ctx context.Context) ([]beerdomain.POSClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clientCalls++
	if f.clientsErr != nil {
		return nil, f.clientsErr
	}
	return append([]beerdomain.POSClient(nil), f.clients...), nil
}

func (f *cliFakePOS) GetArticles(ctx context.Context) ([]beerdomain.POSArticle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.articleCalls++
	if f.articlesErr != nil {
		return nil, f.articlesErr
	}
	return append([]beerdomain.POSArticle(nil), f.articles...), nil
}

func (f *cliFakePOS) GetTurnoverLines(ctx context.Context, from time.Time, till time.Time, onlyPaid bool) ([]beerdomain.POSTurnoverLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turnoverCalls = append(f.turnoverCalls, cliTurnoverCall{from: from, till: till, onlyPaid: onlyPaid})
	if f.turnoverErr != nil {
		return nil, f.turnoverErr
	}
	return nil, nil
}

func (f *cliFakePOS) counts() (clients, articles, turnover int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clientCalls, f.articleCalls, len(f.turnoverCalls)
}

func (f *cliFakePOS) calls() []cliTurnoverCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]cliTurnoverCall(nil), f.turnoverCalls...)
}

func cliTestNow() time.Time {
	return time.Date(2026, 12, 21, 10, 30, 0, 0, beerdomain.Amsterdam())
}

func cliTestDate(t *testing.T, raw string) time.Time {
	t.Helper()
	day, err := beerdomain.ParseDate(raw)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", raw, err)
	}
	return day
}

func newCLITestEngine(t *testing.T, beerStore store.BeerStore, pos beerdomain.POS, logger *slog.Logger) *beerdomain.Engine {
	t.Helper()
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return beerdomain.NewEngine(beerdomain.EngineParams{
		Store:          beerStore,
		POS:            pos,
		Logger:         logger,
		SyncTime:       "10:15",
		CorrectionDays: 7,
	})
}

func TestParseOptions(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want options
	}{
		{
			name: "sync",
			args: []string{"-sync"},
			want: options{sync: true},
		},
		{
			name: "range",
			args: []string{"-from", "2026-12-01", "-to", "2026-12-31"},
			want: options{
				hasRange: true,
				from:     time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				to:       time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name: "range trims whitespace",
			args: []string{"-from", " 2026-12-01 ", "-to", " 2026-12-31 "},
			want: options{
				hasRange: true,
				from:     time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				to:       time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name: "day",
			args: []string{"-day", "2026-12-20"},
			want: options{
				hasDay: true,
				day:    time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name: "process",
			args: []string{"-process"},
			want: options{process: true},
		},
		{
			name: "process with limit",
			args: []string{"-process", "-limit", "5"},
			want: options{process: true, limit: 5},
		},
		{
			name: "all actions",
			args: []string{
				"-sync",
				"-from", "2026-12-01",
				"-to", "2026-12-02",
				"-day", "2026-12-20",
				"-process",
				"-limit", "3",
			},
			want: options{
				sync:     true,
				hasRange: true,
				from:     time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				to:       time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
				hasDay:   true,
				day:      time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
				process:  true,
				limit:    3,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			got, err := parseOptions(tc.args, &output)
			if err != nil {
				t.Fatalf("parseOptions(%v): %v", tc.args, err)
			}
			if got.sync != tc.want.sync || got.hasRange != tc.want.hasRange || !got.from.Equal(tc.want.from) || !got.to.Equal(tc.want.to) ||
				got.hasDay != tc.want.hasDay || !got.day.Equal(tc.want.day) || got.process != tc.want.process || got.limit != tc.want.limit {
				t.Fatalf("parseOptions(%v) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

func TestParseOptionsErrors(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no action", args: nil, wantErr: "Kies minimaal één actie: -sync, -from/-to, -day of -process"},
		{name: "from without to", args: []string{"-from", "2026-12-01"}, wantErr: "Geef zowel -from als -to op voor een backfill"},
		{name: "to without from", args: []string{"-to", "2026-12-01"}, wantErr: "Geef zowel -from als -to op voor een backfill"},
		{name: "invalid from", args: []string{"-from", "foo", "-to", "2026-12-31"}, wantErr: "Ongeldige -from:"},
		{name: "invalid to", args: []string{"-from", "2026-12-01", "-to", "foo"}, wantErr: "Ongeldige -to:"},
		{name: "reversed range", args: []string{"-from", "2026-12-31", "-to", "2026-12-01"}, wantErr: "De einddatum mag niet voor de startdatum liggen."},
		{name: "invalid day", args: []string{"-day", "foo"}, wantErr: "Ongeldige -day:"},
		{name: "negative limit", args: []string{"-process", "-limit", "-1"}, wantErr: "-limit mag niet negatief zijn"},
		{name: "unexpected arguments", args: []string{"-sync", "extra", "args"}, wantErr: "Onverwachte argumenten: extra args"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			_, err := parseOptions(tc.args, &output)
			if err == nil {
				t.Fatalf("expected error for args %v", tc.args)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestParseOptionsHelp(t *testing.T) {
	var output bytes.Buffer
	_, err := parseOptions([]string{"-h"}, &output)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
	help := output.String()
	for _, want := range []string{"Usage of beersync", "-sync", "-from", "-to", "-day", "-process", "-limit"} {
		if !strings.Contains(help, want) {
			t.Fatalf("expected %q in help output, got %q", want, help)
		}
	}
}

func TestExecuteSync(t *testing.T) {
	now := cliTestNow()
	pos := &cliFakePOS{
		clients:  []beerdomain.POSClient{{ID: 100, Number: 501, Name: "Jan Jansen", AccountBalance: 12.34, IsActive: true}},
		articles: []beerdomain.POSArticle{{ID: 10, Name: "Pils"}},
	}
	beerStore := beerfake.NewStore()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	engine := newCLITestEngine(t, beerStore, pos, logger)

	if err := execute(context.Background(), options{sync: true}, engine, now, logger); err != nil {
		t.Fatalf("execute: %v", err)
	}

	clients, articles, turnover := pos.counts()
	if clients != 1 || articles != 1 || turnover != 7 {
		t.Fatalf("unexpected POS calls: clients=%d articles=%d turnover=%d", clients, articles, turnover)
	}
	state, err := beerStore.GetBeerSyncState()
	if err != nil {
		t.Fatalf("GetBeerSyncState: %v", err)
	}
	if state.LastAccountsSyncAt == nil || !state.LastAccountsSyncAt.Equal(now) ||
		state.LastArticlesSyncAt == nil || !state.LastArticlesSyncAt.Equal(now) ||
		state.LastDailySyncAt == nil || !state.LastDailySyncAt.Equal(now) {
		t.Fatalf("unexpected sync state timestamps: %+v", state)
	}
	if state.LastError != "" {
		t.Fatalf("unexpected sync state error: %q", state.LastError)
	}
	jobs, err := beerStore.GetBeerSyncJobs(50)
	if err != nil {
		t.Fatalf("GetBeerSyncJobs: %v", err)
	}
	if len(jobs) != 7 {
		t.Fatalf("expected 7 jobs, got %d", len(jobs))
	}
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobSucceeded || job.Attempts != 1 {
			t.Fatalf("unexpected job after sync: %+v", job)
		}
	}
	if !strings.Contains(logs.String(), "BEER-synchronisatie uitgevoerd") {
		t.Fatalf("expected sync log, got %q", logs.String())
	}
}

func TestExecuteBackfillAndProcessLimit(t *testing.T) {
	now := cliTestNow()
	pos := &cliFakePOS{}
	beerStore := beerfake.NewStore()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	engine := newCLITestEngine(t, beerStore, pos, logger)

	opts := options{
		hasRange: true,
		from:     cliTestDate(t, "2026-12-01"),
		to:       cliTestDate(t, "2026-12-03"),
		process:  true,
		limit:    2,
	}
	if err := execute(context.Background(), opts, engine, now, logger); err != nil {
		t.Fatalf("execute: %v", err)
	}

	jobs, err := beerStore.GetBeerSyncJobs(20)
	if err != nil {
		t.Fatalf("GetBeerSyncJobs: %v", err)
	}
	if len(jobs) != 3 {
		t.Fatalf("expected 3 jobs, got %d: %+v", len(jobs), jobs)
	}
	counts := map[string]int{}
	for _, job := range jobs {
		counts[job.Status]++
	}
	if counts[store.BeerSyncJobSucceeded] != 2 || counts[store.BeerSyncJobPending] != 1 {
		t.Fatalf("expected 2 succeeded and 1 pending, got %+v", counts)
	}
	calls := pos.calls()
	if len(calls) != 2 {
		t.Fatalf("expected 2 turnover calls, got %d", len(calls))
	}
	// Due jobs are processed oldest kassadag first.
	for i, raw := range []string{"2026-12-01", "2026-12-02"} {
		wantStart, wantEnd := beerdomain.BusinessDayBounds(cliTestDate(t, raw))
		if !calls[i].from.Equal(wantStart) || !calls[i].till.Equal(wantEnd) || !calls[i].onlyPaid {
			t.Fatalf("unexpected call %d: %+v, want [%v, %v) onlyPaid", i, calls[i], wantStart, wantEnd)
		}
	}
	out := logs.String()
	for _, want := range []string{
		"BEER-backfill in wachtrij gezet",
		"from=2026-12-01",
		"to=2026-12-03",
		"BEER-wachtrij verwerkt",
		"processed=2",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in logs, got %q", want, out)
		}
	}
}

func TestExecuteDayAndProcess(t *testing.T) {
	t.Run("day enqueued and processed", func(t *testing.T) {
		now := cliTestNow()
		pos := &cliFakePOS{}
		beerStore := beerfake.NewStore()
		var logs bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logs, nil))
		engine := newCLITestEngine(t, beerStore, pos, logger)

		opts := options{hasDay: true, day: cliTestDate(t, "2026-12-20"), process: true}
		if err := execute(context.Background(), opts, engine, now, logger); err != nil {
			t.Fatalf("execute: %v", err)
		}
		jobs, _ := beerStore.GetBeerSyncJobs(10)
		if len(jobs) != 1 || jobs[0].Status != store.BeerSyncJobSucceeded || jobs[0].Attempts != 1 {
			t.Fatalf("unexpected jobs after day+process: %+v", jobs)
		}
		if jobs[0].BusinessDate.Format("2006-01-02") != "2026-12-20" {
			t.Fatalf("unexpected business date: %v", jobs[0].BusinessDate)
		}
		if calls := pos.calls(); len(calls) != 1 {
			t.Fatalf("expected 1 turnover call, got %d", len(calls))
		}
		out := logs.String()
		for _, want := range []string{"BEER-kassadag in wachtrij gezet", "day=2026-12-20", "processed=1"} {
			if !strings.Contains(out, want) {
				t.Fatalf("expected %q in logs, got %q", want, out)
			}
		}
	})

	t.Run("day without process stays queued", func(t *testing.T) {
		now := cliTestNow()
		pos := &cliFakePOS{}
		beerStore := beerfake.NewStore()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		engine := newCLITestEngine(t, beerStore, pos, logger)

		opts := options{hasDay: true, day: cliTestDate(t, "2026-12-19")}
		if err := execute(context.Background(), opts, engine, now, logger); err != nil {
			t.Fatalf("execute: %v", err)
		}
		jobs, _ := beerStore.GetBeerSyncJobs(10)
		if len(jobs) != 1 || jobs[0].Status != store.BeerSyncJobPending || jobs[0].Attempts != 0 {
			t.Fatalf("expected pending job, got %+v", jobs)
		}
		if _, _, turnover := pos.counts(); turnover != 0 {
			t.Fatalf("did not expect turnover calls without -process, got %d", turnover)
		}
	})

	t.Run("process all existing jobs", func(t *testing.T) {
		now := cliTestNow()
		pos := &cliFakePOS{}
		beerStore := beerfake.NewStore()
		for _, raw := range []string{"2026-12-18", "2026-12-19"} {
			if err := beerStore.EnqueueBeerSyncJob(cliTestDate(t, raw), now, false); err != nil {
				t.Fatalf("EnqueueBeerSyncJob: %v", err)
			}
		}
		var logs bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logs, nil))
		engine := newCLITestEngine(t, beerStore, pos, logger)

		if err := execute(context.Background(), options{process: true}, engine, now, logger); err != nil {
			t.Fatalf("execute: %v", err)
		}
		jobs, _ := beerStore.GetBeerSyncJobs(10)
		if len(jobs) != 2 {
			t.Fatalf("expected 2 jobs, got %+v", jobs)
		}
		for _, job := range jobs {
			if job.Status != store.BeerSyncJobSucceeded {
				t.Fatalf("expected job succeeded, got %+v", job)
			}
		}
		if !strings.Contains(logs.String(), "processed=2") {
			t.Fatalf("expected processed=2 in logs, got %q", logs.String())
		}
	})
}

func TestExecuteErrors(t *testing.T) {
	now := cliTestNow()
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("sync error", func(t *testing.T) {
		pos := &cliFakePOS{clientsErr: errors.New("kassa stuk")}
		beerStore := beerfake.NewStore()
		engine := newCLITestEngine(t, beerStore, pos, discard)
		err := execute(context.Background(), options{sync: true}, engine, now, discard)
		if err == nil || !strings.Contains(err.Error(), "synchroniseren:") || !strings.Contains(err.Error(), "kassa stuk") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("backfill reversed range", func(t *testing.T) {
		pos := &cliFakePOS{}
		beerStore := beerfake.NewStore()
		engine := newCLITestEngine(t, beerStore, pos, discard)
		opts := options{hasRange: true, from: cliTestDate(t, "2026-12-02"), to: cliTestDate(t, "2026-12-01")}
		err := execute(context.Background(), opts, engine, now, discard)
		if err == nil || !strings.Contains(err.Error(), "backfill in wachtrij zetten: De einddatum mag niet voor de startdatum liggen.") {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(beerStore.Jobs) != 0 {
			t.Fatalf("did not expect jobs for reversed backfill, got %+v", beerStore.Jobs)
		}
	})

	t.Run("backfill too long", func(t *testing.T) {
		pos := &cliFakePOS{}
		beerStore := beerfake.NewStore()
		engine := newCLITestEngine(t, beerStore, pos, discard)
		opts := options{hasRange: true, from: cliTestDate(t, "2024-01-01"), to: cliTestDate(t, "2026-01-01")}
		err := execute(context.Background(), opts, engine, now, discard)
		if err == nil || !strings.Contains(err.Error(), "Backfill kan maximaal 731 dagen per keer bevatten.") {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(beerStore.Jobs) != 0 {
			t.Fatalf("did not expect jobs for oversized backfill, got %+v", beerStore.Jobs)
		}
	})

	t.Run("day with unconfigured engine", func(t *testing.T) {
		beerStore := beerfake.NewStore()
		engine := newCLITestEngine(t, beerStore, nil, discard)
		opts := options{hasDay: true, day: cliTestDate(t, "2026-12-20")}
		err := execute(context.Background(), opts, engine, now, discard)
		if err == nil || !strings.Contains(err.Error(), "kassadag in wachtrij zetten:") || !errors.Is(err, beerdomain.ErrPOSNotConfigured) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("process with unconfigured engine", func(t *testing.T) {
		beerStore := beerfake.NewStore()
		engine := newCLITestEngine(t, beerStore, nil, discard)
		err := execute(context.Background(), options{process: true}, engine, now, discard)
		if err == nil || !strings.Contains(err.Error(), "wachtrij verwerken:") || !errors.Is(err, beerdomain.ErrPOSNotConfigured) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("process turnover error fails job", func(t *testing.T) {
		pos := &cliFakePOS{turnoverErr: errors.New("turnover stuk")}
		beerStore := beerfake.NewStore()
		if err := beerStore.EnqueueBeerSyncJob(cliTestDate(t, "2026-12-20"), now, false); err != nil {
			t.Fatalf("EnqueueBeerSyncJob: %v", err)
		}
		engine := newCLITestEngine(t, beerStore, pos, discard)
		err := execute(context.Background(), options{process: true}, engine, now, discard)
		if err == nil || !strings.Contains(err.Error(), "wachtrij verwerken: turnover stuk") {
			t.Fatalf("unexpected error: %v", err)
		}
		jobs, _ := beerStore.GetBeerSyncJobs(10)
		if len(jobs) != 1 || jobs[0].Status != store.BeerSyncJobFailed || jobs[0].LastError != "turnover stuk" {
			t.Fatalf("expected failed job with error, got %+v", jobs)
		}
	})
}

func TestBuildEngine(t *testing.T) {
	valid := func() *config.Config {
		return &config.Config{
			POSURL:             "https://pos.example.test/api",
			POSDatabase:        "DEMO",
			POSUsername:        "gebruiker",
			POSPassword:        "geheim",
			POSAppToken:        "token",
			POSAppName:         "SintJansbrug",
			POSTimeout:         time.Second,
			BeerSyncTime:       "10:15",
			BeerCorrectionDays: 7,
		}
	}
	beerStore := dbstore.NewBeerStore(dbstore.BeerStoreParams{})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("valid config", func(t *testing.T) {
		engine, err := buildEngine(valid(), beerStore, logger)
		if err != nil {
			t.Fatalf("buildEngine: %v", err)
		}
		if engine == nil || !engine.Configured() {
			t.Fatalf("expected configured engine, got %+v", engine)
		}
	})

	t.Run("valid http url", func(t *testing.T) {
		cfg := valid()
		cfg.POSURL = "http://pos.example.test:3064/api"
		engine, err := buildEngine(cfg, beerStore, logger)
		if err != nil {
			t.Fatalf("buildEngine: %v", err)
		}
		if engine == nil || !engine.Configured() {
			t.Fatalf("expected configured engine for http url, got %+v", engine)
		}
	})

	cases := []struct {
		name    string
		mutate  func(*config.Config)
		wantErr string
	}{
		{
			name:    "missing url",
			mutate:  func(cfg *config.Config) { cfg.POSURL = "  " },
			wantErr: "POS_URL is niet ingesteld",
		},
		{
			name:    "invalid url",
			mutate:  func(cfg *config.Config) { cfg.POSURL = "ftp://pos.example.test" },
			wantErr: "POS_URL is geen geldige http(s)-URL",
		},
		{
			name:    "malformed url",
			mutate:  func(cfg *config.Config) { cfg.POSURL = "://geen url" },
			wantErr: "POS_URL is geen geldige http(s)-URL",
		},
		{
			name:    "soap url rejected",
			mutate:  func(cfg *config.Config) { cfg.POSURL = "https://pos.example:3063/shield/tpapi/soap/ITPAPIPOS" },
			wantErr: "POS_URL is een SOAP/WSDL-adres",
		},
		{
			name:    "missing database",
			mutate:  func(cfg *config.Config) { cfg.POSDatabase = "  " },
			wantErr: "POS_DATABASE is niet ingesteld",
		},
		{
			name:    "missing username",
			mutate:  func(cfg *config.Config) { cfg.POSUsername = "" },
			wantErr: "POS-inloggegevens zijn niet volledig ingesteld",
		},
		{
			name:    "missing password",
			mutate:  func(cfg *config.Config) { cfg.POSPassword = "" },
			wantErr: "POS-inloggegevens zijn niet volledig ingesteld",
		},
		{
			name:    "missing app token",
			mutate:  func(cfg *config.Config) { cfg.POSAppToken = " " },
			wantErr: "POS-inloggegevens zijn niet volledig ingesteld",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid()
			tc.mutate(cfg)
			engine, err := buildEngine(cfg, beerStore, logger)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error %q, got engine=%v err=%v", tc.wantErr, engine, err)
			}
		})
	}
}
