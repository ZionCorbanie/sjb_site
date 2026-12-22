package admin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/store"
	"sjb_site/internal/testutil/beerfake"
)

type adminBeerTurnoverCall struct {
	from     time.Time
	till     time.Time
	onlyPaid bool
}

type adminBeerFakePOS struct {
	mu sync.Mutex

	clients    []beerdomain.POSClient
	articles   []beerdomain.POSArticle
	linesByDay map[string][]beerdomain.POSTurnoverLine

	clientsErr  error
	articlesErr error
	turnoverErr error

	clientCalls   int
	articleCalls  int
	turnoverCalls []adminBeerTurnoverCall
}

func (f *adminBeerFakePOS) GetClients(ctx context.Context) ([]beerdomain.POSClient, error) {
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

func (f *adminBeerFakePOS) GetArticles(ctx context.Context) ([]beerdomain.POSArticle, error) {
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

func (f *adminBeerFakePOS) GetTurnoverLines(ctx context.Context, from time.Time, till time.Time, onlyPaid bool) ([]beerdomain.POSTurnoverLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turnoverCalls = append(f.turnoverCalls, adminBeerTurnoverCall{from: from, till: till, onlyPaid: onlyPaid})
	if f.turnoverErr != nil {
		return nil, f.turnoverErr
	}
	day := from.In(beerdomain.Amsterdam()).Format("2006-01-02")
	return append([]beerdomain.POSTurnoverLine(nil), f.linesByDay[day]...), nil
}

func (f *adminBeerFakePOS) counts() (clients, articles, turnover int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clientCalls, f.articleCalls, len(f.turnoverCalls)
}

func (f *adminBeerFakePOS) calls() []adminBeerTurnoverCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]adminBeerTurnoverCall(nil), f.turnoverCalls...)
}

type adminBeerFixture struct {
	handler  *BeerHandler
	beer     *beerfake.Store
	groups   *stubAdminGroupStore
	pos      *adminBeerFakePOS
	activity *stubAdminActivityStore
	now      time.Time
}

func adminBeerTestNow() time.Time {
	return time.Date(2026, 12, 21, 10, 30, 0, 0, beerdomain.Amsterdam())
}

func adminBeerDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newAdminBeerFixture(t *testing.T, pos *adminBeerFakePOS) *adminBeerFixture {
	t.Helper()
	if pos == nil {
		pos = &adminBeerFakePOS{}
	}
	beerStore := beerfake.NewStore()
	groupStore := &stubAdminGroupStore{}
	now := adminBeerTestNow()
	activity := &stubAdminActivityStore{}
	engine := beerdomain.NewEngine(beerdomain.EngineParams{
		Store:          beerStore,
		POS:            pos,
		Logger:         adminBeerDiscardLogger(),
		SyncTime:       "10:15",
		CorrectionDays: 7,
	})
	handler := NewBeerHandler(BeerHandlerParams{
		BeerStore:     beerStore,
		GroupStore:    groupStore,
		Engine:        engine,
		ActivityStore: activity,
		Now:           func() time.Time { return now },
		Async:         func(fn func()) { fn() },
	})
	return &adminBeerFixture{handler: handler, beer: beerStore, groups: groupStore, pos: pos, activity: activity, now: now}
}

func newUnconfiguredAdminBeerFixture(t *testing.T) *adminBeerFixture {
	t.Helper()
	beerStore := beerfake.NewStore()
	groupStore := &stubAdminGroupStore{}
	now := adminBeerTestNow()
	activity := &stubAdminActivityStore{}
	handler := NewBeerHandler(BeerHandlerParams{
		BeerStore:     beerStore,
		GroupStore:    groupStore,
		Engine:        nil,
		ActivityStore: activity,
		Now:           func() time.Time { return now },
		Async:         func(fn func()) { fn() },
	})
	return &adminBeerFixture{handler: handler, beer: beerStore, groups: groupStore, pos: &adminBeerFakePOS{}, activity: activity, now: now}
}

func adminBeerActor() *store.User {
	return &store.User{ID: 1, FirstName: "Sanne", LastName: "Bakker", UserType: "admin"}
}

func adminBeerActionRequest(method, target string, actor *store.User) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	if actor != nil {
		req = withAdminGroupUser(req, actor)
	}
	return req
}

func adminBeerFormRequest(t *testing.T, method, target string, values url.Values, actor *store.User) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if actor != nil {
		req = withAdminGroupUser(req, actor)
	}
	return req
}

func adminBeerDate(t *testing.T, raw string) time.Time {
	t.Helper()
	day, err := beerdomain.ParseDate(raw)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", raw, err)
	}
	return day
}

func adminBeerUintPtr(value uint) *uint {
	return &value
}

func seedAdminBeerAccounts(t *testing.T, beerStore *beerfake.Store) {
	t.Helper()
	seen := time.Date(2026, 12, 20, 10, 15, 0, 0, beerdomain.Amsterdam())
	if err := beerStore.UpsertBeerAccounts([]store.BeerAccount{
		{
			PosClientID:  100,
			DebtorNumber: adminBeerUintPtr(501),
			Name:         "Jan Jansen",
			BalanceCents: 1234,
			IsActive:     true,
			LastSeenAt:   seen,
		},
		{
			PosClientID:  200,
			DebtorNumber: adminBeerUintPtr(601),
			Name:         "Com Activiteitencommissie",
			IsShared:     true,
			IsBeer:       true,
			BalanceCents: -250,
			IsActive:     false,
			LastSeenAt:   seen,
		},
		{
			PosClientID:  300,
			DebtorNumber: nil,
			Name:         "Onbekend account",
			BalanceCents: 500,
			IsActive:     true,
			LastSeenAt:   seen,
		},
	}); err != nil {
		t.Fatalf("UpsertBeerAccounts: %v", err)
	}
	beerStore.Owners = []store.BeerDebtorOwner{
		{DebtorNumber: 501, Kind: "user", ID: 7, Name: "Jan Jansen"},
		{DebtorNumber: 601, Kind: "group", ID: 5, Name: "Com Activiteitencommissie"},
	}
}

func seedAdminBeerJobs(t *testing.T, beerStore *beerfake.Store, now time.Time) {
	t.Helper()
	for _, raw := range []string{"2026-12-20", "2026-12-19", "2026-12-18"} {
		if err := beerStore.EnqueueBeerSyncJob(adminBeerDate(t, raw), now, false); err != nil {
			t.Fatalf("EnqueueBeerSyncJob: %v", err)
		}
	}
	claimed, err := beerStore.ClaimNextBeerSyncJob(now)
	if err != nil || claimed == nil || claimed.BusinessDate.Format("2006-01-02") != "2026-12-18" {
		t.Fatalf("claim succeeded job: %+v, %v", claimed, err)
	}
	if err := beerStore.CompleteBeerSyncJob(claimed.ID, now); err != nil {
		t.Fatalf("CompleteBeerSyncJob: %v", err)
	}
	claimed, err = beerStore.ClaimNextBeerSyncJob(now)
	if err != nil || claimed == nil || claimed.BusinessDate.Format("2006-01-02") != "2026-12-19" {
		t.Fatalf("claim failed job: %+v, %v", claimed, err)
	}
	if err := beerStore.FailBeerSyncJob(claimed.ID, "kassa storing", now.Add(5*time.Minute), now); err != nil {
		t.Fatalf("FailBeerSyncJob: %v", err)
	}
}

func TestBeerAdminShowRendersAccountsJobsStateAndStatusMessages(t *testing.T) {
	fixture := newAdminBeerFixture(t, nil)
	seedAdminBeerAccounts(t, fixture.beer)
	seedAdminBeerJobs(t, fixture.beer, fixture.now)
	accountsAt := time.Date(2026, 12, 20, 10, 15, 0, 0, beerdomain.Amsterdam())
	articlesAt := time.Date(2026, 12, 20, 10, 16, 0, 0, beerdomain.Amsterdam())
	dailyAt := time.Date(2026, 12, 20, 10, 17, 0, 0, beerdomain.Amsterdam())
	if err := fixture.beer.SaveBeerSyncState(&store.BeerSyncState{
		LastAccountsSyncAt: &accountsAt,
		LastArticlesSyncAt: &articlesAt,
		LastDailySyncAt:    &dailyAt,
		LastScheduledDate:  "2026-12-20",
		LastError:          "laatste fout",
	}); err != nil {
		t.Fatalf("SaveBeerSyncState: %v", err)
	}

	req := adminBeerActionRequest(http.MethodGet, "/admin/pas?status=sync_ok", adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.Show(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Synchronisatie afgerond.",
		"Laatste synchronisatiefout:",
		"laatste fout",
		"20-12-2026 10:15",
		"20-12-2026 10:16",
		"20-12-2026 10:17",
		"Jan Jansen",
		"501",
		"€ 12,34",
		`/admin/leden/7`,
		"Com Activiteitencommissie",
		"601",
		"-€ 2,50",
		`/admin/groepen/5`,
		"Onbekend account",
		"€ 5,00",
		"Niet gekoppeld",
		"Persoonlijk",
		"BEER / gedeeld",
		"Actief",
		"Inactief",
		"Wachtrij",
		"Mislukt",
		"Voltooid",
		"kassa storing",
		`action="/admin/pas/sync"`,
		`action="/admin/pas/sync-day"`,
		`id="beer-job-filters"`,
		`id="beer-jobs-results"`,
		`hx-target="#beer-jobs-results"`,
		`id="beer-account-filters"`,
		`id="beer-accounts-results"`,
		`hx-target="#beer-accounts-results"`,
		`hx-trigger="input changed delay:350ms, search"`,
		`hx-include="#beer-account-filters"`,
		`hx-push-url="true"`,
		`name="q"`,
		`name="mapping"`,
		`type="date"`,
		"Gekoppeld",
		"Niet gekoppeld",
		"3 van 3 accounts",
		`value="2026-12-14"`,
		`value="2026-12-20"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin BEER page", want)
		}
	}
	if strings.Contains(body, "Kassakoppeling niet geconfigureerd") {
		t.Fatalf("did not expect unconfigured warning for configured handler")
	}

	statusCases := map[string]string{
		"sync_ok":     "Synchronisatie afgerond.",
		"sync_error":  "Synchronisatie is niet gelukt. Bekijk de laatste fout en de synchronisatietaken.",
		"sync_locked": "Er loopt al een synchronisatie. Probeer het later opnieuw.",
		"sync_queued": "Synchronisatie van de gekozen periode staat in de wachtrij.",
		"day_queued":  "Kassadag staat opnieuw in de wachtrij.",
	}
	for status, want := range statusCases {
		t.Run(status, func(t *testing.T) {
			req := adminBeerActionRequest(http.MethodGet, "/admin/pas?status="+status, adminBeerActor())
			rec := httptest.NewRecorder()
			fixture.handler.Show(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), want) {
				t.Fatalf("expected status message %q", want)
			}
		})
	}
}

func TestBeerAdminAccountSearchAndMappingFilter(t *testing.T) {
	fixture := newAdminBeerFixture(t, nil)
	seedAdminBeerAccounts(t, fixture.beer)

	cases := []struct {
		name    string
		target  string
		want    []string
		notWant []string
	}{
		{
			name:    "search by name",
			target:  "/admin/pas?q=jan",
			want:    []string{"Jan Jansen", "501", "1 van 3 accounts", `value="jan"`},
			notWant: []string{"Com Activiteitencommissie", "Onbekend account"},
		},
		{
			name:    "search by debtor number",
			target:  "/admin/pas?q=601",
			want:    []string{"Com Activiteitencommissie", "601", "1 van 3 accounts"},
			notWant: []string{"Jan Jansen", "Onbekend account"},
		},
		{
			name:    "filter linked",
			target:  "/admin/pas?mapping=linked",
			want:    []string{"Jan Jansen", "Com Activiteitencommissie", "2 van 3 accounts"},
			notWant: []string{"Onbekend account"},
		},
		{
			name:    "filter unlinked",
			target:  "/admin/pas?mapping=unlinked",
			want:    []string{"Onbekend account", "1 van 3 accounts"},
			notWant: []string{"Jan Jansen", "Com Activiteitencommissie"},
		},
		{
			name:    "combined search and filter",
			target:  "/admin/pas?q=onbekend&mapping=unlinked",
			want:    []string{"Onbekend account", "1 van 3 accounts"},
			notWant: []string{"Jan Jansen", "Com Activiteitencommissie"},
		},
		{
			name:    "no results",
			target:  "/admin/pas?q=bestaatniet",
			want:    []string{"Geen kassa-accounts gevonden voor deze zoekopdracht."},
			notWant: []string{"Jan Jansen", "Com Activiteitencommissie", "Onbekend account"},
		},
		{
			name:   "unknown mapping filter is ignored",
			target: "/admin/pas?mapping=onbekend",
			want:   []string{"3 van 3 accounts", "Jan Jansen", "Com Activiteitencommissie", "Onbekend account"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			fixture.handler.Show(rec, adminBeerActionRequest(http.MethodGet, tc.target, adminBeerActor()))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Fatalf("expected %q in filtered admin BEER page", want)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(body, notWant) {
					t.Fatalf("did not expect %q in filtered admin BEER page", notWant)
				}
			}
		})
	}
}

func TestBeerAdminSyncJobDateFilter(t *testing.T) {
	fixture := newAdminBeerFixture(t, nil)
	seedAdminBeerAccounts(t, fixture.beer)
	seedAdminBeerJobs(t, fixture.beer, fixture.now)
	if err := fixture.beer.EnqueueBeerSyncJob(adminBeerDate(t, "2026-11-05"), fixture.now, false); err != nil {
		t.Fatalf("EnqueueBeerSyncJob: %v", err)
	}

	cases := []struct {
		name    string
		target  string
		want    []string
		notWant []string
	}{
		{
			name:    "defaults to last seven closed days",
			target:  "/admin/pas",
			want:    []string{`value="2026-12-14"`, `value="2026-12-20"`, "3 taken", "20-12-2026"},
			notWant: []string{"05-11-2026"},
		},
		{
			name:    "filters November tasks",
			target:  "/admin/pas?job_from=01-11-2026&job_to=30-11-2026",
			want:    []string{`value="2026-11-01"`, `value="2026-11-30"`, "1 taken", "05-11-2026"},
			notWant: []string{"18-12-2026", "19-12-2026"},
		},
		{
			name:   "ISO dates remain accepted and shown in Dutch format",
			target: "/admin/pas?job_from=2026-11-01&job_to=2026-11-30",
			want:   []string{`value="2026-11-01"`, `value="2026-11-30"`, "1 taken", "05-11-2026"},
		},
		{
			name:    "one-sided from filter",
			target:  "/admin/pas?job_from=19-12-2026&job_to=",
			want:    []string{"2 taken", "20-12-2026", "19-12-2026"},
			notWant: []string{"18-12-2026", "05-11-2026"},
		},
		{
			name:   "explicit empty dates show all tasks",
			target: "/admin/pas?job_from=&job_to=",
			want:   []string{"4 taken", "05-11-2026", "20-12-2026", "18-12-2026"},
		},
		{
			name:   "invalid date shows error",
			target: "/admin/pas?job_from=31-02-2026&job_to=20-12-2026",
			want:   []string{"Kies een geldige startdatum."},
		},
		{
			name:   "reversed range shows error",
			target: "/admin/pas?job_from=20-12-2026&job_to=19-12-2026",
			want:   []string{"De einddatum mag niet voor de startdatum liggen."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			fixture.handler.Show(rec, adminBeerActionRequest(http.MethodGet, tc.target, adminBeerActor()))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Fatalf("expected %q in filtered tasks page", want)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(body, notWant) {
					t.Fatalf("did not expect %q in filtered tasks page", notWant)
				}
			}
		})
	}
}

func TestBeerAdminHTMXSwapsOnlyTheRequestedResults(t *testing.T) {
	fixture := newAdminBeerFixture(t, nil)
	seedAdminBeerAccounts(t, fixture.beer)
	seedAdminBeerJobs(t, fixture.beer, fixture.now)
	if err := fixture.beer.EnqueueBeerSyncJob(adminBeerDate(t, "2026-11-05"), fixture.now, false); err != nil {
		t.Fatalf("EnqueueBeerSyncJob: %v", err)
	}

	t.Run("account results", func(t *testing.T) {
		req := adminBeerActionRequest(http.MethodGet, "/admin/pas?q=jan&job_from=01-11-2026&job_to=30-11-2026", adminBeerActor())
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "beer-accounts-results")
		rec := httptest.NewRecorder()
		fixture.handler.Show(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Jan Jansen") || !strings.Contains(body, "1 van 3 accounts") {
			t.Fatalf("expected filtered account result, got %s", body)
		}
		for _, want := range []string{`id="beer-job-query"`, `hx-swap-oob="true"`, `value="jan"`} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected OOB sync %q in account HTMX partial", want)
			}
		}
		for _, notWant := range []string{"Com Activiteitencommissie", "Onbekend account", "Synchronisatietaken", "Terug naar beheer", "id=\"beer-admin\""} {
			if strings.Contains(body, notWant) {
				t.Fatalf("did not expect %q in account HTMX partial", notWant)
			}
		}
	})

	t.Run("job results", func(t *testing.T) {
		req := adminBeerActionRequest(http.MethodGet, "/admin/pas?q=jan&job_from=01-11-2026&job_to=30-11-2026", adminBeerActor())
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "beer-jobs-results")
		rec := httptest.NewRecorder()
		fixture.handler.Show(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "05-11-2026") || !strings.Contains(body, "1 taken") {
			t.Fatalf("expected filtered job result, got %s", body)
		}
		for _, want := range []string{`id="beer-account-job-from"`, `hx-swap-oob="true"`, `value="2026-11-01"`} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected OOB sync %q in jobs HTMX partial", want)
			}
		}
		for _, notWant := range []string{"20-12-2026", "Kassa-accounts", "Terug naar beheer", "id=\"beer-admin\""} {
			if strings.Contains(body, notWant) {
				t.Fatalf("did not expect %q in jobs HTMX partial", notWant)
			}
		}
	})
}

func TestBeerAdminShowUnconfiguredState(t *testing.T) {
	fixture := newUnconfiguredAdminBeerFixture(t)
	req := adminBeerActionRequest(http.MethodGet, "/admin/pas", adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.Show(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Kassakoppeling niet geconfigureerd",
		"POS_URL",
		"POS_DATABASE",
		"POS_USERNAME",
		"POS_PASSWORD",
		"POS_APP_TOKEN",
		"Geen synchronisatietaken in de gekozen periode.",
		"Nog geen kassa-accounts opgehaald.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in unconfigured admin BEER page", want)
		}
	}
	if strings.Contains(body, `action="/admin/pas/sync"`) {
		t.Fatalf("did not expect sync forms when POS is not configured")
	}
}

type beerAdminErrorStore struct {
	store.BeerStore
	accountsErr error
	ownersErr   error
	jobsErr     error
	stateErr    error
}

func (s *beerAdminErrorStore) GetAllBeerAccounts() ([]store.BeerAccount, error) {
	if s.accountsErr != nil {
		return nil, s.accountsErr
	}
	return s.BeerStore.GetAllBeerAccounts()
}

func (s *beerAdminErrorStore) GetBeerDebtorOwners() ([]store.BeerDebtorOwner, error) {
	if s.ownersErr != nil {
		return nil, s.ownersErr
	}
	return s.BeerStore.GetBeerDebtorOwners()
}

func (s *beerAdminErrorStore) GetBeerSyncJobs(limit int) ([]store.BeerSyncJob, error) {
	if s.jobsErr != nil {
		return nil, s.jobsErr
	}
	return s.BeerStore.GetBeerSyncJobs(limit)
}

func (s *beerAdminErrorStore) GetBeerSyncJobsBetween(from time.Time, to time.Time, limit int) ([]store.BeerSyncJob, error) {
	if s.jobsErr != nil {
		return nil, s.jobsErr
	}
	return s.BeerStore.GetBeerSyncJobsBetween(from, to, limit)
}

func (s *beerAdminErrorStore) GetBeerSyncState() (*store.BeerSyncState, error) {
	if s.stateErr != nil {
		return nil, s.stateErr
	}
	return s.BeerStore.GetBeerSyncState()
}

func TestBeerAdminShowReturns500WhenStoreFails(t *testing.T) {
	cases := []struct {
		name string
		err  error
		wrap func(*beerAdminErrorStore, error)
		want string
	}{
		{name: "accounts", want: "Error getting BEER accounts", wrap: func(s *beerAdminErrorStore, err error) { s.accountsErr = err }},
		{name: "owners", want: "Error getting debtor owners", wrap: func(s *beerAdminErrorStore, err error) { s.ownersErr = err }},
		{name: "jobs", want: "Error getting BEER sync jobs", wrap: func(s *beerAdminErrorStore, err error) { s.jobsErr = err }},
		{name: "state", want: "Error getting BEER sync state", wrap: func(s *beerAdminErrorStore, err error) { s.stateErr = err }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := &beerAdminErrorStore{BeerStore: beerfake.NewStore()}
			tc.wrap(wrapped, errors.New("database stuk"))
			handler := NewBeerHandler(BeerHandlerParams{
				BeerStore: wrapped,
				Now:       adminBeerTestNow,
				Async:     func(fn func()) { fn() },
			})
			rec := httptest.NewRecorder()
			handler.Show(rec, adminBeerActionRequest(http.MethodGet, "/admin/pas", adminBeerActor()))
			if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("expected 500 with %q, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestBeerAdminSyncSuccessLogsActivityAndRedirects(t *testing.T) {
	fixture := newAdminBeerFixture(t, &adminBeerFakePOS{
		clients:  []beerdomain.POSClient{{ID: 100, Number: 501, Name: "Jan", AccountBalance: 10, IsActive: true}},
		articles: []beerdomain.POSArticle{{ID: 5, Name: "Pils"}},
	})
	req := adminBeerActionRequest(http.MethodPost, "/admin/pas/sync", adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.Sync(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/admin/pas?status=sync_ok" {
		t.Fatalf("unexpected redirect %q", location)
	}
	if len(fixture.activity.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %+v", fixture.activity.entries)
	}
	entry := fixture.activity.entries[0]
	if entry.ActorID != 1 || entry.ActorName != "Sanne Bakker" || entry.EntityType != "beer" || entry.Action != "sync" || entry.EntityID != 0 || entry.Summary != "BEER-synchronisatie uitgevoerd" {
		t.Fatalf("unexpected activity entry: %+v", entry)
	}
	account, err := fixture.beer.GetBeerAccountByDebtorNumber(501)
	if err != nil || account == nil || account.BalanceCents != 1000 {
		t.Fatalf("expected synced account, got %+v, %v", account, err)
	}
	jobs, err := fixture.beer.GetBeerSyncJobs(50)
	if err != nil || len(jobs) != 7 {
		t.Fatalf("expected 7 correction-window jobs, got %d, %v", len(jobs), err)
	}
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobSucceeded {
			t.Fatalf("expected all jobs processed synchronously, got %+v", job)
		}
	}
	state, err := fixture.beer.GetBeerSyncState()
	if err != nil {
		t.Fatalf("GetBeerSyncState: %v", err)
	}
	if state.LastAccountsSyncAt == nil || !state.LastAccountsSyncAt.Equal(fixture.now) {
		t.Fatalf("unexpected LastAccountsSyncAt: %v", state.LastAccountsSyncAt)
	}
	if state.LastArticlesSyncAt == nil || !state.LastArticlesSyncAt.Equal(fixture.now) {
		t.Fatalf("unexpected LastArticlesSyncAt: %v", state.LastArticlesSyncAt)
	}
	if state.LastDailySyncAt == nil || !state.LastDailySyncAt.Equal(fixture.now) {
		t.Fatalf("unexpected LastDailySyncAt: %v", state.LastDailySyncAt)
	}
	if state.LastScheduledDate != "" || state.LastError != "" {
		t.Fatalf("unexpected state after manual sync: %+v", state)
	}
	clients, articles, turnover := fixture.pos.counts()
	if clients != 1 || articles != 1 || turnover != 7 {
		t.Fatalf("unexpected POS calls: clients=%d articles=%d turnover=%d", clients, articles, turnover)
	}
}

func TestBeerAdminSyncRangeUsesSelectedPeriodAndClearsError(t *testing.T) {
	fixture := newAdminBeerFixture(t, &adminBeerFakePOS{
		clients:  []beerdomain.POSClient{{ID: 100, Number: 501, Name: "Jan", AccountBalance: 10, IsActive: true}},
		articles: []beerdomain.POSArticle{{ID: 5, Name: "Pils"}},
	})
	if err := fixture.beer.SaveBeerSyncState(&store.BeerSyncState{LastError: "oude fout"}); err != nil {
		t.Fatalf("SaveBeerSyncState: %v", err)
	}
	req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync", url.Values{
		"from": {"2026-12-01"},
		"to":   {"2026-12-03"},
	}, adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.Sync(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/admin/pas?job_from=2026-12-01&job_to=2026-12-03&status=sync_queued" {
		t.Fatalf("unexpected redirect %q", location)
	}

	jobs, err := fixture.beer.GetBeerSyncJobs(50)
	if err != nil || len(jobs) != 3 {
		t.Fatalf("expected 3 selected-day jobs, got %d, %v", len(jobs), err)
	}
	seenDays := map[string]bool{}
	for _, job := range jobs {
		seenDays[job.BusinessDate.Format("2006-01-02")] = true
		if job.Status != store.BeerSyncJobSucceeded || job.Attempts != 1 {
			t.Fatalf("expected job succeeded, got %+v", job)
		}
	}
	for _, day := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
		if !seenDays[day] {
			t.Fatalf("expected job for %s, got %+v", day, seenDays)
		}
	}
	calls := fixture.pos.calls()
	if len(calls) != 3 {
		t.Fatalf("expected 3 turnover calls, got %d", len(calls))
	}
	firstStart, firstEnd := beerdomain.BusinessDayBounds(adminBeerDate(t, "2026-12-01"))
	if !calls[0].from.Equal(firstStart) || !calls[0].till.Equal(firstEnd) || !calls[0].onlyPaid {
		t.Fatalf("unexpected first turnover call: %+v", calls[0])
	}
	clients, articles, _ := fixture.pos.counts()
	if clients != 1 || articles != 1 {
		t.Fatalf("expected catalogs to be synced, got clients=%d articles=%d", clients, articles)
	}
	state, err := fixture.beer.GetBeerSyncState()
	if err != nil {
		t.Fatalf("GetBeerSyncState: %v", err)
	}
	if state.LastError != "" {
		t.Fatalf("expected LastError to be cleared, got %q", state.LastError)
	}
	if state.LastAccountsSyncAt == nil || !state.LastAccountsSyncAt.Equal(fixture.now) ||
		state.LastArticlesSyncAt == nil || !state.LastArticlesSyncAt.Equal(fixture.now) {
		t.Fatalf("expected catalogs timestamps updated, got %+v", state)
	}
	if len(fixture.activity.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %+v", fixture.activity.entries)
	}
	if summary := fixture.activity.entries[0].Summary; summary != "BEER-synchronisatie 01-12-2026 t/m 03-12-2026 uitgevoerd" {
		t.Fatalf("unexpected sync activity summary %q", summary)
	}

	showRec := httptest.NewRecorder()
	fixture.handler.Show(showRec, adminBeerActionRequest(http.MethodGet, "/admin/pas", adminBeerActor()))
	if showRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", showRec.Code)
	}
	if strings.Contains(showRec.Body.String(), "Laatste synchronisatiefout:") {
		t.Fatalf("expected LastError card to disappear after successful sync")
	}
}

func TestBeerAdminSyncRangeQueuesWithoutWaitingForPOS(t *testing.T) {
	fixture := newAdminBeerFixture(t, &adminBeerFakePOS{
		clients:  []beerdomain.POSClient{{ID: 100, Number: 501, Name: "Jan", AccountBalance: 10, IsActive: true}},
		articles: []beerdomain.POSArticle{{ID: 5, Name: "Pils"}},
	})
	backgroundStarted := 0
	fixture.handler.runAsync = func(fn func()) { backgroundStarted++ }

	req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync", url.Values{
		"from": {"2026-12-01"},
		"to":   {"2026-12-15"},
	}, adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.Sync(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/admin/pas?job_from=2026-12-01&job_to=2026-12-15&status=sync_queued" {
		t.Fatalf("unexpected redirect %q", location)
	}
	clients, articles, turnover := fixture.pos.counts()
	if clients != 0 || articles != 0 || turnover != 0 {
		t.Fatalf("sync request must not call POS before queued response, got clients=%d articles=%d turnover=%d", clients, articles, turnover)
	}
	if backgroundStarted != 1 {
		t.Fatalf("expected background processing to be scheduled once, got %d", backgroundStarted)
	}
	jobs, err := fixture.beer.GetBeerSyncJobs(50)
	if err != nil || len(jobs) != 15 {
		t.Fatalf("expected 15 queued jobs, got %d, %v", len(jobs), err)
	}
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobPending || job.Attempts != 0 {
			t.Fatalf("expected pending job directly after queueing, got %+v", job)
		}
	}
	state, _ := fixture.beer.GetBeerSyncState()
	if !state.CatalogRefreshPending {
		t.Fatalf("expected catalog refresh to be pending after queueing")
	}

	// The background worker later refreshes catalogs and processes the queue.
	if _, err := fixture.handler.engine.ProcessDue(context.Background(), fixture.now, 25); err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	clients, articles, turnover = fixture.pos.counts()
	if clients != 1 || articles != 1 || turnover != 15 {
		t.Fatalf("expected deferred catalog and day sync, got clients=%d articles=%d turnover=%d", clients, articles, turnover)
	}
	jobs, _ = fixture.beer.GetBeerSyncJobs(50)
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobSucceeded {
			t.Fatalf("expected job to succeed in background, got %+v", job)
		}
	}
	state, _ = fixture.beer.GetBeerSyncState()
	if state.CatalogRefreshPending {
		t.Fatalf("expected catalog refresh pending to be cleared after processing")
	}
}

func TestBeerAdminSyncLockedAndErrorRedirects(t *testing.T) {
	t.Run("locked", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, &adminBeerFakePOS{
			clients: []beerdomain.POSClient{{ID: 100, Number: 501, Name: "Jan"}},
		})
		err := fixture.beer.WithBeerSyncLock(context.Background(), func() error {
			req := adminBeerActionRequest(http.MethodPost, "/admin/pas/sync", adminBeerActor())
			rec := httptest.NewRecorder()
			fixture.handler.Sync(rec, req)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
			}
			if location := rec.Header().Get("Location"); location != "/admin/pas?status=sync_locked" {
				t.Fatalf("unexpected redirect %q", location)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("WithBeerSyncLock: %v", err)
		}
		if len(fixture.activity.entries) != 0 {
			t.Fatalf("did not expect activity for locked sync: %+v", fixture.activity.entries)
		}
		clients, articles, turnover := fixture.pos.counts()
		if clients != 0 || articles != 0 || turnover != 0 {
			t.Fatalf("did not expect POS calls while locked")
		}
		state, _ := fixture.beer.GetBeerSyncState()
		if state.LastAccountsSyncAt != nil || state.LastError != "" {
			t.Fatalf("unexpected state after locked sync: %+v", state)
		}
	})

	t.Run("pos error", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, &adminBeerFakePOS{clientsErr: errors.New("kassa stuk")})
		req := adminBeerActionRequest(http.MethodPost, "/admin/pas/sync", adminBeerActor())
		rec := httptest.NewRecorder()
		fixture.handler.Sync(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("expected 303, got %d", rec.Code)
		}
		if location := rec.Header().Get("Location"); location != "/admin/pas?status=sync_error" {
			t.Fatalf("unexpected redirect %q", location)
		}
		if len(fixture.activity.entries) != 0 {
			t.Fatalf("did not expect activity on sync error: %+v", fixture.activity.entries)
		}
		state, _ := fixture.beer.GetBeerSyncState()
		if state.LastError != "kassa stuk" || state.LastAccountsSyncAt != nil {
			t.Fatalf("unexpected state after sync error: %+v", state)
		}
	})

	t.Run("unconfigured", func(t *testing.T) {
		fixture := newUnconfiguredAdminBeerFixture(t)
		req := adminBeerActionRequest(http.MethodPost, "/admin/pas/sync", adminBeerActor())
		rec := httptest.NewRecorder()
		fixture.handler.Sync(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "POS-koppeling is niet geconfigureerd.") {
			t.Fatalf("expected unconfigured message")
		}
		if len(fixture.activity.entries) != 0 {
			t.Fatalf("did not expect activity for unconfigured sync")
		}
	})

	t.Run("engine without POS", func(t *testing.T) {
		beerStore := beerfake.NewStore()
		engine := beerdomain.NewEngine(beerdomain.EngineParams{Store: beerStore, POS: nil, Logger: adminBeerDiscardLogger()})
		handler := NewBeerHandler(BeerHandlerParams{
			BeerStore:     beerStore,
			Engine:        engine,
			ActivityStore: &stubAdminActivityStore{},
			Now:           adminBeerTestNow,
			Async:         func(fn func()) { fn() },
		})
		rec := httptest.NewRecorder()
		handler.Sync(rec, adminBeerActionRequest(http.MethodPost, "/admin/pas/sync", adminBeerActor()))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 for engine without POS, got %d", rec.Code)
		}
	})
}

func TestBeerAdminSyncRangeValidationAndErrors(t *testing.T) {
	cases := []struct {
		name   string
		values url.Values
		want   string
	}{
		{name: "missing from", values: url.Values{"to": {"2026-12-31"}}, want: "Kies een geldige startdatum."},
		{name: "invalid from", values: url.Values{"from": {"foo"}, "to": {"2026-12-31"}}, want: "Kies een geldige startdatum."},
		{name: "missing to", values: url.Values{"from": {"2026-12-01"}}, want: "Kies een geldige einddatum."},
		{name: "invalid to", values: url.Values{"from": {"2026-12-01"}, "to": {"foo"}}, want: "Kies een geldige einddatum."},
		{name: "reversed", values: url.Values{"from": {"2026-12-31"}, "to": {"2026-12-01"}}, want: "De einddatum mag niet voor de startdatum liggen."},
		{name: "too long", values: url.Values{"from": {"2024-01-01"}, "to": {"2026-01-01"}}, want: "731"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newAdminBeerFixture(t, &adminBeerFakePOS{})
			req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync", tc.values, adminBeerActor())
			rec := httptest.NewRecorder()
			fixture.handler.Sync(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.want) || !strings.Contains(body, `role="alert"`) {
				t.Fatalf("expected validation message %q in body", tc.want)
			}
			clients, articles, turnover := fixture.pos.counts()
			if clients != 0 || articles != 0 || turnover != 0 {
				t.Fatalf("did not expect POS calls on validation error, got clients=%d articles=%d turnover=%d", clients, articles, turnover)
			}
			if len(fixture.beer.Jobs) != 0 || len(fixture.activity.entries) != 0 {
				t.Fatalf("expected no jobs or activity on validation error")
			}
		})
	}

	t.Run("malformed form", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, &adminBeerFakePOS{})
		req := httptest.NewRequest(http.MethodPost, "/admin/pas/sync", strings.NewReader("%zz"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = withAdminGroupUser(req, adminBeerActor())
		rec := httptest.NewRecorder()
		fixture.handler.Sync(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Het formulier kon niet worden gelezen.") {
			t.Fatalf("expected malformed form error, got %d: %s", rec.Code, rec.Body.String())
		}
		clients, articles, turnover := fixture.pos.counts()
		if clients != 0 || articles != 0 || turnover != 0 {
			t.Fatalf("did not expect POS calls for malformed form")
		}
	})

	t.Run("store enqueue error", func(t *testing.T) {
		base := beerfake.NewStore()
		failing := &beerAdminEnqueueErrorStore{BeerStore: base, err: errors.New("wachtrij stuk")}
		pos := &adminBeerFakePOS{}
		engine := beerdomain.NewEngine(beerdomain.EngineParams{Store: failing, POS: pos, Logger: adminBeerDiscardLogger(), CorrectionDays: 7})
		activity := &stubAdminActivityStore{}
		handler := NewBeerHandler(BeerHandlerParams{
			BeerStore:     failing,
			Engine:        engine,
			ActivityStore: activity,
			Now:           adminBeerTestNow,
			Async:         func(fn func()) { fn() },
		})
		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync", url.Values{
			"from": {"2026-12-01"},
			"to":   {"2026-12-01"},
		}, adminBeerActor())
		rec := httptest.NewRecorder()
		handler.Sync(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
		}
		if location := rec.Header().Get("Location"); location != "/admin/pas?status=sync_error" {
			t.Fatalf("unexpected redirect %q", location)
		}
		if len(activity.entries) != 0 {
			t.Fatalf("did not expect activity on enqueue error")
		}
		state, _ := base.GetBeerSyncState()
		if !strings.Contains(state.LastError, "wachtrij stuk") {
			t.Fatalf("expected LastError to record enqueue error, got %q", state.LastError)
		}
	})
}

type beerAdminEnqueueErrorStore struct {
	store.BeerStore
	err error
}

func (s *beerAdminEnqueueErrorStore) EnqueueBeerSyncJob(time.Time, time.Time, bool) error {
	return s.err
}

func (s *beerAdminEnqueueErrorStore) QueueBeerSyncDays([]time.Time, time.Time) error {
	return s.err
}

type beerAdminClaimErrorStore struct {
	store.BeerStore
	err error
}

func (s *beerAdminClaimErrorStore) ClaimNextBeerSyncJob(time.Time) (*store.BeerSyncJob, error) {
	return nil, s.err
}

func TestBeerAdminSyncDayEnqueuesLogsAndProcesses(t *testing.T) {
	fixture := newAdminBeerFixture(t, &adminBeerFakePOS{})
	req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", url.Values{
		"day": {"2026-12-20"},
	}, adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.SyncDay(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/admin/pas?job_from=2026-12-20&job_to=2026-12-20&status=day_queued" {
		t.Fatalf("unexpected redirect %q", location)
	}
	jobs, err := fixture.beer.GetBeerSyncJobs(10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d, %v", len(jobs), err)
	}
	if jobs[0].BusinessDate.Format("2006-01-02") != "2026-12-20" || jobs[0].Status != store.BeerSyncJobSucceeded || jobs[0].Attempts != 1 {
		t.Fatalf("unexpected job after SyncDay: %+v", jobs[0])
	}
	calls := fixture.pos.calls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 turnover call, got %d", len(calls))
	}
	wantStart, wantEnd := beerdomain.BusinessDayBounds(adminBeerDate(t, "2026-12-20"))
	if !calls[0].from.Equal(wantStart) || !calls[0].till.Equal(wantEnd) || !calls[0].onlyPaid {
		t.Fatalf("unexpected turnover call: %+v", calls[0])
	}
	if len(fixture.activity.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %+v", fixture.activity.entries)
	}
	entry := fixture.activity.entries[0]
	if entry.EntityType != "beer" || entry.Action != "resync_day" || entry.Summary != "Kassadag 20-12-2026 opnieuw in wachtrij gezet" {
		t.Fatalf("unexpected SyncDay activity entry: %+v", entry)
	}
}

func TestBeerAdminSyncDayForceRequeuesExistingJob(t *testing.T) {
	fixture := newAdminBeerFixture(t, &adminBeerFakePOS{})
	day := adminBeerDate(t, "2026-12-20")
	if err := fixture.beer.EnqueueBeerSyncJob(day, fixture.now, false); err != nil {
		t.Fatalf("EnqueueBeerSyncJob: %v", err)
	}
	claimed, err := fixture.beer.ClaimNextBeerSyncJob(fixture.now)
	if err != nil || claimed == nil {
		t.Fatalf("ClaimNextBeerSyncJob: %+v, %v", claimed, err)
	}
	if err := fixture.beer.FailBeerSyncJob(claimed.ID, "oude fout", fixture.now.Add(time.Hour), fixture.now); err != nil {
		t.Fatalf("FailBeerSyncJob: %v", err)
	}

	req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", url.Values{"day": {"2026-12-20"}}, adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.SyncDay(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	jobs, _ := fixture.beer.GetBeerSyncJobs(10)
	if len(jobs) != 1 {
		t.Fatalf("expected single job, got %+v", jobs)
	}
	job := jobs[0]
	if job.ID != claimed.ID || job.Status != store.BeerSyncJobSucceeded || job.Attempts != 1 || job.LastError != "" {
		t.Fatalf("expected forced requeue and successful retry, got %+v", job)
	}
	if calls := fixture.pos.calls(); len(calls) != 1 {
		t.Fatalf("expected job to be processed once, got %d calls", len(calls))
	}
}

func TestBeerAdminSyncDayValidationAndErrors(t *testing.T) {
	t.Run("unconfigured", func(t *testing.T) {
		fixture := newUnconfiguredAdminBeerFixture(t)
		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", url.Values{"day": {"2026-12-20"}}, adminBeerActor())
		rec := httptest.NewRecorder()
		fixture.handler.SyncDay(rec, req)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "POS-koppeling is niet geconfigureerd.") {
			t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	for _, tc := range []struct {
		name   string
		values url.Values
		want   string
	}{
		{name: "missing day", values: url.Values{}, want: "Kies een geldige kassadag."},
		{name: "invalid day", values: url.Values{"day": {"foo"}}, want: "Kies een geldige kassadag."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newAdminBeerFixture(t, nil)
			req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", tc.values, adminBeerActor())
			rec := httptest.NewRecorder()
			fixture.handler.SyncDay(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("expected 400 with %q, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
			if len(fixture.beer.Jobs) != 0 || len(fixture.activity.entries) != 0 {
				t.Fatalf("expected no jobs or activity on validation error")
			}
		})
	}

	t.Run("malformed form", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, nil)
		req := httptest.NewRequest(http.MethodPost, "/admin/pas/sync-day", strings.NewReader("%zz"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = withAdminGroupUser(req, adminBeerActor())
		rec := httptest.NewRecorder()
		fixture.handler.SyncDay(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Het formulier kon niet worden gelezen.") {
			t.Fatalf("expected malformed form error, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("enqueue error", func(t *testing.T) {
		base := beerfake.NewStore()
		failing := &beerAdminEnqueueErrorStore{BeerStore: base, err: errors.New("wachtrij stuk")}
		engine := beerdomain.NewEngine(beerdomain.EngineParams{Store: failing, POS: &adminBeerFakePOS{}, Logger: adminBeerDiscardLogger()})
		activity := &stubAdminActivityStore{}
		handler := NewBeerHandler(BeerHandlerParams{
			BeerStore:     failing,
			Engine:        engine,
			ActivityStore: activity,
			Now:           adminBeerTestNow,
			Async:         func(fn func()) { fn() },
		})
		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", url.Values{"day": {"2026-12-20"}}, adminBeerActor())
		rec := httptest.NewRecorder()
		handler.SyncDay(rec, req)
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "wachtrij stuk") {
			t.Fatalf("expected 500 with enqueue error, got %d: %s", rec.Code, rec.Body.String())
		}
		if len(activity.entries) != 0 {
			t.Fatalf("did not expect activity on enqueue error")
		}
	})
}

func TestBeerAdminTriggerProcessingIgnoresLockedAndContinuesOnErrors(t *testing.T) {
	t.Run("sync-day while sync lock is held", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, &adminBeerFakePOS{})
		err := fixture.beer.WithBeerSyncLock(context.Background(), func() error {
			req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", url.Values{
				"day": {"2026-12-20"},
			}, adminBeerActor())
			rec := httptest.NewRecorder()
			fixture.handler.SyncDay(rec, req)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
			}
			if location := rec.Header().Get("Location"); location != "/admin/pas?job_from=2026-12-20&job_to=2026-12-20&status=day_queued" {
				t.Fatalf("unexpected redirect %q", location)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("WithBeerSyncLock: %v", err)
		}
		jobs, _ := fixture.beer.GetBeerSyncJobs(10)
		if len(jobs) != 1 {
			t.Fatalf("expected 1 queued job, got %+v", jobs)
		}
		if jobs[0].Status != store.BeerSyncJobPending {
			t.Fatalf("expected job to stay pending while lock was held, got %+v", jobs[0])
		}
		if len(fixture.activity.entries) != 1 {
			t.Fatalf("expected day activity despite locked processing")
		}
	})

	t.Run("claim error does not block redirect", func(t *testing.T) {
		base := beerfake.NewStore()
		failing := &beerAdminClaimErrorStore{BeerStore: base, err: errors.New("claim kapot")}
		engine := beerdomain.NewEngine(beerdomain.EngineParams{Store: failing, POS: &adminBeerFakePOS{}, Logger: adminBeerDiscardLogger()})
		activity := &stubAdminActivityStore{}
		handler := NewBeerHandler(BeerHandlerParams{
			BeerStore:     failing,
			Engine:        engine,
			ActivityStore: activity,
			Now:           adminBeerTestNow,
			Async:         func(fn func()) { fn() },
		})
		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/sync-day", url.Values{"day": {"2026-12-20"}}, adminBeerActor())
		rec := httptest.NewRecorder()
		handler.SyncDay(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("expected 303 despite processing error, got %d: %s", rec.Code, rec.Body.String())
		}
		if location := rec.Header().Get("Location"); location != "/admin/pas?job_from=2026-12-20&job_to=2026-12-20&status=day_queued" {
			t.Fatalf("unexpected redirect %q", location)
		}
		if len(activity.entries) != 1 {
			t.Fatalf("expected activity to be logged")
		}
		if len(base.Jobs) != 1 || base.Jobs[0].Status != store.BeerSyncJobPending {
			t.Fatalf("expected queued job to remain pending after claim error, got %+v", base.Jobs)
		}
	})
}

type beerPickerConflictGroupStore struct {
	*stubAdminGroupStore
}

func (s *beerPickerConflictGroupStore) SaveGroup(*store.Group, uint) error {
	return store.ErrDebtorNumberInUse
}

func beerPickerRequest(method, target string, accountID string) *http.Request {
	req := adminBeerActionRequest(method, target, adminBeerActor())
	return withChiParams(req, map[string]string{"accountId": accountID})
}

func seedBeerPickerGroups(fixture *adminBeerFixture) {
	fixture.groups.groups = []store.Group{
		{ID: 1, Name: "Feestcommissie", GroupType: "overkoepelend"},
		{ID: 5, Name: "Activiteitencommissie", Prefix: "Com", GroupType: "commissie", DebtorNumber: adminBeerUintPtr(601)},
		{ID: 6, Name: "Kampkookploeg", Prefix: "WG", GroupType: "werkgroep", Hidden: true},
		{ID: 7, Name: "Persoonlijke BEER Jan", Prefix: "Extra", GroupType: "extra", Hidden: true},
	}
	fixture.groups.parents = []store.ParentGroup{{ParentID: 1, ChildID: 6}}
}

func TestBeerAdminAccountTableShowsGroupPickerLinkInsteadOfLastSeen(t *testing.T) {
	fixture := newAdminBeerFixture(t, nil)
	seedAdminBeerAccounts(t, fixture.beer)
	req := adminBeerActionRequest(http.MethodGet, "/admin/pas", adminBeerActor())
	rec := httptest.NewRecorder()
	fixture.handler.Show(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Groep koppelen",
		"Koppel groep",
		`hx-get="/admin/pas/accounts/1/groep"`,
		`hx-get="/admin/pas/accounts/2/groep"`,
		`hx-target="#beer-group-picker"`,
		"Geen debiteurnummer",
		`id="beer-group-picker"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin BEER account table", want)
		}
	}
	if strings.Contains(body, "Laatst gezien") {
		t.Fatalf("did not expect Laatst gezien column after replacing it with group picker action")
	}
	if strings.Contains(body, `hx-get="/admin/pas/accounts/3/groep"`) {
		t.Fatalf("did not expect picker action for account without debtor number")
	}
}

func TestBeerAdminGroupPickerPopupAndSearch(t *testing.T) {
	fixture := newAdminBeerFixture(t, nil)
	seedAdminBeerAccounts(t, fixture.beer)
	seedBeerPickerGroups(fixture)

	rec := httptest.NewRecorder()
	fixture.handler.GroupPicker(rec, beerPickerRequest(http.MethodGet, "/admin/pas/accounts/1/groep", "1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Debiteurnummer toewijzen",
		"Jan Jansen",
		"501",
		"Groep zoeken",
		`hx-get="/admin/pas/accounts/1/groep/zoeken"`,
		`hx-trigger="input changed delay:300ms, search"`,
		`hx-target="#beer-group-results"`,
		"Activiteitencommissie",
		"Kampkookploeg",
		"Persoonlijke BEER Jan",
		"Commissies",
		"Werkgroepen · verborgen",
		"Extra groepen · verborgen",
		"Debiteurnummer 601",
		"Nog geen debiteurnummer",
		`hx-post="/admin/pas/accounts/1/groep"`,
		`hx-vals="{&#34;group_id&#34;:5}"`,
		"4 groepen gevonden",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in group picker popup, got %s", want, body)
		}
	}

	currentRec := httptest.NewRecorder()
	fixture.handler.GroupPicker(currentRec, beerPickerRequest(http.MethodGet, "/admin/pas/accounts/2/groep", "2"))
	if currentRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", currentRec.Code)
	}
	if !strings.Contains(currentRec.Body.String(), "Debiteurnummer 601 (huidige koppeling)") {
		t.Fatalf("expected current debtor mapping hint in picker, got %s", currentRec.Body.String())
	}

	searchCases := []struct {
		name    string
		query   string
		want    []string
		notWant []string
	}{
		{
			name:    "search by group name",
			query:   "kamp",
			want:    []string{"Kampkookploeg", "1 groep gevonden", `hx-post="/admin/pas/accounts/1/groep"`},
			notWant: []string{"Activiteitencommissie", "Persoonlijke BEER Jan"},
		},
		{
			name:  "search hidden extra group",
			query: "persoonlijke",
			want:  []string{"Persoonlijke BEER Jan", "Extra groepen · verborgen"},
		},
		{
			name:  "no results",
			query: "bestaatniet",
			want:  []string{"Geen groepen gevonden voor deze zoekopdracht."},
		},
	}
	for _, tc := range searchCases {
		t.Run(tc.name, func(t *testing.T) {
			target := "/admin/pas/accounts/1/groep/zoeken?q=" + url.QueryEscape(tc.query)
			searchRec := httptest.NewRecorder()
			fixture.handler.SearchGroups(searchRec, beerPickerRequest(http.MethodGet, target, "1"))
			if searchRec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", searchRec.Code, searchRec.Body.String())
			}
			searchBody := searchRec.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(searchBody, want) {
					t.Fatalf("expected %q in search results, got %s", want, searchBody)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(searchBody, notWant) {
					t.Fatalf("did not expect %q in search results", notWant)
				}
			}
		})
	}
}

func TestBeerAdminAssignGroupDebtorNumber(t *testing.T) {
	t.Run("success preserves group fields and parent", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, nil)
		seedAdminBeerAccounts(t, fixture.beer)
		seedBeerPickerGroups(fixture)

		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/accounts/1/groep", url.Values{"group_id": {"6"}}, adminBeerActor())
		req = withChiParams(req, map[string]string{"accountId": "1"})
		rec := httptest.NewRecorder()
		fixture.handler.AssignGroup(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("HX-Refresh") != "true" {
			t.Fatalf("expected HX-Refresh header, got %q", rec.Header().Get("HX-Refresh"))
		}
		if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Debiteurnummer 501 gekoppeld") {
			t.Fatalf("expected popup trigger, got %q", trigger)
		}
		if len(fixture.groups.saved) != 1 {
			t.Fatalf("expected 1 saved group, got %+v", fixture.groups.saved)
		}
		saved := fixture.groups.saved[0]
		if saved.Group.ID != 6 || saved.ParentID != 1 {
			t.Fatalf("expected group 6 with parent 1, got %+v", saved)
		}
		if saved.Group.Name != "Kampkookploeg" || saved.Group.Prefix != "WG" || saved.Group.GroupType != "werkgroep" || !saved.Group.Hidden {
			t.Fatalf("expected group fields to be preserved, got %+v", saved.Group)
		}
		if saved.Group.DebtorNumber == nil || *saved.Group.DebtorNumber != 501 {
			t.Fatalf("expected debtor number 501 assigned, got %+v", saved.Group.DebtorNumber)
		}
		if len(fixture.activity.entries) != 1 {
			t.Fatalf("expected 1 activity entry, got %+v", fixture.activity.entries)
		}
		entry := fixture.activity.entries[0]
		if entry.EntityType != "group" || entry.Action != "debtor_linked" || entry.EntityID != 6 || !strings.Contains(entry.Summary, "Kampkookploeg") || !strings.Contains(entry.Summary, "501") {
			t.Fatalf("unexpected activity entry: %+v", entry)
		}
	})

	t.Run("already linked is a no-op", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, nil)
		seedAdminBeerAccounts(t, fixture.beer)
		seedBeerPickerGroups(fixture)

		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/accounts/2/groep", url.Values{"group_id": {"5"}}, adminBeerActor())
		req = withChiParams(req, map[string]string{"accountId": "2"})
		rec := httptest.NewRecorder()
		fixture.handler.AssignGroup(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("HX-Refresh") != "true" {
			t.Fatalf("expected HX-Refresh header")
		}
		if trigger := rec.Header().Get("HX-Trigger"); !strings.Contains(trigger, "Geen wijzigingen") {
			t.Fatalf("expected no-change popup, got %q", trigger)
		}
		if len(fixture.groups.saved) != 0 || len(fixture.activity.entries) != 0 {
			t.Fatalf("expected no save or activity for unchanged mapping")
		}
	})

	t.Run("debtor number conflict shows popup error", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, nil)
		seedAdminBeerAccounts(t, fixture.beer)
		seedBeerPickerGroups(fixture)
		fixture.handler.groupStore = &beerPickerConflictGroupStore{stubAdminGroupStore: fixture.groups}

		req := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/accounts/1/groep", url.Values{"group_id": {"6"}}, adminBeerActor())
		req = withChiParams(req, map[string]string{"accountId": "1"})
		rec := httptest.NewRecorder()
		fixture.handler.AssignGroup(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{"Debiteurnummer toewijzen", "Dit debiteurnummer is al in gebruik bij een ander lid of een andere groep.", `id="beer-group-picker-search"`} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in conflict popup, got %s", want, body)
			}
		}
		if rec.Header().Get("HX-Refresh") != "" || strings.Contains(rec.Header().Get("HX-Trigger"), "gekoppeld") {
			t.Fatalf("did not expect refresh or success popup on conflict")
		}
		if len(fixture.activity.entries) != 0 {
			t.Fatalf("did not expect activity on conflict")
		}
	})

	t.Run("validation and missing records", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, nil)
		seedAdminBeerAccounts(t, fixture.beer)
		seedBeerPickerGroups(fixture)

		nilDebtorRec := httptest.NewRecorder()
		fixture.handler.GroupPicker(nilDebtorRec, beerPickerRequest(http.MethodGet, "/admin/pas/accounts/3/groep", "3"))
		if nilDebtorRec.Code != http.StatusBadRequest || !strings.Contains(nilDebtorRec.Body.String(), "Dit kassa-account heeft geen debiteurnummer.") {
			t.Fatalf("expected 400 for account without debtor number, got %d: %s", nilDebtorRec.Code, nilDebtorRec.Body.String())
		}

		missingAccountRec := httptest.NewRecorder()
		fixture.handler.GroupPicker(missingAccountRec, beerPickerRequest(http.MethodGet, "/admin/pas/accounts/999/groep", "999"))
		if missingAccountRec.Code != http.StatusNotFound || !strings.Contains(missingAccountRec.Body.String(), "Kassa-account niet gevonden") {
			t.Fatalf("expected 404 for missing account, got %d: %s", missingAccountRec.Code, missingAccountRec.Body.String())
		}

		badIDReq := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/accounts/1/groep", url.Values{"group_id": {"abc"}}, adminBeerActor())
		badIDReq = withChiParams(badIDReq, map[string]string{"accountId": "1"})
		badIDRec := httptest.NewRecorder()
		fixture.handler.AssignGroup(badIDRec, badIDReq)
		if badIDRec.Code != http.StatusBadRequest || !strings.Contains(badIDRec.Body.String(), "Kies een geldige groep.") {
			t.Fatalf("expected invalid group error, got %d: %s", badIDRec.Code, badIDRec.Body.String())
		}

		missingGroupReq := adminBeerFormRequest(t, http.MethodPost, "/admin/pas/accounts/1/groep", url.Values{"group_id": {"999"}}, adminBeerActor())
		missingGroupReq = withChiParams(missingGroupReq, map[string]string{"accountId": "1"})
		missingGroupRec := httptest.NewRecorder()
		fixture.handler.AssignGroup(missingGroupRec, missingGroupReq)
		if missingGroupRec.Code != http.StatusNotFound || !strings.Contains(missingGroupRec.Body.String(), "Groep niet gevonden.") {
			t.Fatalf("expected missing group error, got %d: %s", missingGroupRec.Code, missingGroupRec.Body.String())
		}
		if len(fixture.groups.saved) != 0 || len(fixture.activity.entries) != 0 {
			t.Fatalf("did not expect saves or activity for invalid assignments")
		}
	})

	t.Run("group store error returns 500", func(t *testing.T) {
		fixture := newAdminBeerFixture(t, nil)
		seedAdminBeerAccounts(t, fixture.beer)
		fixture.groups.groups = []store.Group{{ID: 5, Name: "Groep", GroupType: "commissie"}}
		base := fixture.groups
		fixture.handler.groupStore = &beerPickerAllGroupsErrorStore{stubAdminGroupStore: base}
		rec := httptest.NewRecorder()
		fixture.handler.GroupPicker(rec, beerPickerRequest(http.MethodGet, "/admin/pas/accounts/1/groep", "1"))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Error getting groups") {
			t.Fatalf("expected 500 for group load error, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

type beerPickerAllGroupsErrorStore struct {
	*stubAdminGroupStore
}

func (s *beerPickerAllGroupsErrorStore) GetAllGroups() (*[]store.Group, error) {
	return nil, errors.New("groepen stuk")
}
