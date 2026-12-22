package beer

import (
	"time"

	"sjb_site/internal/store"
)

type BeerOption struct {
	Value string
	Label string
}

type GroupLink struct {
	Value      string
	Name       string
	Href       string
	HasAccount bool
}

// PageView is shared by the personal and group BEER pages.
type PageView struct {
	IsGroup       bool
	SelectedBeer  string
	BeerOptions   []BeerOption
	FilterAction  string
	ExportHref    string
	Account       *store.BeerAccount
	LastSyncLabel string
	From          time.Time
	To            time.Time
	FromValue     string
	ToValue       string
	Transactions  []store.BeerTransaction
	TotalCount    int64
	TotalCents    int64
	DisplayLimit  int
	Error         string
}
