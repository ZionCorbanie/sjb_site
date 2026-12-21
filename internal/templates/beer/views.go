package beer

import (
	"time"

	"sjb_site/internal/store"
)

type PresetLink struct {
	Label string
	Href  string
}

type GroupLink struct {
	Name       string
	Href       string
	HasAccount bool
}

// PageView is shared by the personal and group BEER pages.
type PageView struct {
	IsGroup         bool
	GroupName       string
	FilterAction    string
	ExportHref      string
	BackHref        string
	Account         *store.BeerAccount
	DebtorLabel     string
	LastSyncLabel   string
	LatestClosedDay string
	From            time.Time
	To              time.Time
	FromValue       string
	ToValue         string
	Transactions    []store.BeerTransaction
	TotalCount      int64
	TotalCents      int64
	DisplayLimit    int
	Presets         []PresetLink
	Groups          []GroupLink
	IsAdmin         bool
	Error           string
}
