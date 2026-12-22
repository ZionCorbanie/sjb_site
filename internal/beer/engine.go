package beer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/store"
)

const maxBackfillDays = 731

type EngineParams struct {
	Store          store.BeerStore
	POS            POS
	Now            func() time.Time
	Logger         *slog.Logger
	SyncTime       string
	CorrectionDays int
}

type Engine struct {
	store          store.BeerStore
	pos            POS
	now            func() time.Time
	logger         *slog.Logger
	syncHour       int
	syncMinute     int
	correctionDays int
}

func NewEngine(params EngineParams) *Engine {
	engine := &Engine{
		store:          params.Store,
		pos:            params.POS,
		now:            params.Now,
		logger:         params.Logger,
		syncHour:       10,
		syncMinute:     15,
		correctionDays: params.CorrectionDays,
	}
	if engine.now == nil {
		engine.now = time.Now
	}
	if engine.logger == nil {
		engine.logger = slog.Default()
	}
	if engine.correctionDays <= 0 {
		engine.correctionDays = 7
	}
	if raw := strings.TrimSpace(params.SyncTime); raw != "" {
		if hour, minute, err := parseSyncTime(raw); err == nil {
			engine.syncHour = hour
			engine.syncMinute = minute
		}
	}
	return engine
}

func parseSyncTime(raw string) (int, int, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return 0, 0, errors.New("tijd moet HH:MM zijn")
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, 0, errors.New("ongeldig uur")
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, 0, errors.New("ongeldige minuten")
	}
	return hour, minute, nil
}

func (e *Engine) Configured() bool {
	return e != nil && e.pos != nil
}

func (e *Engine) SyncNow(ctx context.Context, now time.Time) error {
	if !e.Configured() {
		return ErrPOSNotConfigured
	}
	return e.store.WithBeerSyncLock(ctx, func() error {
		if err := e.syncSetupLocked(ctx, now, false); err != nil {
			return err
		}
		_, err := e.processDueLocked(ctx, now, 25)
		return err
	})
}

// QueueRange enqueues the selected kassadagen and requests a background
// catalog refresh. It never performs POS requests itself.
func (e *Engine) QueueRange(ctx context.Context, from time.Time, to time.Time, now time.Time) error {
	if !e.Configured() {
		return ErrPOSNotConfigured
	}
	days, err := validateSyncRange(from, to)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.store.QueueBeerSyncDays(days, now); err != nil {
		e.recordError(now, err)
		return err
	}
	return nil
}

func (e *Engine) RunDaily(ctx context.Context, now time.Time) error {
	if !e.Configured() {
		return ErrPOSNotConfigured
	}
	return e.store.WithBeerSyncLock(ctx, func() error {
		if err := e.syncSetupLocked(ctx, now, true); err != nil {
			return err
		}
		if _, err := e.processDueLocked(ctx, now, 25); err != nil {
			e.logger.Warn("Beer sync jobs mislukt", slog.Any("err", err))
		}
		return nil
	})
}

func (e *Engine) ProcessDue(ctx context.Context, now time.Time, limit int) (int, error) {
	if !e.Configured() {
		return 0, ErrPOSNotConfigured
	}
	processed := 0
	err := e.store.WithBeerSyncLock(ctx, func() error {
		var processErr error
		processed, processErr = e.processDueLocked(ctx, now, limit)
		return processErr
	})
	return processed, err
}

func (e *Engine) EnqueueBackfill(from time.Time, to time.Time, now time.Time) error {
	if !e.Configured() {
		return ErrPOSNotConfigured
	}
	days, err := validateSyncRange(from, to)
	if err != nil {
		return err
	}
	for _, day := range days {
		if err := e.store.EnqueueBeerSyncJob(day, now, true); err != nil {
			return err
		}
	}
	return nil
}

// ValidateSyncRange checks that a sync period is valid and within the maximum
// number of kassadagen per operation.
func ValidateSyncRange(from time.Time, to time.Time) error {
	_, err := validateSyncRange(from, to)
	return err
}

func validateSyncRange(from time.Time, to time.Time) ([]time.Time, error) {
	from = NormalizeDate(from)
	to = NormalizeDate(to)
	if to.Before(from) {
		return nil, errors.New("De einddatum mag niet voor de startdatum liggen.")
	}
	days := DaysBetween(from, to)
	if len(days) == 0 {
		return nil, errors.New("Kies een geldige periode.")
	}
	if len(days) > maxBackfillDays {
		return nil, fmt.Errorf("Backfill kan maximaal %d dagen per keer bevatten.", maxBackfillDays)
	}
	return days, nil
}

func (e *Engine) EnqueueDay(day time.Time, now time.Time) error {
	if !e.Configured() {
		return ErrPOSNotConfigured
	}
	return e.store.EnqueueBeerSyncJob(day, now, true)
}

func (e *Engine) Run(ctx context.Context, interval time.Duration) {
	if !e.Configured() {
		return
	}
	if interval <= 0 {
		interval = time.Minute
	}
	e.catchUp(ctx, e.now())

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.tick(ctx, e.now())
		}
	}
}

func (e *Engine) catchUp(ctx context.Context, now time.Time) {
	state, err := e.store.GetBeerSyncState()
	if err != nil {
		e.logger.Error("Beer sync status lezen mislukt", slog.Any("err", err))
		return
	}
	if state.LastError != "" || state.LastAccountsSyncAt == nil || now.Sub(*state.LastAccountsSyncAt) > 12*time.Hour {
		if err := e.SyncNow(ctx, now); err != nil && !errors.Is(err, store.ErrBeerSyncLocked) {
			e.logger.Warn("Beer catch-up mislukt", slog.Any("err", err))
		}
		return
	}
	if e.dailyDue(state, now) {
		if err := e.RunDaily(ctx, now); err != nil && !errors.Is(err, store.ErrBeerSyncLocked) {
			e.logger.Warn("Beer dagelijkse sync mislukt", slog.Any("err", err))
		}
		return
	}
	if _, err := e.ProcessDue(ctx, now, 25); err != nil && !errors.Is(err, store.ErrBeerSyncLocked) {
		e.logger.Warn("Beer wachtrij verwerken mislukt", slog.Any("err", err))
	}
}

func (e *Engine) tick(ctx context.Context, now time.Time) {
	state, err := e.store.GetBeerSyncState()
	if err != nil {
		e.logger.Error("Beer sync status lezen mislukt", slog.Any("err", err))
		return
	}
	if e.dailyDue(state, now) {
		if err := e.RunDaily(ctx, now); err != nil && !errors.Is(err, store.ErrBeerSyncLocked) {
			e.logger.Warn("Beer dagelijkse sync mislukt", slog.Any("err", err))
		}
		return
	}
	if _, err := e.ProcessDue(ctx, now, 25); err != nil && !errors.Is(err, store.ErrBeerSyncLocked) {
		e.logger.Warn("Beer wachtrij verwerken mislukt", slog.Any("err", err))
	}
}

func (e *Engine) dailyDue(state *store.BeerSyncState, now time.Time) bool {
	if state == nil {
		return false
	}
	local := now.In(amsterdamLocation)
	minutes := local.Hour()*60 + local.Minute()
	return minutes >= e.syncHour*60+e.syncMinute && state.LastScheduledDate != local.Format(dateLayout)
}

func (e *Engine) syncSetupLocked(ctx context.Context, now time.Time, markScheduled bool) error {
	if err := e.syncCatalogsLocked(ctx, now); err != nil {
		e.recordError(now, err)
		return err
	}
	for _, day := range RecentClosedDays(now, e.correctionDays) {
		if err := e.store.EnqueueBeerSyncJob(day, now, true); err != nil {
			e.recordError(now, err)
			return err
		}
	}

	state, err := e.store.GetBeerSyncState()
	if err != nil {
		return err
	}
	state.LastDailySyncAt = &now
	state.LastError = ""
	if markScheduled {
		state.LastScheduledDate = now.In(amsterdamLocation).Format(dateLayout)
	}
	return e.store.SaveBeerSyncState(state)
}

func (e *Engine) syncCatalogsLocked(ctx context.Context, now time.Time) error {
	if err := e.syncAccounts(ctx, now); err != nil {
		return err
	}
	return e.syncArticles(ctx, now)
}

func (e *Engine) syncAccounts(ctx context.Context, now time.Time) error {
	clients, err := e.pos.GetClients(ctx)
	if err != nil {
		return err
	}
	accounts := make([]store.BeerAccount, 0, len(clients))
	seenClientIDs := make(map[int64]bool, len(clients))
	for _, client := range clients {
		if client.ID == 0 || seenClientIDs[client.ID] {
			continue
		}
		seenClientIDs[client.ID] = true
		var debtorNumber *uint
		if client.Number > 0 {
			number := client.Number
			debtorNumber = &number
		}
		accounts = append(accounts, store.BeerAccount{
			PosClientID:  client.ID,
			DebtorNumber: debtorNumber,
			Name:         client.Name,
			IsShared:     client.IsSharedAccount,
			IsBeer:       client.IsSharedAccount,
			BalanceCents: centsFromAmount(client.AccountBalance),
			IsActive:     client.IsActive,
			LastSeenAt:   now,
		})
	}
	if err := e.store.UpsertBeerAccounts(accounts); err != nil {
		return err
	}
	state, err := e.store.GetBeerSyncState()
	if err != nil {
		return err
	}
	state.LastAccountsSyncAt = &now
	state.LastError = ""
	return e.store.SaveBeerSyncState(state)
}

func (e *Engine) syncArticles(ctx context.Context, now time.Time) error {
	articles, err := e.pos.GetArticles(ctx)
	if err != nil {
		return err
	}
	records := make([]store.BeerArticle, 0, len(articles))
	seenArticleIDs := make(map[int64]bool, len(articles))
	for _, article := range articles {
		if article.ID == 0 || seenArticleIDs[article.ID] {
			continue
		}
		seenArticleIDs[article.ID] = true
		records = append(records, store.BeerArticle{
			PosArticleID: article.ID,
			Name:         article.Name,
		})
	}
	if err := e.store.UpsertBeerArticles(records); err != nil {
		return err
	}
	if _, err := e.store.RefreshBeerTransactionArticleNames(); err != nil {
		return err
	}
	state, err := e.store.GetBeerSyncState()
	if err != nil {
		return err
	}
	state.LastArticlesSyncAt = &now
	state.CatalogRefreshPending = false
	state.LastError = ""
	return e.store.SaveBeerSyncState(state)
}

func (e *Engine) refreshRequestedCatalogLocked(ctx context.Context, now time.Time) error {
	state, err := e.store.GetBeerSyncState()
	if err != nil {
		return err
	}
	if !state.CatalogRefreshPending {
		return nil
	}
	if err := e.syncCatalogsLocked(ctx, now); err != nil {
		e.recordError(now, err)
		return err
	}
	return nil
}

func (e *Engine) recordError(now time.Time, cause error) {
	if cause == nil {
		return
	}
	state, err := e.store.GetBeerSyncState()
	if err != nil {
		return
	}
	state.LastError = cause.Error()
	_ = e.store.SaveBeerSyncState(state)
}

func (e *Engine) clearError() {
	state, err := e.store.GetBeerSyncState()
	if err != nil || state.LastError == "" {
		return
	}
	state.LastError = ""
	if err := e.store.SaveBeerSyncState(state); err != nil {
		e.logger.Warn("Beer sync status bijwerken mislukt", slog.Any("err", err))
	}
}

func (e *Engine) processDueLocked(ctx context.Context, now time.Time, limit int) (int, error) {
	processed := 0
	var firstErr error
	for limit == 0 || processed < limit {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		if err := e.refreshRequestedCatalogLocked(ctx, now); err != nil {
			return processed, err
		}
		job, err := e.store.ClaimNextBeerSyncJob(now)
		if err != nil {
			return processed, err
		}
		if job == nil {
			break
		}
		processed++
		if err := e.syncDay(ctx, job.BusinessDate, now); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			e.recordError(now, err)
			nextAttempt := now.Add(retryDelay(job.Attempts))
			if failErr := e.store.FailBeerSyncJob(job.ID, err.Error(), nextAttempt, now); failErr != nil {
				return processed, failErr
			}
			continue
		}
		if err := e.store.CompleteBeerSyncJob(job.ID, now); err != nil {
			return processed, err
		}
	}
	if processed > 0 && firstErr == nil {
		e.clearError()
	}
	return processed, firstErr
}

func retryDelay(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return 5 * time.Minute
	case attempts == 2:
		return 15 * time.Minute
	case attempts == 3:
		return time.Hour
	default:
		return 6 * time.Hour
	}
}

func (e *Engine) syncDay(ctx context.Context, day time.Time, now time.Time) error {
	day = NormalizeDate(day)
	start, end := BusinessDayBounds(day)
	lines, err := e.pos.GetTurnoverLines(ctx, start, end, true)
	if err != nil {
		return err
	}

	accounts, err := e.store.GetAllBeerAccounts()
	if err != nil {
		return err
	}
	accountByPosID := make(map[int64]store.BeerAccount, len(accounts))
	for _, account := range accounts {
		accountByPosID[account.PosClientID] = account
	}

	articles, err := e.store.GetBeerArticles()
	if err != nil {
		return err
	}
	articleNames := make(map[int64]string, len(articles))
	for _, article := range articles {
		articleNames[article.PosArticleID] = article.Name
	}

	transactions := []store.BeerTransaction{}
	indexByKey := map[string]int{}
	for _, line := range lines {
		if line.ClientID == 0 {
			continue
		}
		account, ok := accountByPosID[line.ClientID]
		if !ok {
			placeholder, err := e.store.EnsureBeerPlaceholderAccount(line.ClientID)
			if err != nil {
				return err
			}
			account = *placeholder
			accountByPosID[line.ClientID] = account
		}
		articleName := articleNames[line.ArticleID]
		if articleName == "" {
			articleName = fmt.Sprintf("Artikel #%d", line.ArticleID)
		}
		transaction := store.BeerTransaction{
			AccountID:        account.ID,
			PosTransactionID: line.TransactionID,
			PosOrderID:       line.OrderID,
			PosItemID:        line.ItemID,
			BusinessDate:     day,
			OrderedAt:        line.OrderedAt,
			ArticleID:        line.ArticleID,
			ArticleName:      articleName,
			Quantity:         line.Quantity,
			SinglePriceCents: centsFromAmount(line.SinglePrice),
			AmountCents:      centsFromAmount(line.Price),
		}
		key := fmt.Sprintf("%d:%d:%d:%d", account.ID, line.TransactionID, line.OrderID, line.ItemID)
		if index, exists := indexByKey[key]; exists {
			transactions[index] = transaction
			continue
		}
		indexByKey[key] = len(transactions)
		transactions = append(transactions, transaction)
	}

	return e.store.ReplaceBeerTransactionsForDay(day, transactions)
}
