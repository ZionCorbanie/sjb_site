package beer

import (
	"time"

	"sjb_site/internal/store"
)

const (
	ViewModeSummary = "samenvatting"
	ViewModeTable   = "tabel"
)

type BeerOption struct {
	Value string
	Label string
}

type ViewOption struct {
	Value string
	Label string
}

type GroupLink struct {
	Value      string
	Name       string
	Href       string
	HasAccount bool
}

type ArticleQuantity struct {
	Name           string
	Quantity       int
	UnitPriceCents int64
	TotalCents     int64
}

type DaySummary struct {
	Date       time.Time
	DateLabel  string
	Articles   []ArticleQuantity
	TotalCents int64
}

// PageView is shared by the personal and group BEER pages.
type PageView struct {
	IsGroup       bool
	SelectedBeer  string
	BeerOptions   []BeerOption
	ViewMode      string
	ViewOptions   []ViewOption
	FilterAction  string
	ExportHref    string
	Account       *store.BeerAccount
	LastSyncLabel string
	From          time.Time
	To            time.Time
	FromValue     string
	ToValue       string
	Transactions  []store.BeerTransaction
	DaySummaries  []DaySummary
	TotalCount    int64
	TotalCents    int64
	DisplayLimit  int
	Error         string
}
