package admin

import (
	"fmt"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

type BeerAccountRow struct {
	Account       store.BeerAccount
	DebtorLabel   string
	BalanceLabel  string
	LastSeenLabel string
	TypeLabel     string
	OwnerName     string
	OwnerHref     string
	Mapped        bool
}

type BeerJobRow struct {
	Job           store.BeerSyncJob
	DayLabel      string
	StatusLabel   string
	StartedLabel  string
	FinishedLabel string
	NextLabel     string
	Error         string
}

type BeerAdminView struct {
	Configured       bool
	Notice           string
	Error            string
	Accounts         []BeerAccountRow
	Jobs             []BeerJobRow
	AccountCount     int
	MappedCount      int
	UnmappedCount    int
	ActiveCount      int
	LastAccountsSync string
	LastArticlesSync string
	LastDailySync    string
	LastError        string
	LatestClosedDay  string
	BackfillFrom     string
	BackfillTo       string
	SyncDay          string
}

func NewBeerAdminView(
	accounts []store.BeerAccount,
	owners []store.BeerDebtorOwner,
	jobs []store.BeerSyncJob,
	state *store.BeerSyncState,
	configured bool,
	now time.Time,
) BeerAdminView {
	ownerByDebtor := make(map[uint]store.BeerDebtorOwner, len(owners))
	for _, owner := range owners {
		ownerByDebtor[owner.DebtorNumber] = owner
	}

	view := BeerAdminView{
		Configured:      configured,
		AccountCount:    len(accounts),
		LatestClosedDay: beerdomain.LatestClosedDay(now).Format("02-01-2006"),
		BackfillTo:      beerdomain.LatestClosedDay(now).Format("2006-01-02"),
		BackfillFrom:    beerdomain.LatestClosedDay(now).AddDate(0, -6, 0).Format("2006-01-02"),
		SyncDay:         beerdomain.LatestClosedDay(now).Format("2006-01-02"),
	}
	if state != nil {
		view.LastAccountsSync = syncTimeLabel(state.LastAccountsSyncAt)
		view.LastArticlesSync = syncTimeLabel(state.LastArticlesSyncAt)
		view.LastDailySync = syncTimeLabel(state.LastDailySyncAt)
		view.LastError = state.LastError
	}

	for _, account := range accounts {
		row := BeerAccountRow{
			Account:      account,
			DebtorLabel:  "Onbekend",
			BalanceLabel: format.EuroCents(account.BalanceCents),
			TypeLabel:    beerAccountTypeLabel(account),
		}
		if !account.LastSeenAt.IsZero() {
			row.LastSeenLabel = account.LastSeenAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
		}
		if account.DebtorNumber != nil {
			row.DebtorLabel = fmt.Sprintf("%d", *account.DebtorNumber)
			if owner, ok := ownerByDebtor[*account.DebtorNumber]; ok {
				row.Mapped = true
				row.OwnerName = owner.Name
				if owner.Kind == "group" {
					row.OwnerHref = fmt.Sprintf("/admin/groepen/%d", owner.ID)
				} else {
					row.OwnerHref = fmt.Sprintf("/admin/leden/%d", owner.ID)
				}
			}
		}
		if row.Mapped {
			view.MappedCount++
		} else {
			view.UnmappedCount++
		}
		if account.IsActive {
			view.ActiveCount++
		}
		view.Accounts = append(view.Accounts, row)
	}

	for _, job := range jobs {
		row := BeerJobRow{
			Job:         job,
			DayLabel:    job.BusinessDate.Format("02-01-2006"),
			StatusLabel: beerJobStatusLabel(job.Status),
			Error:       format.Truncate(job.LastError, 160),
		}
		if job.StartedAt != nil && !job.StartedAt.IsZero() {
			row.StartedLabel = job.StartedAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
		}
		if job.FinishedAt != nil && !job.FinishedAt.IsZero() {
			row.FinishedLabel = job.FinishedAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
		}
		if job.Status == store.BeerSyncJobFailed && !job.NextAttemptAt.IsZero() {
			row.NextLabel = job.NextAttemptAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
		}
		view.Jobs = append(view.Jobs, row)
	}

	return view
}

func syncTimeLabel(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "Nog niet"
	}
	return value.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
}

func beerAccountTypeLabel(account store.BeerAccount) string {
	if account.IsShared || account.IsBeer {
		return "BEER / gedeeld"
	}
	return "Persoonlijk"
}

func beerJobStatusLabel(status string) string {
	switch status {
	case store.BeerSyncJobPending:
		return "Wachtrij"
	case store.BeerSyncJobRunning:
		return "Bezig"
	case store.BeerSyncJobSucceeded:
		return "Voltooid"
	case store.BeerSyncJobFailed:
		return "Mislukt"
	default:
		return status
	}
}
