package store

import (
	"context"
	"errors"
	"time"
)

// ErrBeerSyncLocked is returned when another process is already synchronising
// POS data.
var ErrBeerSyncLocked = errors.New("beer sync is al bezig")

type BeerAccount struct {
	ID           uint              `gorm:"primaryKey" json:"id"`
	PosClientID  int64             `gorm:"not null;uniqueIndex" json:"pos_client_id"`
	DebtorNumber *uint             `gorm:"index" json:"debtor_number"`
	Name         string            `gorm:"type:varchar(255);not null" json:"name"`
	IsShared     bool              `gorm:"not null;default:false" json:"is_shared"`
	IsBeer       bool              `gorm:"not null;default:false" json:"is_beer"`
	BalanceCents int64             `gorm:"not null;default:0" json:"balance_cents"`
	IsActive     bool              `gorm:"not null;default:true" json:"is_active"`
	LastSeenAt   time.Time         `json:"last_seen_at"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Transactions []BeerTransaction `gorm:"foreignKey:AccountID;constraint:OnDelete:CASCADE" json:"-"`
}

type BeerArticle struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	PosArticleID int64     `gorm:"not null;uniqueIndex" json:"pos_article_id"`
	Name         string    `gorm:"type:varchar(255);not null" json:"name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type BeerTransaction struct {
	ID               uint        `gorm:"primaryKey" json:"id"`
	AccountID        uint        `gorm:"not null;index:idx_beer_tx_account_day,priority:1" json:"account_id"`
	Account          BeerAccount `gorm:"foreignKey:AccountID;constraint:OnDelete:CASCADE" json:"-"`
	PosTransactionID int64       `gorm:"not null" json:"pos_transaction_id"`
	PosOrderID       int64       `gorm:"not null" json:"pos_order_id"`
	PosItemID        int64       `gorm:"not null" json:"pos_item_id"`
	BusinessDate     time.Time   `gorm:"type:date;not null;index:idx_beer_tx_account_day,priority:2" json:"business_date"`
	OrderedAt        time.Time   `json:"ordered_at"`
	ArticleID        int64       `gorm:"not null" json:"article_id"`
	ArticleName      string      `gorm:"type:varchar(255);not null" json:"article_name"`
	Quantity         int         `gorm:"not null" json:"quantity"`
	SinglePriceCents int64       `gorm:"not null" json:"single_price_cents"`
	AmountCents      int64       `gorm:"not null" json:"amount_cents"`
	CreatedAt        time.Time   `json:"created_at"`
}

type BeerSyncJob struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	BusinessDate  time.Time  `gorm:"type:date;not null;uniqueIndex" json:"business_date"`
	Status        string     `gorm:"type:varchar(16);not null;index" json:"status"`
	Attempts      int        `gorm:"not null;default:0" json:"attempts"`
	LastError     string     `gorm:"type:text" json:"last_error"`
	NextAttemptAt time.Time  `gorm:"not null" json:"next_attempt_at"`
	StartedAt     *time.Time `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

const (
	BeerSyncJobPending   = "pending"
	BeerSyncJobRunning   = "running"
	BeerSyncJobSucceeded = "succeeded"
	BeerSyncJobFailed    = "failed"
)

type BeerSyncState struct {
	ID                    uint       `gorm:"primaryKey" json:"id"`
	LastAccountsSyncAt    *time.Time `json:"last_accounts_sync_at"`
	LastArticlesSyncAt    *time.Time `json:"last_articles_sync_at"`
	LastDailySyncAt       *time.Time `json:"last_daily_sync_at"`
	LastScheduledDate     string     `gorm:"type:varchar(10)" json:"last_scheduled_date"`
	LastError             string     `gorm:"type:text" json:"last_error"`
	CatalogRefreshPending bool       `gorm:"not null;default:false" json:"catalog_refresh_pending"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type BeerDebtorOwner struct {
	DebtorNumber uint
	Kind         string
	ID           uint
	Name         string
}

type BeerStore interface {
	UpsertBeerAccounts(accounts []BeerAccount) error
	EnsureBeerPlaceholderAccount(posClientID int64) (*BeerAccount, error)
	GetBeerAccountByID(id uint) (*BeerAccount, error)
	GetBeerAccountByDebtorNumber(debtorNumber uint) (*BeerAccount, error)
	GetAllBeerAccounts() ([]BeerAccount, error)
	GetBeerDebtorOwners() ([]BeerDebtorOwner, error)

	UpsertBeerArticles(articles []BeerArticle) error
	GetBeerArticles() ([]BeerArticle, error)
	RefreshBeerTransactionArticleNames() (int64, error)

	ReplaceBeerTransactionsForDay(businessDate time.Time, transactions []BeerTransaction) error
	GetBeerTransactions(accountID uint, from time.Time, to time.Time, limit int, offset int) ([]BeerTransaction, int64, int64, error)

	EnqueueBeerSyncJob(businessDate time.Time, now time.Time, force bool) error
	QueueBeerSyncDays(days []time.Time, now time.Time) error
	ClaimNextBeerSyncJob(now time.Time) (*BeerSyncJob, error)
	CompleteBeerSyncJob(id uint, now time.Time) error
	FailBeerSyncJob(id uint, message string, nextAttemptAt time.Time, now time.Time) error
	GetBeerSyncJobs(limit int) ([]BeerSyncJob, error)
	GetBeerSyncJobsBetween(from time.Time, to time.Time, limit int) ([]BeerSyncJob, error)
	GetBeerSyncState() (*BeerSyncState, error)
	SaveBeerSyncState(state *BeerSyncState) error
	WithBeerSyncLock(ctx context.Context, fn func() error) error
}
