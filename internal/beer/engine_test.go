package beer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"sjb_site/internal/store"
	"sjb_site/internal/testutil/beerfake"
)

type turnoverCall struct {
	from     time.Time
	till     time.Time
	onlyPaid bool
}

type fakePOS struct {
	mu sync.Mutex

	clients    []POSClient
	articles   []POSArticle
	linesByDay map[string][]POSTurnoverLine

	clientsErr  error
	articlesErr error
	turnoverErr error

	clientCalls   int
	articleCalls  int
	turnoverCalls []turnoverCall
}

func (f *fakePOS) GetClients(ctx context.Context) ([]POSClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clientCalls++
	if f.clientsErr != nil {
		return nil, f.clientsErr
	}
	return append([]POSClient(nil), f.clients...), nil
}

func (f *fakePOS) GetArticles(ctx context.Context) ([]POSArticle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.articleCalls++
	if f.articlesErr != nil {
		return nil, f.articlesErr
	}
	return append([]POSArticle(nil), f.articles...), nil
}

func (f *fakePOS) GetTurnoverLines(ctx context.Context, from time.Time, till time.Time, onlyPaid bool) ([]POSTurnoverLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.turnoverCalls = append(f.turnoverCalls, turnoverCall{from: from, till: till, onlyPaid: onlyPaid})
	if f.turnoverErr != nil {
		return nil, f.turnoverErr
	}
	day := from.In(Amsterdam()).Format(dateLayout)
	return append([]POSTurnoverLine(nil), f.linesByDay[day]...), nil
}

func (f *fakePOS) calls() (clients, articles int, turnover []turnoverCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clientCalls, f.articleCalls, append([]turnoverCall(nil), f.turnoverCalls...)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestEngine(beerStore store.BeerStore, pos POS, syncTime string, correctionDays int) *Engine {
	return NewEngine(EngineParams{
		Store:          beerStore,
		POS:            pos,
		Logger:         discardLogger(),
		SyncTime:       syncTime,
		CorrectionDays: correctionDays,
	})
}

func mustAmsterdam(t *testing.T, year int, month time.Month, day, hour, minute int) time.Time {
	t.Helper()
	return time.Date(year, month, day, hour, minute, 0, 0, Amsterdam())
}

func findAccountByPosID(t *testing.T, beerStore *beerfake.Store, posID int64) store.BeerAccount {
	t.Helper()
	accounts, err := beerStore.GetAllBeerAccounts()
	if err != nil {
		t.Fatalf("GetAllBeerAccounts: %v", err)
	}
	for _, account := range accounts {
		if account.PosClientID == posID {
			return account
		}
	}
	t.Fatalf("account with POS id %d not found in %+v", posID, accounts)
	return store.BeerAccount{}
}

func jobCounts(jobs []store.BeerSyncJob) map[string]int {
	counts := map[string]int{}
	for _, job := range jobs {
		counts[job.Status]++
	}
	return counts
}

func TestSyncNowSyncsSetupRequeuesCorrectionWindowAndProcesses(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 30)
	pos := &fakePOS{
		clients: []POSClient{
			{ID: 100, Number: 501, Name: "Jan Jansen", AccountBalance: 12.34, IsActive: true},
			{ID: 200, Number: 601, Name: "Huis", AccountBalance: -4.50, IsSharedAccount: true, IsActive: true},
			{ID: 300, Number: 0, Name: "Zonder nummer", AccountBalance: 1.00, IsActive: false},
		},
		articles: []POSArticle{{ID: 10, Name: "Pils"}, {ID: 11, Name: "Cola"}},
		linesByDay: map[string][]POSTurnoverLine{
			"2026-12-20": {
				{TransactionID: 9001, OrderID: 8001, ItemID: 7001, ClientID: 100, ArticleID: 10, Quantity: 2, SinglePrice: 2.50, Price: 5.00, OrderedAt: time.Date(2026, 12, 20, 21, 0, 0, 0, Amsterdam())},
				{TransactionID: 9002, OrderID: 8002, ItemID: 7002, ClientID: 200, ArticleID: 11, Quantity: 1, SinglePrice: 2.00, Price: 2.00, OrderedAt: time.Date(2026, 12, 20, 22, 0, 0, 0, Amsterdam())},
			},
			"2026-12-19": {
				{TransactionID: 9003, OrderID: 8003, ItemID: 7003, ClientID: 100, ArticleID: 10, Quantity: 1, SinglePrice: 2.50, Price: 2.50, OrderedAt: time.Date(2026, 12, 19, 20, 0, 0, 0, Amsterdam())},
			},
		},
	}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if err := engine.SyncNow(context.Background(), now); err != nil {
		t.Fatalf("SyncNow: %v", err)
	}

	clientCalls, articleCalls, turnoverCalls := pos.calls()
	if clientCalls != 1 || articleCalls != 1 {
		t.Fatalf("expected one clients and one articles call, got %d and %d", clientCalls, articleCalls)
	}
	expectedDays := []string{"2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18", "2026-12-19", "2026-12-20"}
	if len(turnoverCalls) != len(expectedDays) {
		t.Fatalf("expected %d turnover calls, got %d", len(expectedDays), len(turnoverCalls))
	}
	for i, call := range turnoverCalls {
		if !call.onlyPaid {
			t.Fatalf("turnover call %d did not request OnlyPaid", i)
		}
		wantStart, wantEnd := BusinessDayBounds(mustDate(t, expectedDays[i]))
		if !call.from.Equal(wantStart) || !call.till.Equal(wantEnd) {
			t.Fatalf("turnover call %d bounds = [%v, %v), want [%v, %v)", i, call.from, call.till, wantStart, wantEnd)
		}
	}

	accounts, err := beerStore.GetAllBeerAccounts()
	if err != nil {
		t.Fatalf("GetAllBeerAccounts: %v", err)
	}
	if len(accounts) != 3 {
		t.Fatalf("expected 3 accounts, got %d: %+v", len(accounts), accounts)
	}
	jan := findAccountByPosID(t, beerStore, 100)
	if jan.DebtorNumber == nil || *jan.DebtorNumber != 501 || jan.Name != "Jan Jansen" || jan.BalanceCents != 1234 || jan.IsShared || jan.IsBeer || !jan.IsActive {
		t.Fatalf("unexpected personal account: %+v", jan)
	}
	if !jan.LastSeenAt.Equal(now) {
		t.Fatalf("expected LastSeenAt %v, got %v", now, jan.LastSeenAt)
	}
	huis := findAccountByPosID(t, beerStore, 200)
	if huis.DebtorNumber == nil || *huis.DebtorNumber != 601 || huis.Name != "Huis" || huis.BalanceCents != -450 || !huis.IsShared || !huis.IsBeer || !huis.IsActive {
		t.Fatalf("unexpected shared account: %+v", huis)
	}
	zonderNummer := findAccountByPosID(t, beerStore, 300)
	if zonderNummer.DebtorNumber != nil || zonderNummer.BalanceCents != 100 || zonderNummer.IsActive {
		t.Fatalf("unexpected account without debtor number: %+v", zonderNummer)
	}

	articles, err := beerStore.GetBeerArticles()
	if err != nil {
		t.Fatalf("GetBeerArticles: %v", err)
	}
	if len(articles) != 2 || articles[0].PosArticleID != 10 || articles[0].Name != "Pils" || articles[1].PosArticleID != 11 || articles[1].Name != "Cola" {
		t.Fatalf("unexpected articles: %+v", articles)
	}

	jobs, err := beerStore.GetBeerSyncJobs(50)
	if err != nil {
		t.Fatalf("GetBeerSyncJobs: %v", err)
	}
	if len(jobs) != 7 {
		t.Fatalf("expected 7 correction-window jobs, got %d", len(jobs))
	}
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobSucceeded || job.Attempts != 1 {
			t.Fatalf("expected job to succeed on first attempt, got %+v", job)
		}
	}
	seenDays := map[string]bool{}
	for _, job := range jobs {
		seenDays[job.BusinessDate.Format(dateLayout)] = true
	}
	for _, day := range expectedDays {
		if !seenDays[day] {
			t.Fatalf("expected job for %s in %+v", day, seenDays)
		}
	}

	if len(beerStore.Transactions) != 3 {
		t.Fatalf("expected 3 transactions, got %d: %+v", len(beerStore.Transactions), beerStore.Transactions)
	}
	txByItem := map[int64]store.BeerTransaction{}
	for _, tx := range beerStore.Transactions {
		txByItem[tx.PosItemID] = tx
	}
	first := txByItem[7001]
	if first.AccountID != jan.ID || first.ArticleID != 10 || first.ArticleName != "Pils" || first.Quantity != 2 || first.SinglePriceCents != 250 || first.AmountCents != 500 || first.BusinessDate.Format(dateLayout) != "2026-12-20" {
		t.Fatalf("unexpected first transaction: %+v", first)
	}
	if first.PosTransactionID != 9001 || first.PosOrderID != 8001 {
		t.Fatalf("expected POS ids to be stored, got %+v", first)
	}
	second := txByItem[7002]
	if second.AccountID != huis.ID || second.ArticleName != "Cola" || second.AmountCents != 200 || second.BusinessDate.Format(dateLayout) != "2026-12-20" {
		t.Fatalf("unexpected second transaction: %+v", second)
	}
	third := txByItem[7003]
	if third.AccountID != jan.ID || third.AmountCents != 250 || third.BusinessDate.Format(dateLayout) != "2026-12-19" {
		t.Fatalf("unexpected third transaction: %+v", third)
	}

	state, err := beerStore.GetBeerSyncState()
	if err != nil {
		t.Fatalf("GetBeerSyncState: %v", err)
	}
	if state.LastAccountsSyncAt == nil || !state.LastAccountsSyncAt.Equal(now) {
		t.Fatalf("unexpected LastAccountsSyncAt: %v", state.LastAccountsSyncAt)
	}
	if state.LastArticlesSyncAt == nil || !state.LastArticlesSyncAt.Equal(now) {
		t.Fatalf("unexpected LastArticlesSyncAt: %v", state.LastArticlesSyncAt)
	}
	if state.LastDailySyncAt == nil || !state.LastDailySyncAt.Equal(now) {
		t.Fatalf("unexpected LastDailySyncAt: %v", state.LastDailySyncAt)
	}
	if state.LastScheduledDate != "" {
		t.Fatalf("manual SyncNow must not mark the scheduled date, got %q", state.LastScheduledDate)
	}
	if state.LastError != "" {
		t.Fatalf("expected no error in state, got %q", state.LastError)
	}
}

func mustDate(t *testing.T, raw string) time.Time {
	t.Helper()
	day, err := ParseDate(raw)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", raw, err)
	}
	return day
}

func TestSyncQueueRangeSyncsCatalogsAndOnlySelectedDays(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 30)
	pos := &fakePOS{
		clients:  []POSClient{{ID: 100, Number: 501, Name: "Jan", AccountBalance: 1, IsActive: true}},
		articles: []POSArticle{{ID: 5, Name: "Bier"}},
		linesByDay: map[string][]POSTurnoverLine{
			"2026-11-01": {{
				TransactionID: 1, OrderID: 1, ItemID: 1, ClientID: 100, ArticleID: 5,
				Quantity: 1, SinglePrice: 2, Price: 2,
				OrderedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, Amsterdam()),
			}},
		},
	}
	beerStore := beerfake.NewStore()
	if err := beerStore.SaveBeerSyncState(&store.BeerSyncState{LastError: "oude fout"}); err != nil {
		t.Fatalf("SaveBeerSyncState: %v", err)
	}
	engine := newTestEngine(beerStore, pos, "10:15", 7)
	if err := engine.QueueRange(context.Background(), mustDate(t, "2026-11-01"), mustDate(t, "2026-11-02"), now); err != nil {
		t.Fatalf("QueueRange: %v", err)
	}
	clients, articles, turnover := pos.calls()
	if clients != 0 || articles != 0 || len(turnover) != 0 {
		t.Fatalf("QueueRange must not call POS synchronously, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
	}
	queuedJobs, err := beerStore.GetBeerSyncJobs(20)
	if err != nil || len(queuedJobs) != 2 {
		t.Fatalf("expected 2 queued jobs, got %d, %v", len(queuedJobs), err)
	}
	for _, job := range queuedJobs {
		if job.Status != store.BeerSyncJobPending || job.Attempts != 0 {
			t.Fatalf("expected queued pending job, got %+v", job)
		}
	}
	queuedState, _ := beerStore.GetBeerSyncState()
	if !queuedState.CatalogRefreshPending {
		t.Fatalf("expected CatalogRefreshPending after QueueRange, got %+v", queuedState)
	}
	if processed, err := engine.ProcessDue(context.Background(), now, 25); err != nil || processed != 2 {
		t.Fatalf("ProcessDue = %d, %v; want 2, nil", processed, err)
	}

	clients, articles, turnover = pos.calls()
	if clients != 1 || articles != 1 || len(turnover) != 2 {
		t.Fatalf("unexpected POS calls: clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
	}
	jobs, err := beerStore.GetBeerSyncJobs(20)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("expected only 2 selected-day jobs, got %d, %v", len(jobs), err)
	}
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobSucceeded {
			t.Fatalf("expected succeeded job, got %+v", job)
		}
	}
	state, _ := beerStore.GetBeerSyncState()
	if state.LastError != "" {
		t.Fatalf("expected LastError cleared, got %q", state.LastError)
	}
	if state.CatalogRefreshPending {
		t.Fatalf("expected CatalogRefreshPending to be cleared, got %+v", state)
	}
	if state.LastAccountsSyncAt == nil || !state.LastAccountsSyncAt.Equal(now) ||
		state.LastArticlesSyncAt == nil || !state.LastArticlesSyncAt.Equal(now) {
		t.Fatalf("expected catalog timestamps updated, got %+v", state)
	}
	if state.LastDailySyncAt != nil {
		t.Fatalf("manual range sync should not mark daily sync, got %+v", state.LastDailySyncAt)
	}

	account := findAccountByPosID(t, beerStore, 100)
	txs, count, total, err := beerStore.GetBeerTransactions(account.ID, mustDate(t, "2026-11-01"), mustDate(t, "2026-11-01"), 0, 0)
	if err != nil || count != 1 || total != 200 || len(txs) != 1 {
		t.Fatalf("expected selected-day transaction, got count=%d total=%d txs=%+v err=%v", count, total, txs, err)
	}
}

func TestQueueRangeWorksWhileSyncLockIsHeld(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 30)
	day := mustDate(t, "2026-12-05")
	pos := &fakePOS{
		clients:  []POSClient{{ID: 100, Number: 501, Name: "Jan", AccountBalance: 1, IsActive: true}},
		articles: []POSArticle{{ID: 5, Name: "Bier"}},
		linesByDay: map[string][]POSTurnoverLine{
			"2026-12-05": {{
				TransactionID: 1, OrderID: 1, ItemID: 1, ClientID: 100, ArticleID: 5,
				Quantity: 1, SinglePrice: 2, Price: 2,
				OrderedAt: time.Date(2026, 12, 5, 12, 0, 0, 0, Amsterdam()),
			}},
		},
	}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	err := beerStore.WithBeerSyncLock(context.Background(), func() error {
		if err := engine.QueueRange(context.Background(), day, day, now); err != nil {
			t.Fatalf("QueueRange while locked: %v", err)
		}
		if clients, articles, turnover := pos.calls(); clients != 0 || articles != 0 || len(turnover) != 0 {
			t.Fatalf("expected no POS calls while queueing under lock")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithBeerSyncLock: %v", err)
	}
	jobs, _ := beerStore.GetBeerSyncJobs(10)
	if len(jobs) != 1 || jobs[0].Status != store.BeerSyncJobPending {
		t.Fatalf("expected pending job after locked queue, got %+v", jobs)
	}
	if _, err := engine.ProcessDue(context.Background(), now, 10); err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	clients, articles, turnover := pos.calls()
	if clients != 1 || articles != 1 || len(turnover) != 1 {
		t.Fatalf("expected deferred catalog and day sync, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
	}
}

func TestRunDailyMarksScheduledDateAndSwallowsJobErrors(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 20)
	pos := &fakePOS{turnoverErr: errors.New("kassa storing")}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if err := engine.RunDaily(context.Background(), now); err != nil {
		t.Fatalf("RunDaily should log job failures without returning them, got %v", err)
	}

	jobs, err := beerStore.GetBeerSyncJobs(50)
	if err != nil {
		t.Fatalf("GetBeerSyncJobs: %v", err)
	}
	if len(jobs) != 7 {
		t.Fatalf("expected 7 jobs, got %d", len(jobs))
	}
	for _, job := range jobs {
		if job.Status != store.BeerSyncJobFailed || job.Attempts != 1 || job.LastError != "kassa storing" {
			t.Fatalf("unexpected failed job: %+v", job)
		}
		if !job.NextAttemptAt.Equal(now.Add(5 * time.Minute)) {
			t.Fatalf("expected first retry at +5m, got %v", job.NextAttemptAt)
		}
	}
	state, _ := beerStore.GetBeerSyncState()
	if state.LastScheduledDate != "2026-12-21" {
		t.Fatalf("expected LastScheduledDate 2026-12-21, got %q", state.LastScheduledDate)
	}
	if state.LastDailySyncAt == nil || !state.LastDailySyncAt.Equal(now) {
		t.Fatalf("expected LastDailySyncAt %v, got %v", now, state.LastDailySyncAt)
	}
	if state.LastError != "kassa storing" {
		t.Fatalf("expected last error recorded, got %q", state.LastError)
	}
}

func TestProcessDueReplacesDayTransactionsAfterSuccessfulFetch(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	day := mustDate(t, "2026-12-20")
	otherDay := mustDate(t, "2026-12-18")

	debtor := uint(501)
	beerStore := beerfake.NewStore()
	if err := beerStore.UpsertBeerAccounts([]store.BeerAccount{
		{PosClientID: 100, DebtorNumber: &debtor, Name: "Jan", IsActive: true},
	}); err != nil {
		t.Fatalf("UpsertBeerAccounts: %v", err)
	}
	accounts, _ := beerStore.GetAllBeerAccounts()
	account := accounts[0]
	if err := beerStore.ReplaceBeerTransactionsForDay(day, []store.BeerTransaction{
		{AccountID: account.ID, PosTransactionID: 1, PosOrderID: 1, PosItemID: 1, BusinessDate: day, ArticleID: 10, ArticleName: "Oud", Quantity: 1, AmountCents: 999},
	}); err != nil {
		t.Fatalf("seed day transactions: %v", err)
	}
	if err := beerStore.ReplaceBeerTransactionsForDay(otherDay, []store.BeerTransaction{
		{AccountID: account.ID, PosTransactionID: 2, PosOrderID: 2, PosItemID: 2, BusinessDate: otherDay, ArticleID: 10, ArticleName: "Andere dag", Quantity: 1, AmountCents: 111},
	}); err != nil {
		t.Fatalf("seed other day transactions: %v", err)
	}

	pos := &fakePOS{
		linesByDay: map[string][]POSTurnoverLine{
			"2026-12-20": {
				{TransactionID: 50, OrderID: 60, ItemID: 70, ClientID: 100, ArticleID: 10, Quantity: 1, SinglePrice: 3.00, Price: 3.00, OrderedAt: time.Date(2026, 12, 20, 21, 0, 0, 0, Amsterdam())},
			},
		},
	}
	engine := newTestEngine(beerStore, pos, "10:15", 7)
	if err := engine.EnqueueDay(day, now); err != nil {
		t.Fatalf("EnqueueDay: %v", err)
	}
	processed, err := engine.ProcessDue(context.Background(), now, 10)
	if err != nil || processed != 1 {
		t.Fatalf("ProcessDue = %d, %v; want 1, nil", processed, err)
	}

	transactions, count, total, err := beerStore.GetBeerTransactions(account.ID, day, day, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions: %v", err)
	}
	if count != 1 || total != 300 || len(transactions) != 1 {
		t.Fatalf("expected replaced single transaction for day, got count=%d total=%d txs=%+v", count, total, transactions)
	}
	if transactions[0].PosItemID != 70 || transactions[0].ArticleName != "Artikel #10" || transactions[0].AmountCents != 300 {
		t.Fatalf("unexpected replacement transaction: %+v", transactions[0])
	}
	other, otherCount, otherTotal, err := beerStore.GetBeerTransactions(account.ID, otherDay, otherDay, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions other day: %v", err)
	}
	if otherCount != 1 || otherTotal != 111 || len(other) != 1 || other[0].ArticleName != "Andere dag" {
		t.Fatalf("expected other day to remain untouched, got %+v", other)
	}

	// A failed fetch must not wipe existing transactions for the day.
	pos.mu.Lock()
	pos.turnoverErr = errors.New("kassa onbereikbaar")
	pos.mu.Unlock()
	if err := engine.EnqueueDay(day, now); err != nil {
		t.Fatalf("EnqueueDay force requeue: %v", err)
	}
	processed, err = engine.ProcessDue(context.Background(), now, 10)
	if err == nil || !strings.Contains(err.Error(), "kassa onbereikbaar") || processed != 1 {
		t.Fatalf("expected failed processing, got processed=%d err=%v", processed, err)
	}
	transactions, count, total, err = beerStore.GetBeerTransactions(account.ID, day, day, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions after failure: %v", err)
	}
	if count != 1 || total != 300 || len(transactions) != 1 || transactions[0].PosItemID != 70 {
		t.Fatalf("failed fetch must keep previous transactions, got count=%d total=%d txs=%+v", count, total, transactions)
	}
	jobs, _ := beerStore.GetBeerSyncJobs(10)
	if len(jobs) != 1 || jobs[0].Status != store.BeerSyncJobFailed || jobs[0].Attempts != 1 || !jobs[0].NextAttemptAt.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("expected failed job with retry, got %+v", jobs)
	}
}

func TestProcessDueRetriesWithBackoffAndSucceedsAfterRecovery(t *testing.T) {
	t0 := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	day := mustDate(t, "2026-12-20")
	pos := &fakePOS{turnoverErr: errors.New("kassa stuk")}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)
	if err := engine.EnqueueDay(day, t0); err != nil {
		t.Fatalf("EnqueueDay: %v", err)
	}

	assertAttempt := func(at time.Time, wantAttempts int, wantNext time.Time, wantErr bool) {
		t.Helper()
		processed, err := engine.ProcessDue(context.Background(), at, 10)
		if wantErr {
			if err == nil || processed != 1 {
				t.Fatalf("at %v: expected 1 processed with error, got processed=%d err=%v", at, processed, err)
			}
		} else if err != nil {
			t.Fatalf("at %v: unexpected error %v", at, err)
		}
		jobs, _ := beerStore.GetBeerSyncJobs(10)
		if len(jobs) != 1 {
			t.Fatalf("expected 1 job, got %+v", jobs)
		}
		job := jobs[0]
		if job.Attempts != wantAttempts {
			t.Fatalf("at %v: attempts = %d, want %d", at, job.Attempts, wantAttempts)
		}
		if wantErr {
			if job.Status != store.BeerSyncJobFailed || job.LastError != "kassa stuk" {
				t.Fatalf("at %v: expected failed job with error, got %+v", at, job)
			}
			if !job.NextAttemptAt.Equal(wantNext) {
				t.Fatalf("at %v: NextAttemptAt = %v, want %v", at, job.NextAttemptAt, wantNext)
			}
		} else if job.Status != store.BeerSyncJobSucceeded || job.LastError != "" || job.FinishedAt == nil || !job.FinishedAt.Equal(at) {
			t.Fatalf("at %v: expected succeeded job, got %+v", at, job)
		}
	}

	// Attempt 1 at t0 -> retry after 5m.
	assertAttempt(t0, 1, t0.Add(5*time.Minute), true)
	// Not due yet.
	processed, err := engine.ProcessDue(context.Background(), t0.Add(4*time.Minute), 10)
	if processed != 0 || err != nil {
		t.Fatalf("expected no due job before retry, got processed=%d err=%v", processed, err)
	}
	// Attempt 2 at +5m -> retry after 15m.
	t1 := t0.Add(5 * time.Minute)
	assertAttempt(t1, 2, t1.Add(15*time.Minute), true)
	// Attempt 3 at +20m -> retry after 1h.
	t2 := t0.Add(20 * time.Minute)
	assertAttempt(t2, 3, t2.Add(time.Hour), true)
	// Attempt 4 at +80m -> retry after 6h.
	t3 := t0.Add(80 * time.Minute)
	assertAttempt(t3, 4, t3.Add(6*time.Hour), true)
	// Attempt 5 at +440m -> retry after 6h again.
	t4 := t0.Add(440 * time.Minute)
	assertAttempt(t4, 5, t4.Add(6*time.Hour), true)

	state, _ := beerStore.GetBeerSyncState()
	if state.LastError != "kassa stuk" {
		t.Fatalf("expected LastError to record failure, got %q", state.LastError)
	}

	// Attempt 6 after the POS recovers succeeds and clears the error.
	pos.mu.Lock()
	pos.turnoverErr = nil
	pos.mu.Unlock()
	t5 := t0.Add(800 * time.Minute)
	assertAttempt(t5, 6, time.Time{}, false)
	state, _ = beerStore.GetBeerSyncState()
	if state.LastError != "" {
		t.Fatalf("expected LastError to be cleared after a successful retry, got %q", state.LastError)
	}
}

func TestProcessDueRespectsLimitAndSyncNowCapsAt25(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	pos := &fakePOS{}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if err := engine.EnqueueBackfill(mustDate(t, "2026-12-01"), mustDate(t, "2026-12-30"), now); err != nil {
		t.Fatalf("EnqueueBackfill: %v", err)
	}
	processed, err := engine.ProcessDue(context.Background(), now, 25)
	if err != nil || processed != 25 {
		t.Fatalf("first ProcessDue = %d, %v; want 25, nil", processed, err)
	}
	jobs, _ := beerStore.GetBeerSyncJobs(100)
	counts := jobCounts(jobs)
	if counts[store.BeerSyncJobSucceeded] != 25 || counts[store.BeerSyncJobPending] != 5 {
		t.Fatalf("expected 25 succeeded and 5 pending, got %+v", counts)
	}
	processed, err = engine.ProcessDue(context.Background(), now, 25)
	if err != nil || processed != 5 {
		t.Fatalf("second ProcessDue = %d, %v; want 5, nil", processed, err)
	}
	jobs, _ = beerStore.GetBeerSyncJobs(100)
	if counts := jobCounts(jobs); counts[store.BeerSyncJobSucceeded] != 30 {
		t.Fatalf("expected all 30 jobs succeeded, got %+v", counts)
	}

	// limit 0 means process everything.
	if err := engine.EnqueueBackfill(mustDate(t, "2026-11-01"), mustDate(t, "2026-11-05"), now); err != nil {
		t.Fatalf("EnqueueBackfill 2: %v", err)
	}
	processed, err = engine.ProcessDue(context.Background(), now, 0)
	if err != nil || processed != 5 {
		t.Fatalf("ProcessDue limit 0 = %d, %v; want 5, nil", processed, err)
	}

	// SyncNow requeues the 7-day correction window and processes at most 25
	// due jobs per call.
	freshStore := beerfake.NewStore()
	freshEngine := newTestEngine(freshStore, &fakePOS{}, "10:15", 7)
	if err := freshEngine.EnqueueBackfill(mustDate(t, "2026-11-01"), mustDate(t, "2026-11-30"), now); err != nil {
		t.Fatalf("EnqueueBackfill fresh: %v", err)
	}
	if err := freshEngine.SyncNow(context.Background(), now); err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	freshJobs, _ := freshStore.GetBeerSyncJobs(100)
	freshCounts := jobCounts(freshJobs)
	if len(freshJobs) != 37 {
		t.Fatalf("expected 30 + 7 jobs, got %d", len(freshJobs))
	}
	if freshCounts[store.BeerSyncJobSucceeded] != 25 || freshCounts[store.BeerSyncJobPending] != 12 {
		t.Fatalf("expected 25 succeeded and 12 pending after SyncNow, got %+v", freshCounts)
	}
}

func TestEnqueueBackfillValidationAndForceRequeue(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	pos := &fakePOS{}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if err := engine.EnqueueBackfill(mustDate(t, "2026-12-10"), mustDate(t, "2026-12-01"), now); err == nil {
		t.Fatalf("expected error when end date is before start date")
	}
	if err := engine.EnqueueBackfill(mustDate(t, "2024-01-01"), mustDate(t, "2026-01-01"), now); err == nil || !strings.Contains(err.Error(), "731") {
		t.Fatalf("expected 732-day range to be rejected, got %v", err)
	}
	if len(beerStore.Jobs) != 0 {
		t.Fatalf("expected no jobs after validation errors, got %d", len(beerStore.Jobs))
	}

	// 2024 is a leap year: 366 + 365 = 731 days inclusive.
	if err := engine.EnqueueBackfill(mustDate(t, "2024-01-01"), mustDate(t, "2025-12-31"), now); err != nil {
		t.Fatalf("731-day backfill should be allowed: %v", err)
	}
	if len(beerStore.Jobs) != 731 {
		t.Fatalf("expected 731 jobs, got %d", len(beerStore.Jobs))
	}
	jobs, _ := beerStore.GetBeerSyncJobs(1000)
	if len(jobs) != 731 || jobs[len(jobs)-1].BusinessDate.Format(dateLayout) != "2024-01-01" || jobs[0].BusinessDate.Format(dateLayout) != "2025-12-31" {
		t.Fatalf("unexpected backfill range boundaries: first=%v last=%v", jobs[0].BusinessDate, jobs[len(jobs)-1].BusinessDate)
	}

	// Requeueing an existing succeeded day resets attempts and timestamps.
	claimed, err := beerStore.ClaimNextBeerSyncJob(now)
	if err != nil || claimed == nil {
		t.Fatalf("ClaimNextBeerSyncJob: %v, %v", claimed, err)
	}
	if err := beerStore.CompleteBeerSyncJob(claimed.ID, now); err != nil {
		t.Fatalf("CompleteBeerSyncJob: %v", err)
	}
	later := now.Add(2 * time.Hour)
	if err := engine.EnqueueDay(mustDate(t, "2024-01-01"), later); err != nil {
		t.Fatalf("EnqueueDay: %v", err)
	}
	jobs, _ = beerStore.GetBeerSyncJobs(1000)
	var reset *store.BeerSyncJob
	for i := range jobs {
		if jobs[i].BusinessDate.Format(dateLayout) == "2024-01-01" {
			reset = &jobs[i]
			break
		}
	}
	if reset == nil {
		t.Fatalf("expected job for 2024-01-01")
	}
	if reset.Status != store.BeerSyncJobPending || reset.Attempts != 0 || reset.LastError != "" || reset.StartedAt != nil || reset.FinishedAt != nil || !reset.NextAttemptAt.Equal(later) {
		t.Fatalf("expected force requeue to reset job, got %+v", reset)
	}
}

func TestSyncDayCreatesPlaceholderAccountsFallbackNamesAndDedupes(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	day := mustDate(t, "2026-12-20")
	debtor := uint(501)
	beerStore := beerfake.NewStore()
	if err := beerStore.UpsertBeerAccounts([]store.BeerAccount{
		{PosClientID: 100, DebtorNumber: &debtor, Name: "Jan", IsActive: true},
	}); err != nil {
		t.Fatalf("UpsertBeerAccounts: %v", err)
	}
	if err := beerStore.UpsertBeerArticles([]store.BeerArticle{{PosArticleID: 10, Name: "Bier"}}); err != nil {
		t.Fatalf("UpsertBeerArticles: %v", err)
	}
	orderedAt := time.Date(2026, 12, 20, 21, 15, 0, 0, Amsterdam())
	pos := &fakePOS{
		linesByDay: map[string][]POSTurnoverLine{
			"2026-12-20": {
				{TransactionID: 1, OrderID: 10, ItemID: 100, ClientID: 100, ArticleID: 10, Quantity: 2, SinglePrice: 2.50, Price: 5.00, OrderedAt: orderedAt},
				// Same key as previous line: the later line replaces the earlier one.
				{TransactionID: 1, OrderID: 10, ItemID: 100, ClientID: 100, ArticleID: 10, Quantity: 2, SinglePrice: 2.50, Price: 5.50, OrderedAt: orderedAt.Add(time.Minute)},
				{TransactionID: 2, OrderID: 20, ItemID: 200, ClientID: 100, ArticleID: 77, Quantity: 1, SinglePrice: 1.25, Price: 1.25, OrderedAt: orderedAt},
				{TransactionID: 3, OrderID: 30, ItemID: 300, ClientID: 999, ArticleID: 10, Quantity: 1, SinglePrice: 2.50, Price: 2.50, OrderedAt: orderedAt},
				{TransactionID: 4, OrderID: 40, ItemID: 400, ClientID: 0, ArticleID: 10, Quantity: 1, SinglePrice: 2.50, Price: 2.50, OrderedAt: orderedAt},
			},
		},
	}
	engine := newTestEngine(beerStore, pos, "10:15", 7)
	if err := engine.EnqueueDay(day, now); err != nil {
		t.Fatalf("EnqueueDay: %v", err)
	}
	processed, err := engine.ProcessDue(context.Background(), now, 10)
	if err != nil || processed != 1 {
		t.Fatalf("ProcessDue = %d, %v; want 1, nil", processed, err)
	}

	accounts, _ := beerStore.GetAllBeerAccounts()
	if len(accounts) != 2 {
		t.Fatalf("expected personal + placeholder account, got %+v", accounts)
	}
	placeholder := findAccountByPosID(t, beerStore, 999)
	if placeholder.Name != "POS-account 999" || !placeholder.IsBeer || placeholder.IsActive || placeholder.DebtorNumber != nil {
		t.Fatalf("unexpected placeholder account: %+v", placeholder)
	}
	jan := findAccountByPosID(t, beerStore, 100)

	janTxs, count, total, err := beerStore.GetBeerTransactions(jan.ID, day, day, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions: %v", err)
	}
	if count != 2 || len(janTxs) != 2 || total != 550+125 {
		t.Fatalf("expected 2 deduped transactions totalling 675, got count=%d total=%d txs=%+v", count, total, janTxs)
	}
	byItem := map[int64]store.BeerTransaction{}
	for _, tx := range janTxs {
		byItem[tx.PosItemID] = tx
	}
	if got := byItem[100]; got.AmountCents != 550 || !got.OrderedAt.Equal(orderedAt.Add(time.Minute)) || got.ArticleName != "Bier" {
		t.Fatalf("expected later duplicate line to win, got %+v", got)
	}
	if got := byItem[200]; got.ArticleName != "Artikel #77" || got.AmountCents != 125 {
		t.Fatalf("expected fallback article name for unknown article, got %+v", got)
	}

	placeholderTxs, placeholderCount, placeholderTotal, err := beerStore.GetBeerTransactions(placeholder.ID, day, day, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions placeholder: %v", err)
	}
	if placeholderCount != 1 || placeholderTotal != 250 || len(placeholderTxs) != 1 || placeholderTxs[0].PosItemID != 300 {
		t.Fatalf("unexpected placeholder transactions: count=%d total=%d txs=%+v", placeholderCount, placeholderTotal, placeholderTxs)
	}
	if placeholderTxs[0].ArticleName != "Bier" {
		t.Fatalf("expected article name mapping for placeholder, got %+v", placeholderTxs[0])
	}
}

func TestSyncSetupDeduplicatesPOClientsAndAggregatesSharedDebtorAccounts(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 30)
	day := mustDate(t, "2026-12-20")
	orderedAt := time.Date(2026, 12, 20, 21, 0, 0, 0, Amsterdam())
	pos := &fakePOS{
		clients: []POSClient{
			{ID: 100, Number: 501, Name: "Jan Jansen", AccountBalance: 12.34, IsActive: true},
			// The POS API can return the same client record multiple times.
			{ID: 100, Number: 501, Name: "Jan Jansen", AccountBalance: 12.34, IsActive: true},
			{ID: 101, Number: 601, Name: "Huis A", AccountBalance: -10.00, IsSharedAccount: true, IsActive: true},
			// A shared account can also have multiple POS client IDs for one debtor number.
			{ID: 102, Number: 601, Name: "Huis A", AccountBalance: -10.00, IsSharedAccount: true, IsActive: true},
		},
		articles: []POSArticle{{ID: 10, Name: "Pils"}, {ID: 10, Name: "Pils"}},
		linesByDay: map[string][]POSTurnoverLine{
			"2026-12-20": {
				{TransactionID: 1, OrderID: 10, ItemID: 100, ClientID: 100, ArticleID: 10, Quantity: 1, SinglePrice: 2.50, Price: 2.50, OrderedAt: orderedAt},
				{TransactionID: 2, OrderID: 20, ItemID: 200, ClientID: 101, ArticleID: 10, Quantity: 1, SinglePrice: 3.00, Price: 3.00, OrderedAt: orderedAt},
				{TransactionID: 3, OrderID: 30, ItemID: 300, ClientID: 102, ArticleID: 10, Quantity: 1, SinglePrice: 4.00, Price: 4.00, OrderedAt: orderedAt},
			},
		},
	}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if err := engine.SyncNow(context.Background(), now); err != nil {
		t.Fatalf("SyncNow: %v", err)
	}

	accounts, err := beerStore.GetAllBeerAccounts()
	if err != nil {
		t.Fatalf("GetAllBeerAccounts: %v", err)
	}
	if len(accounts) != 3 {
		t.Fatalf("expected 3 deduplicated accounts, got %d: %+v", len(accounts), accounts)
	}
	articles, err := beerStore.GetBeerArticles()
	if err != nil {
		t.Fatalf("GetBeerArticles: %v", err)
	}
	if len(articles) != 1 || articles[0].PosArticleID != 10 || articles[0].Name != "Pils" {
		t.Fatalf("expected 1 deduplicated article, got %+v", articles)
	}
	jan := findAccountByPosID(t, beerStore, 100)
	huisA := findAccountByPosID(t, beerStore, 101)
	huisB := findAccountByPosID(t, beerStore, 102)
	if huisA.DebtorNumber == nil || *huisA.DebtorNumber != 601 || huisB.DebtorNumber == nil || *huisB.DebtorNumber != 601 {
		t.Fatalf("expected both shared accounts to keep debtor number 601, got %+v and %+v", huisA, huisB)
	}
	canonical, err := beerStore.GetBeerAccountByDebtorNumber(601)
	if err != nil || canonical == nil || canonical.PosClientID != 101 {
		t.Fatalf("expected canonical account 101, got %+v, %v", canonical, err)
	}

	txs, count, total, err := beerStore.GetBeerTransactions(canonical.ID, day, day, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions shared: %v", err)
	}
	if count != 2 || len(txs) != 2 || total != 700 {
		t.Fatalf("expected both shared-account transactions totalling 700, got count=%d total=%d txs=%+v", count, total, txs)
	}
	items := map[int64]bool{}
	for _, tx := range txs {
		items[tx.PosItemID] = true
	}
	if !items[200] || !items[300] {
		t.Fatalf("expected transactions from both shared client IDs, got %+v", txs)
	}

	janTxs, janCount, janTotal, err := beerStore.GetBeerTransactions(jan.ID, day, day, 0, 0)
	if err != nil {
		t.Fatalf("GetBeerTransactions Jan: %v", err)
	}
	if janCount != 1 || len(janTxs) != 1 || janTotal != 250 || janTxs[0].PosItemID != 100 {
		t.Fatalf("expected only Jan's transaction, got count=%d total=%d txs=%+v", janCount, janTotal, janTxs)
	}
}

func TestSyncSetupErrorsAreRecordedAndStopFurtherSteps(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	pos := &fakePOS{clientsErr: errors.New("geen verbinding")}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if err := engine.SyncNow(context.Background(), now); err == nil || !strings.Contains(err.Error(), "geen verbinding") {
		t.Fatalf("expected clients error, got %v", err)
	}
	state, _ := beerStore.GetBeerSyncState()
	if state.LastError != "geen verbinding" || state.LastAccountsSyncAt != nil {
		t.Fatalf("unexpected state after clients failure: %+v", state)
	}
	clients, articles, turnover := pos.calls()
	if clients != 1 || articles != 0 || len(turnover) != 0 {
		t.Fatalf("expected only clients call, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
	}
	if len(beerStore.Jobs) != 0 || len(beerStore.Accounts) != 0 {
		t.Fatalf("expected no jobs or accounts after failure")
	}

	// Clients succeed, articles fail: accounts are stored, no jobs queued.
	pos.mu.Lock()
	pos.clientsErr = nil
	pos.articlesErr = errors.New("artikelen kapot")
	pos.clients = []POSClient{{ID: 1, Number: 11, Name: "Jan"}}
	pos.mu.Unlock()
	if err := engine.SyncNow(context.Background(), now); err == nil || !strings.Contains(err.Error(), "artikelen kapot") {
		t.Fatalf("expected articles error, got %v", err)
	}
	state, _ = beerStore.GetBeerSyncState()
	if state.LastError != "artikelen kapot" || state.LastAccountsSyncAt == nil || state.LastArticlesSyncAt != nil {
		t.Fatalf("unexpected state after articles failure: %+v", state)
	}
	if len(beerStore.Accounts) != 1 || len(beerStore.Jobs) != 0 {
		t.Fatalf("expected accounts stored and no jobs, got accounts=%d jobs=%d", len(beerStore.Accounts), len(beerStore.Jobs))
	}
}

func TestEngineLockAndConfigurationChecks(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 11, 0)
	day := mustDate(t, "2026-12-20")
	pos := &fakePOS{}
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, pos, "10:15", 7)

	if !engine.Configured() {
		t.Fatalf("expected configured engine")
	}
	unconfigured := newTestEngine(beerStore, nil, "10:15", 7)
	if unconfigured.Configured() {
		t.Fatalf("engine without POS should not be configured")
	}
	var nilEngine *Engine
	if nilEngine.Configured() {
		t.Fatalf("nil engine should not be configured")
	}
	if err := unconfigured.SyncNow(context.Background(), now); !errors.Is(err, ErrPOSNotConfigured) {
		t.Fatalf("SyncNow unconfigured = %v", err)
	}
	if err := unconfigured.RunDaily(context.Background(), now); !errors.Is(err, ErrPOSNotConfigured) {
		t.Fatalf("RunDaily unconfigured = %v", err)
	}
	if _, err := unconfigured.ProcessDue(context.Background(), now, 1); !errors.Is(err, ErrPOSNotConfigured) {
		t.Fatalf("ProcessDue unconfigured = %v", err)
	}
	if err := unconfigured.EnqueueBackfill(day, day, now); !errors.Is(err, ErrPOSNotConfigured) {
		t.Fatalf("EnqueueBackfill unconfigured = %v", err)
	}
	if err := unconfigured.EnqueueDay(day, now); !errors.Is(err, ErrPOSNotConfigured) {
		t.Fatalf("EnqueueDay unconfigured = %v", err)
	}

	lockErr := beerStore.WithBeerSyncLock(context.Background(), func() error {
		if err := engine.SyncNow(context.Background(), now); !errors.Is(err, store.ErrBeerSyncLocked) {
			t.Fatalf("expected ErrBeerSyncLocked while lock held, got %v", err)
		}
		if _, err := engine.ProcessDue(context.Background(), now, 1); !errors.Is(err, store.ErrBeerSyncLocked) {
			t.Fatalf("expected ErrBeerSyncLocked for ProcessDue while lock held, got %v", err)
		}
		return nil
	})
	if lockErr != nil {
		t.Fatalf("WithBeerSyncLock: %v", lockErr)
	}
}

func TestDailyDueHonoursSyncTimeAndScheduledDate(t *testing.T) {
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, &fakePOS{}, "10:15", 7)

	before := mustAmsterdam(t, 2026, 12, 21, 10, 14)
	atTime := mustAmsterdam(t, 2026, 12, 21, 10, 15)
	if engine.dailyDue(&store.BeerSyncState{}, before) {
		t.Fatalf("daily sync should not be due before sync time")
	}
	if !engine.dailyDue(&store.BeerSyncState{}, atTime) {
		t.Fatalf("daily sync should be due at sync time")
	}
	if engine.dailyDue(&store.BeerSyncState{LastScheduledDate: "2026-12-21"}, mustAmsterdam(t, 2026, 12, 21, 23, 0)) {
		t.Fatalf("daily sync should only run once per Amsterdam date")
	}
	if !engine.dailyDue(&store.BeerSyncState{LastScheduledDate: "2026-12-21"}, mustAmsterdam(t, 2026, 12, 22, 10, 15)) {
		t.Fatalf("daily sync should be due again the next day")
	}
	if engine.dailyDue(nil, atTime) {
		t.Fatalf("dailyDue with nil state should be false")
	}

	custom := newTestEngine(beerStore, &fakePOS{}, "09:30", 7)
	if custom.dailyDue(&store.BeerSyncState{}, mustAmsterdam(t, 2026, 12, 21, 9, 29)) {
		t.Fatalf("custom sync time 09:30 should not be due at 09:29")
	}
	if !custom.dailyDue(&store.BeerSyncState{}, mustAmsterdam(t, 2026, 12, 21, 9, 30)) {
		t.Fatalf("custom sync time 09:30 should be due at 09:30")
	}

	invalid := newTestEngine(beerStore, &fakePOS{}, "kwart over tien", 7)
	if invalid.dailyDue(&store.BeerSyncState{}, mustAmsterdam(t, 2026, 12, 21, 10, 14)) {
		t.Fatalf("invalid sync time should fall back to 10:15")
	}
	if !invalid.dailyDue(&store.BeerSyncState{}, mustAmsterdam(t, 2026, 12, 21, 10, 15)) {
		t.Fatalf("invalid sync time should fall back to 10:15")
	}

	if hour, minute, err := parseSyncTime("07:05"); err != nil || hour != 7 || minute != 5 {
		t.Fatalf("parseSyncTime = %d:%d, %v", hour, minute, err)
	}
	for _, raw := range []string{"", "10", "24:00", "10:60", "ab:cd", "10:15:00"} {
		if _, _, err := parseSyncTime(raw); err == nil {
			t.Fatalf("expected parseSyncTime(%q) to fail", raw)
		}
	}
}

func TestCatchUpAndTickHandleStartupScenarios(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 30)

	t.Run("fresh state triggers full setup sync", func(t *testing.T) {
		pos := &fakePOS{clients: []POSClient{{ID: 1, Number: 11, Name: "Jan"}}, articles: []POSArticle{{ID: 5, Name: "Bier"}}}
		beerStore := beerfake.NewStore()
		engine := newTestEngine(beerStore, pos, "10:15", 7)
		engine.catchUp(context.Background(), now)

		clients, articles, turnover := pos.calls()
		if clients != 1 || articles != 1 || len(turnover) != 7 {
			t.Fatalf("expected full sync, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
		}
		state, _ := beerStore.GetBeerSyncState()
		if state.LastAccountsSyncAt == nil || state.LastScheduledDate != "" {
			t.Fatalf("unexpected state after catch-up: %+v", state)
		}
	})

	t.Run("stale accounts sync triggers SyncNow", func(t *testing.T) {
		pos := &fakePOS{}
		beerStore := beerfake.NewStore()
		old := now.Add(-13 * time.Hour)
		if err := beerStore.SaveBeerSyncState(&store.BeerSyncState{LastAccountsSyncAt: &old, LastScheduledDate: "2026-12-21"}); err != nil {
			t.Fatalf("SaveBeerSyncState: %v", err)
		}
		engine := newTestEngine(beerStore, pos, "10:15", 7)
		engine.catchUp(context.Background(), now)
		clients, articles, _ := pos.calls()
		if clients != 1 || articles != 1 {
			t.Fatalf("expected stale accounts to trigger setup sync, got clients=%d articles=%d", clients, articles)
		}
	})

	t.Run("recorded error triggers verification sync and clears error", func(t *testing.T) {
		pos := &fakePOS{}
		beerStore := beerfake.NewStore()
		recent := now.Add(-time.Hour)
		if err := beerStore.SaveBeerSyncState(&store.BeerSyncState{
			LastAccountsSyncAt: &recent,
			LastScheduledDate:  "2026-12-21",
			LastError:          "oude fout",
		}); err != nil {
			t.Fatalf("SaveBeerSyncState: %v", err)
		}
		engine := newTestEngine(beerStore, pos, "10:15", 7)
		engine.catchUp(context.Background(), now)
		clients, articles, turnover := pos.calls()
		if clients != 1 || articles != 1 || len(turnover) != 7 {
			t.Fatalf("expected verification sync, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
		}
		state, _ := beerStore.GetBeerSyncState()
		if state.LastError != "" {
			t.Fatalf("expected recorded error to be cleared, got %q", state.LastError)
		}
	})

	t.Run("daily due triggers RunDaily and marks date", func(t *testing.T) {
		pos := &fakePOS{}
		beerStore := beerfake.NewStore()
		recent := now.Add(-time.Hour)
		if err := beerStore.SaveBeerSyncState(&store.BeerSyncState{LastAccountsSyncAt: &recent}); err != nil {
			t.Fatalf("SaveBeerSyncState: %v", err)
		}
		engine := newTestEngine(beerStore, pos, "10:15", 7)
		engine.catchUp(context.Background(), now)
		state, _ := beerStore.GetBeerSyncState()
		if state.LastScheduledDate != "2026-12-21" {
			t.Fatalf("expected daily catch-up to mark scheduled date, got %q", state.LastScheduledDate)
		}
		clients, articles, turnover := pos.calls()
		if clients != 1 || articles != 1 || len(turnover) != 7 {
			t.Fatalf("expected daily sync calls, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
		}
	})

	t.Run("otherwise processes due jobs only", func(t *testing.T) {
		pos := &fakePOS{}
		beerStore := beerfake.NewStore()
		recent := now.Add(-time.Hour)
		if err := beerStore.SaveBeerSyncState(&store.BeerSyncState{LastAccountsSyncAt: &recent, LastScheduledDate: "2026-12-21"}); err != nil {
			t.Fatalf("SaveBeerSyncState: %v", err)
		}
		day := mustDate(t, "2026-12-15")
		if err := beerStore.EnqueueBeerSyncJob(day, now, false); err != nil {
			t.Fatalf("EnqueueBeerSyncJob: %v", err)
		}
		engine := newTestEngine(beerStore, pos, "10:15", 7)
		engine.catchUp(context.Background(), now)
		clients, articles, turnover := pos.calls()
		if clients != 0 || articles != 0 || len(turnover) != 1 {
			t.Fatalf("expected only due job processing, got clients=%d articles=%d turnover=%d", clients, articles, len(turnover))
		}
		jobs, _ := beerStore.GetBeerSyncJobs(10)
		if len(jobs) != 1 || jobs[0].Status != store.BeerSyncJobSucceeded {
			t.Fatalf("expected queued job succeeded, got %+v", jobs)
		}
	})

	t.Run("tick runs daily sync when due and jobs otherwise", func(t *testing.T) {
		pos := &fakePOS{}
		beerStore := beerfake.NewStore()
		recent := now.Add(-time.Hour)
		if err := beerStore.SaveBeerSyncState(&store.BeerSyncState{LastAccountsSyncAt: &recent}); err != nil {
			t.Fatalf("SaveBeerSyncState: %v", err)
		}
		engine := newTestEngine(beerStore, pos, "10:15", 7)
		engine.tick(context.Background(), now)
		state, _ := beerStore.GetBeerSyncState()
		if state.LastScheduledDate != "2026-12-21" {
			t.Fatalf("expected tick to mark scheduled date, got %q", state.LastScheduledDate)
		}

		// Second tick on the same day only processes due jobs.
		day := mustDate(t, "2026-12-10")
		if err := beerStore.EnqueueBeerSyncJob(day, now, false); err != nil {
			t.Fatalf("EnqueueBeerSyncJob: %v", err)
		}
		clientsBefore, articlesBefore, _ := pos.calls()
		engine.tick(context.Background(), now)
		clientsAfter, articlesAfter, _ := pos.calls()
		if clientsAfter != clientsBefore || articlesAfter != articlesBefore {
			t.Fatalf("expected second tick not to rerun setup sync")
		}
		jobs, _ := beerStore.GetBeerSyncJobs(20)
		foundSucceeded := false
		for _, job := range jobs {
			if job.BusinessDate.Format(dateLayout) == "2026-12-10" && job.Status == store.BeerSyncJobSucceeded {
				foundSucceeded = true
			}
		}
		if !foundSucceeded {
			t.Fatalf("expected queued job processed by tick, got %+v", jobs)
		}
	})
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	beerStore := beerfake.NewStore()
	engine := newTestEngine(beerStore, &fakePOS{}, "10:15", 7)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		engine.Run(ctx, time.Hour)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("Run did not stop after context cancellation")
	}

	// An unconfigured engine returns immediately from Run.
	unconfigured := newTestEngine(beerStore, nil, "10:15", 7)
	unconfigured.Run(context.Background(), time.Millisecond)
}

func TestSyncArticlesRefreshesFallbackTransactionNames(t *testing.T) {
	now := mustAmsterdam(t, 2026, 12, 21, 10, 30)
	day := mustDate(t, "2026-12-15")
	beerStore := beerfake.NewStore()
	if err := beerStore.ReplaceBeerTransactionsForDay(day, []store.BeerTransaction{
		{AccountID: 1, PosItemID: 1, ArticleID: 205000162271, ArticleName: "Artikel #205000162271", Quantity: 1, AmountCents: 200},
		{AccountID: 1, PosItemID: 2, ArticleID: 205000162271, ArticleName: "Bestaande naam", Quantity: 1, AmountCents: 200},
	}); err != nil {
		t.Fatalf("ReplaceBeerTransactionsForDay: %v", err)
	}
	pos := &fakePOS{articles: []POSArticle{{ID: 205000162271, Name: "Pitcher Bier (actie)"}}}
	engine := newTestEngine(beerStore, pos, "10:15", 7)
	if err := engine.syncArticles(context.Background(), now); err != nil {
		t.Fatalf("syncArticles: %v", err)
	}

	if len(beerStore.Transactions) != 2 {
		t.Fatalf("expected 2 transactions, got %+v", beerStore.Transactions)
	}
	byItem := map[int64]store.BeerTransaction{}
	for _, tx := range beerStore.Transactions {
		byItem[tx.PosItemID] = tx
	}
	if byItem[1].ArticleName != "Pitcher Bier (actie)" {
		t.Fatalf("expected fallback name to be refreshed, got %+v", byItem[1])
	}
	if byItem[2].ArticleName != "Bestaande naam" {
		t.Fatalf("expected existing non-fallback name to be preserved, got %+v", byItem[2])
	}
}
