package beer

import (
	"context"
	"errors"
	"time"
)

var (
	ErrPOSNotConfigured = errors.New("POS-koppeling is niet geconfigureerd")
	ErrBeerSyncRunning  = errors.New("BEER-sync is al bezig")
)

const (
	defaultPOSHTTPTimeout = 2 * time.Minute
	maxPOSResponseSize    = 128 << 20
)

type POSClient struct {
	ID              int64
	Number          uint
	Name            string
	AccountBalance  float64
	IsSharedAccount bool
	IsActive        bool
}

type POSArticle struct {
	ID   int64
	Name string
}

type POSTurnoverLine struct {
	TransactionID int64
	OrderID       int64
	ItemID        int64
	ClientID      int64
	ArticleID     int64
	Quantity      int
	SinglePrice   float64
	Price         float64
	OrderedAt     time.Time
}

// POS is the external point-of-sale interface. All methods are read-only; the
// website never writes to the POS.
type POS interface {
	GetClients(ctx context.Context) ([]POSClient, error)
	GetArticles(ctx context.Context) ([]POSArticle, error)
	GetTurnoverLines(ctx context.Context, from time.Time, till time.Time, onlyPaid bool) ([]POSTurnoverLine, error)
}
