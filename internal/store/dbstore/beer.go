package dbstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sjb_site/internal/format"
	"sjb_site/internal/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const beerSyncLockName = "sjb_beer_sync"

type BeerStore struct {
	db *gorm.DB
}

type BeerStoreParams struct {
	DB *gorm.DB
}

func NewBeerStore(params BeerStoreParams) *BeerStore {
	return &BeerStore{db: params.DB}
}

func normalizeBeerDay(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

func beerDayString(day time.Time) string {
	return normalizeBeerDay(day).Format("2006-01-02")
}

func (s *BeerStore) UpsertBeerAccounts(accounts []store.BeerAccount) error {
	if len(accounts) == 0 {
		return nil
	}
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "pos_client_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"debtor_number", "name", "is_shared", "is_beer", "balance_cents",
			"is_active", "last_seen_at", "updated_at",
		}),
	}).CreateInBatches(accounts, 200).Error
}

func (s *BeerStore) EnsureBeerPlaceholderAccount(posClientID int64) (*store.BeerAccount, error) {
	var account store.BeerAccount
	err := s.db.Where("pos_client_id = ?", posClientID).First(&account).Error
	if err == nil {
		return &account, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	account = store.BeerAccount{
		PosClientID: posClientID,
		Name:        fmt.Sprintf("POS-account %d", posClientID),
		IsShared:    false,
		IsBeer:      true,
		IsActive:    false,
		LastSeenAt:  time.Now(),
	}
	if err := s.db.Create(&account).Error; err != nil {
		// Another worker may have created the placeholder concurrently.
		var existing store.BeerAccount
		if lookupErr := s.db.Where("pos_client_id = ?", posClientID).First(&existing).Error; lookupErr == nil {
			return &existing, nil
		}
		return nil, err
	}
	return &account, nil
}

func (s *BeerStore) GetBeerAccountByID(id uint) (*store.BeerAccount, error) {
	var account store.BeerAccount
	err := s.db.Where("id = ?", id).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func (s *BeerStore) GetBeerAccountByDebtorNumber(debtorNumber uint) (*store.BeerAccount, error) {
	var account store.BeerAccount
	err := s.db.Where("debtor_number = ?", debtorNumber).Order("pos_client_id ASC").First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func (s *BeerStore) GetAllBeerAccounts() ([]store.BeerAccount, error) {
	var accounts []store.BeerAccount
	err := s.db.Order("debtor_number IS NULL, debtor_number ASC, name ASC").Find(&accounts).Error
	return accounts, err
}

func (s *BeerStore) GetBeerDebtorOwners() ([]store.BeerDebtorOwner, error) {
	owners := []store.BeerDebtorOwner{}

	type userRow struct {
		ID           uint
		DebtorNumber uint
		FirstName    string
		LastName     string
		Username     string
	}
	var users []userRow
	if err := s.db.Model(&store.User{}).
		Select("id, debtor_number, first_name, last_name, username").
		Where("debtor_number IS NOT NULL").
		Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		owners = append(owners, store.BeerDebtorOwner{
			DebtorNumber: user.DebtorNumber,
			Kind:         "user",
			ID:           user.ID,
			Name:         format.PersonNameOr(user.FirstName, user.LastName, user.Username),
		})
	}

	type groupRow struct {
		ID           uint
		DebtorNumber uint
		Name         string
		Prefix       string
	}
	var groups []groupRow
	if err := s.db.Model(&store.Group{}).
		Select("id, debtor_number, name, prefix").
		Where("debtor_number IS NOT NULL").
		Find(&groups).Error; err != nil {
		return nil, err
	}
	for _, group := range groups {
		owners = append(owners, store.BeerDebtorOwner{
			DebtorNumber: group.DebtorNumber,
			Kind:         "group",
			ID:           group.ID,
			Name:         format.GroupName(&store.Group{Name: group.Name, Prefix: group.Prefix}),
		})
	}

	return owners, nil
}

func (s *BeerStore) UpsertBeerArticles(articles []store.BeerArticle) error {
	if len(articles) == 0 {
		return nil
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "pos_article_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "updated_at"}),
	}).CreateInBatches(articles, 200).Error
}

func (s *BeerStore) GetBeerArticles() ([]store.BeerArticle, error) {
	var articles []store.BeerArticle
	err := s.db.Order("pos_article_id ASC").Find(&articles).Error
	return articles, err
}

// RefreshBeerTransactionArticleNames replaces fallback article names stored on
// historical transactions once the article catalog contains the article.
func (s *BeerStore) RefreshBeerTransactionArticleNames() (int64, error) {
	result := s.db.Exec(`
		UPDATE beer_transactions
		INNER JOIN beer_articles ON beer_articles.pos_article_id = beer_transactions.article_id
		SET beer_transactions.article_name = beer_articles.name
		WHERE beer_transactions.article_name = CONCAT('Artikel #', beer_transactions.article_id)
		   OR beer_transactions.article_name = ''
	`)
	return result.RowsAffected, result.Error
}

func (s *BeerStore) ReplaceBeerTransactionsForDay(businessDate time.Time, transactions []store.BeerTransaction) error {
	day := beerDayString(businessDate)
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("business_date = ?", day).Delete(&store.BeerTransaction{}).Error; err != nil {
			return err
		}
		if len(transactions) == 0 {
			return nil
		}
		return tx.CreateInBatches(transactions, 500).Error
	})
}

func (s *BeerStore) GetBeerTransactions(accountID uint, from time.Time, to time.Time, limit int, offset int) ([]store.BeerTransaction, int64, int64, error) {
	base := s.db.Model(&store.BeerTransaction{}).
		Where("business_date BETWEEN ? AND ?", beerDayString(from), beerDayString(to)).
		Where(`account_id IN (
			SELECT id FROM beer_accounts
			WHERE id = ? OR (
				debtor_number IS NOT NULL AND debtor_number = (
					SELECT debtor_number FROM beer_accounts WHERE id = ?
				)
			)
		)`, accountID, accountID)

	var summary struct {
		Count int64
		Total int64
	}
	if err := base.Session(&gorm.Session{}).
		Select("COUNT(*) AS count, CAST(COALESCE(SUM(amount_cents), 0) AS SIGNED) AS total").
		Scan(&summary).Error; err != nil {
		return nil, 0, 0, err
	}

	query := base.Session(&gorm.Session{}).
		Order("business_date ASC, ordered_at ASC, id ASC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}

	transactions := []store.BeerTransaction{}
	if err := query.Find(&transactions).Error; err != nil {
		return nil, 0, 0, err
	}
	return transactions, summary.Count, summary.Total, nil
}

func enqueueBeerSyncJob(tx *gorm.DB, businessDate time.Time, now time.Time, force bool) error {
	day := normalizeBeerDay(businessDate)
	dayString := beerDayString(day)

	var job store.BeerSyncJob
	err := tx.Where("business_date = ?", dayString).First(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&store.BeerSyncJob{
			BusinessDate:  day,
			Status:        store.BeerSyncJobPending,
			NextAttemptAt: now,
		}).Error
	}
	if err != nil {
		return err
	}
	if !force {
		return nil
	}

	return tx.Model(&store.BeerSyncJob{}).
		Where("id = ?", job.ID).
		Updates(map[string]any{
			"status":          store.BeerSyncJobPending,
			"attempts":        0,
			"last_error":      "",
			"next_attempt_at": now,
			"started_at":      nil,
			"finished_at":     nil,
		}).Error
}

func (s *BeerStore) EnqueueBeerSyncJob(businessDate time.Time, now time.Time, force bool) error {
	return enqueueBeerSyncJob(s.db, businessDate, now, force)
}

// QueueBeerSyncDays enqueues the selected kassadagen and marks the catalog for
// a background refresh. It deliberately does not call the POS API, so the
// admin request returns immediately.
func (s *BeerStore) QueueBeerSyncDays(days []time.Time, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, day := range days {
			if err := enqueueBeerSyncJob(tx, day, now, true); err != nil {
				return err
			}
		}
		var state store.BeerSyncState
		err := tx.First(&state, 1).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&store.BeerSyncState{ID: 1, CatalogRefreshPending: true}).Error
		}
		if err != nil {
			return err
		}
		return tx.Model(&store.BeerSyncState{}).
			Where("id = ?", 1).
			Update("catalog_refresh_pending", true).Error
	})
}

func (s *BeerStore) ClaimNextBeerSyncJob(now time.Time) (*store.BeerSyncJob, error) {
	var claimed *store.BeerSyncJob
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var job store.BeerSyncJob
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("status IN ? AND next_attempt_at <= ?", []string{store.BeerSyncJobPending, store.BeerSyncJobFailed}, now).
			Order("business_date ASC, id ASC").
			First(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		result := tx.Model(&store.BeerSyncJob{}).
			Where("id = ? AND status IN ?", job.ID, []string{store.BeerSyncJobPending, store.BeerSyncJobFailed}).
			Updates(map[string]any{
				"status":     store.BeerSyncJobRunning,
				"attempts":   job.Attempts + 1,
				"started_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		job.Status = store.BeerSyncJobRunning
		job.Attempts++
		job.StartedAt = &now
		claimed = &job
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (s *BeerStore) CompleteBeerSyncJob(id uint, now time.Time) error {
	return s.db.Model(&store.BeerSyncJob{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":      store.BeerSyncJobSucceeded,
			"last_error":  "",
			"finished_at": now,
		}).Error
}

func (s *BeerStore) FailBeerSyncJob(id uint, message string, nextAttemptAt time.Time, now time.Time) error {
	runes := []rune(message)
	if len(runes) > 2000 {
		message = string(runes[:2000])
	}
	return s.db.Model(&store.BeerSyncJob{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":          store.BeerSyncJobFailed,
			"last_error":      message,
			"next_attempt_at": nextAttemptAt,
			"finished_at":     now,
		}).Error
}

func (s *BeerStore) GetBeerSyncJobs(limit int) ([]store.BeerSyncJob, error) {
	return s.GetBeerSyncJobsBetween(time.Time{}, time.Time{}, limit)
}

func (s *BeerStore) GetBeerSyncJobsBetween(from time.Time, to time.Time, limit int) ([]store.BeerSyncJob, error) {
	if limit <= 0 {
		limit = 50
	}
	query := s.db.Order("business_date DESC, id DESC").Limit(limit)
	if !from.IsZero() {
		query = query.Where("business_date >= ?", beerDayString(from))
	}
	if !to.IsZero() {
		query = query.Where("business_date <= ?", beerDayString(to))
	}
	var jobs []store.BeerSyncJob
	err := query.Find(&jobs).Error
	return jobs, err
}

func (s *BeerStore) GetBeerSyncState() (*store.BeerSyncState, error) {
	var state store.BeerSyncState
	err := s.db.First(&state, 1).Error
	if err == nil {
		return &state, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	state = store.BeerSyncState{ID: 1}
	if err := s.db.Create(&state).Error; err != nil {
		var existing store.BeerSyncState
		if lookupErr := s.db.First(&existing, 1).Error; lookupErr == nil {
			return &existing, nil
		}
		return nil, err
	}
	return &state, nil
}

func (s *BeerStore) SaveBeerSyncState(state *store.BeerSyncState) error {
	if state == nil {
		return nil
	}
	state.ID = 1
	return s.db.Save(state).Error
}

func (s *BeerStore) WithBeerSyncLock(ctx context.Context, fn func() error) error {
	return s.db.WithContext(ctx).Connection(func(tx *gorm.DB) error {
		var lock struct {
			Acquired sql.NullInt64
		}
		if err := tx.Raw("SELECT GET_LOCK(?, 0) AS acquired", beerSyncLockName).Scan(&lock).Error; err != nil {
			return err
		}
		if !lock.Acquired.Valid || lock.Acquired.Int64 != 1 {
			return store.ErrBeerSyncLocked
		}
		defer func() {
			var released sql.NullInt64
			_ = tx.WithContext(context.Background()).Raw("SELECT RELEASE_LOCK(?) AS released", beerSyncLockName).Scan(&released).Error
		}()
		return fn()
	})
}
