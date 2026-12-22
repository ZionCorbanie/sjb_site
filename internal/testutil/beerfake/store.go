// Package beerfake provides an in-memory store.BeerStore for tests.
package beerfake

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"sjb_site/internal/store"
)

type Store struct {
	mu           sync.Mutex
	Accounts     []store.BeerAccount
	Articles     []store.BeerArticle
	Transactions []store.BeerTransaction
	Jobs         []store.BeerSyncJob
	State        store.BeerSyncState
	stateReady   bool
	Owners       []store.BeerDebtorOwner

	lockMu sync.Mutex
	locked bool

	nextAccountID uint
	nextTxID      uint
	nextJobID     uint
}

func NewStore() *Store {
	return &Store{}
}

func normalizeDay(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

func sameDay(a time.Time, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

func cloneTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneAccount(account store.BeerAccount) store.BeerAccount {
	if account.DebtorNumber != nil {
		number := *account.DebtorNumber
		account.DebtorNumber = &number
	}
	account.Transactions = nil
	return account
}

func cloneState(state store.BeerSyncState) store.BeerSyncState {
	state.LastAccountsSyncAt = cloneTimePtr(state.LastAccountsSyncAt)
	state.LastArticlesSyncAt = cloneTimePtr(state.LastArticlesSyncAt)
	state.LastDailySyncAt = cloneTimePtr(state.LastDailySyncAt)
	return state
}

func cloneJob(job store.BeerSyncJob) store.BeerSyncJob {
	job.StartedAt = cloneTimePtr(job.StartedAt)
	job.FinishedAt = cloneTimePtr(job.FinishedAt)
	return job
}

func (s *Store) UpsertBeerAccounts(accounts []store.BeerAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, incoming := range accounts {
		account := cloneAccount(incoming)
		index := -1
		for i := range s.Accounts {
			if s.Accounts[i].PosClientID == account.PosClientID {
				index = i
				break
			}
		}
		if index >= 0 {
			account.ID = s.Accounts[index].ID
			account.CreatedAt = s.Accounts[index].CreatedAt
			s.Accounts[index] = account
			continue
		}
		if account.ID == 0 {
			s.nextAccountID++
			account.ID = s.nextAccountID
		} else if account.ID > s.nextAccountID {
			s.nextAccountID = account.ID
		}
		s.Accounts = append(s.Accounts, account)
	}
	return nil
}

func (s *Store) EnsureBeerPlaceholderAccount(posClientID int64) (*store.BeerAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, account := range s.Accounts {
		if account.PosClientID == posClientID {
			copied := cloneAccount(account)
			return &copied, nil
		}
	}
	s.nextAccountID++
	account := store.BeerAccount{
		ID:          s.nextAccountID,
		PosClientID: posClientID,
		Name:        fmt.Sprintf("POS-account %d", posClientID),
		IsBeer:      true,
		IsActive:    false,
		LastSeenAt:  time.Now(),
	}
	s.Accounts = append(s.Accounts, account)
	copied := cloneAccount(account)
	return &copied, nil
}

func (s *Store) GetBeerAccountByID(id uint) (*store.BeerAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, account := range s.Accounts {
		if account.ID == id {
			copied := cloneAccount(account)
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *Store) GetBeerAccountByDebtorNumber(debtorNumber uint) (*store.BeerAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *store.BeerAccount
	for _, account := range s.Accounts {
		if account.DebtorNumber == nil || *account.DebtorNumber != debtorNumber {
			continue
		}
		if found == nil || account.PosClientID < found.PosClientID {
			copied := cloneAccount(account)
			found = &copied
		}
	}
	return found, nil
}

func (s *Store) GetAllBeerAccounts() ([]store.BeerAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]store.BeerAccount, 0, len(s.Accounts))
	for _, account := range s.Accounts {
		result = append(result, cloneAccount(account))
	}
	sort.SliceStable(result, func(i, j int) bool {
		left, right := result[i], result[j]
		if (left.DebtorNumber == nil) != (right.DebtorNumber == nil) {
			return left.DebtorNumber != nil
		}
		if left.DebtorNumber != nil && *left.DebtorNumber != *right.DebtorNumber {
			return *left.DebtorNumber < *right.DebtorNumber
		}
		return left.Name < right.Name
	})
	return result, nil
}

func (s *Store) GetBeerDebtorOwners() ([]store.BeerDebtorOwner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]store.BeerDebtorOwner(nil), s.Owners...), nil
}

func (s *Store) UpsertBeerArticles(articles []store.BeerArticle) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, incoming := range articles {
		article := incoming
		index := -1
		for i := range s.Articles {
			if s.Articles[i].PosArticleID == article.PosArticleID {
				index = i
				break
			}
		}
		if index >= 0 {
			article.ID = s.Articles[index].ID
			article.CreatedAt = s.Articles[index].CreatedAt
			s.Articles[index] = article
			continue
		}
		s.Articles = append(s.Articles, article)
	}
	return nil
}

func (s *Store) GetBeerArticles() ([]store.BeerArticle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := append([]store.BeerArticle(nil), s.Articles...)
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].PosArticleID < result[j].PosArticleID
	})
	return result, nil
}

func (s *Store) RefreshBeerTransactionArticleNames() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	articles := make(map[int64]string, len(s.Articles))
	for _, article := range s.Articles {
		articles[article.PosArticleID] = article.Name
	}
	var updated int64
	for i := range s.Transactions {
		transaction := &s.Transactions[i]
		name, ok := articles[transaction.ArticleID]
		if !ok || name == "" || transaction.ArticleName == name {
			continue
		}
		if transaction.ArticleName == "" || transaction.ArticleName == fmt.Sprintf("Artikel #%d", transaction.ArticleID) {
			transaction.ArticleName = name
			updated++
		}
	}
	return updated, nil
}

func (s *Store) ReplaceBeerTransactionsForDay(businessDate time.Time, transactions []store.BeerTransaction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	day := normalizeDay(businessDate)
	kept := make([]store.BeerTransaction, 0, len(s.Transactions)+len(transactions))
	for _, transaction := range s.Transactions {
		if !sameDay(transaction.BusinessDate, day) {
			kept = append(kept, transaction)
		}
	}
	for _, transaction := range transactions {
		transaction.BusinessDate = normalizeDay(transaction.BusinessDate)
		if transaction.ID == 0 {
			s.nextTxID++
			transaction.ID = s.nextTxID
		} else if transaction.ID > s.nextTxID {
			s.nextTxID = transaction.ID
		}
		kept = append(kept, transaction)
	}
	s.Transactions = kept
	return nil
}

func (s *Store) GetBeerTransactions(accountID uint, from time.Time, to time.Time, limit int, offset int) ([]store.BeerTransaction, int64, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	accountIDs := map[uint]bool{accountID: true}
	var debtorNumber *uint
	for _, account := range s.Accounts {
		if account.ID == accountID && account.DebtorNumber != nil {
			number := *account.DebtorNumber
			debtorNumber = &number
			break
		}
	}
	if debtorNumber != nil {
		for _, account := range s.Accounts {
			if account.DebtorNumber != nil && *account.DebtorNumber == *debtorNumber {
				accountIDs[account.ID] = true
			}
		}
	}
	fromDay := normalizeDay(from)
	toDay := normalizeDay(to)
	filtered := []store.BeerTransaction{}
	var total int64
	for _, transaction := range s.Transactions {
		if !accountIDs[transaction.AccountID] {
			continue
		}
		day := normalizeDay(transaction.BusinessDate)
		if day.Before(fromDay) || day.After(toDay) {
			continue
		}
		filtered = append(filtered, transaction)
		total += transaction.AmountCents
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		left, right := filtered[i], filtered[j]
		if !sameDay(left.BusinessDate, right.BusinessDate) {
			return normalizeDay(left.BusinessDate).Before(normalizeDay(right.BusinessDate))
		}
		if !left.OrderedAt.Equal(right.OrderedAt) {
			return left.OrderedAt.Before(right.OrderedAt)
		}
		return left.ID < right.ID
	})
	count := int64(len(filtered))
	if offset < 0 {
		offset = 0
	}
	if offset >= len(filtered) {
		return []store.BeerTransaction{}, count, total, nil
	}
	filtered = filtered[offset:]
	if limit > 0 && limit < len(filtered) {
		filtered = filtered[:limit]
	}
	return append([]store.BeerTransaction(nil), filtered...), count, total, nil
}

func (s *Store) enqueueBeerSyncJobLocked(businessDate time.Time, now time.Time, force bool) error {
	day := normalizeDay(businessDate)
	index := -1
	for i := range s.Jobs {
		if sameDay(s.Jobs[i].BusinessDate, day) {
			index = i
			break
		}
	}
	if index < 0 {
		s.nextJobID++
		s.Jobs = append(s.Jobs, store.BeerSyncJob{
			ID:            s.nextJobID,
			BusinessDate:  day,
			Status:        store.BeerSyncJobPending,
			NextAttemptAt: now,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
		return nil
	}
	if !force {
		return nil
	}
	job := &s.Jobs[index]
	job.Status = store.BeerSyncJobPending
	job.Attempts = 0
	job.LastError = ""
	job.NextAttemptAt = now
	job.StartedAt = nil
	job.FinishedAt = nil
	job.UpdatedAt = now
	return nil
}

func (s *Store) EnqueueBeerSyncJob(businessDate time.Time, now time.Time, force bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enqueueBeerSyncJobLocked(businessDate, now, force)
}

func (s *Store) QueueBeerSyncDays(days []time.Time, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, day := range days {
		if err := s.enqueueBeerSyncJobLocked(day, now, true); err != nil {
			return err
		}
	}
	if !s.stateReady {
		s.State = store.BeerSyncState{ID: 1}
		s.stateReady = true
	}
	s.State.CatalogRefreshPending = true
	return nil
}

func (s *Store) ClaimNextBeerSyncJob(now time.Time) (*store.BeerSyncJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := -1
	for i := range s.Jobs {
		job := s.Jobs[i]
		if job.Status != store.BeerSyncJobPending && job.Status != store.BeerSyncJobFailed {
			continue
		}
		if job.NextAttemptAt.After(now) {
			continue
		}
		if index < 0 {
			index = i
			continue
		}
		current := s.Jobs[index]
		if normalizeDay(job.BusinessDate).Before(normalizeDay(current.BusinessDate)) ||
			(sameDay(job.BusinessDate, current.BusinessDate) && job.ID < current.ID) {
			index = i
		}
	}
	if index < 0 {
		return nil, nil
	}
	job := &s.Jobs[index]
	job.Status = store.BeerSyncJobRunning
	job.Attempts++
	started := now
	job.StartedAt = &started
	job.UpdatedAt = now
	copied := cloneJob(*job)
	return &copied, nil
}

func (s *Store) CompleteBeerSyncJob(id uint, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Jobs {
		if s.Jobs[i].ID != id {
			continue
		}
		finished := now
		s.Jobs[i].Status = store.BeerSyncJobSucceeded
		s.Jobs[i].LastError = ""
		s.Jobs[i].FinishedAt = &finished
		s.Jobs[i].UpdatedAt = now
		return nil
	}
	return nil
}

func (s *Store) FailBeerSyncJob(id uint, message string, nextAttemptAt time.Time, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Jobs {
		if s.Jobs[i].ID != id {
			continue
		}
		finished := now
		s.Jobs[i].Status = store.BeerSyncJobFailed
		s.Jobs[i].LastError = message
		s.Jobs[i].NextAttemptAt = nextAttemptAt
		s.Jobs[i].FinishedAt = &finished
		s.Jobs[i].UpdatedAt = now
		return nil
	}
	return nil
}

func (s *Store) GetBeerSyncJobs(limit int) ([]store.BeerSyncJob, error) {
	return s.GetBeerSyncJobsBetween(time.Time{}, time.Time{}, limit)
}

func (s *Store) GetBeerSyncJobsBetween(from time.Time, to time.Time, limit int) ([]store.BeerSyncJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		limit = 50
	}
	fromDay := time.Time{}
	toDay := time.Time{}
	if !from.IsZero() {
		fromDay = normalizeDay(from)
	}
	if !to.IsZero() {
		toDay = normalizeDay(to)
	}
	result := make([]store.BeerSyncJob, 0, len(s.Jobs))
	for _, job := range s.Jobs {
		day := normalizeDay(job.BusinessDate)
		if !fromDay.IsZero() && day.Before(fromDay) {
			continue
		}
		if !toDay.IsZero() && day.After(toDay) {
			continue
		}
		result = append(result, cloneJob(job))
	}
	sort.SliceStable(result, func(i, j int) bool {
		left, right := result[i], result[j]
		if !sameDay(left.BusinessDate, right.BusinessDate) {
			return normalizeDay(left.BusinessDate).After(normalizeDay(right.BusinessDate))
		}
		return left.ID > right.ID
	})
	if limit < len(result) {
		result = result[:limit]
	}
	return result, nil
}

func (s *Store) GetBeerSyncState() (*store.BeerSyncState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stateReady {
		s.State = store.BeerSyncState{ID: 1}
		s.stateReady = true
	}
	copied := cloneState(s.State)
	return &copied, nil
}

func (s *Store) SaveBeerSyncState(state *store.BeerSyncState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state == nil {
		return nil
	}
	copied := cloneState(*state)
	copied.ID = 1
	s.State = copied
	s.stateReady = true
	return nil
}

func (s *Store) WithBeerSyncLock(ctx context.Context, fn func() error) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	s.lockMu.Lock()
	if s.locked {
		s.lockMu.Unlock()
		return store.ErrBeerSyncLocked
	}
	s.locked = true
	s.lockMu.Unlock()
	defer func() {
		s.lockMu.Lock()
		s.locked = false
		s.lockMu.Unlock()
	}()
	return fn()
}
