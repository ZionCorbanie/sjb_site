package admin

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/format"
	"sjb_site/internal/store"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"
)

const (
	beerMappingLinked   = "linked"
	beerMappingUnlinked = "unlinked"
)

type BeerAccountRow struct {
	Account      store.BeerAccount
	DebtorLabel  string
	BalanceLabel string
	TypeLabel    string
	OwnerName    string
	OwnerHref    string
	Mapped       bool
}

type BeerGroupPickerOption struct {
	Group         store.Group
	TypeLabel     string
	DebtorLabel   string
	MatchesDebtor bool
}

type BeerGroupPickerView struct {
	AccountID   uint
	AccountName string
	DebtorLabel string
	Query       string
	Groups      []BeerGroupPickerOption
	Error       string
}

func (v BeerGroupPickerView) ResultCountLabel() string {
	if len(v.Groups) == 1 {
		return "1 groep gevonden"
	}
	return fmt.Sprintf("%d groepen gevonden", len(v.Groups))
}

func NewBeerGroupPickerView(account store.BeerAccount, groups []store.Group, query string) BeerGroupPickerView {
	view := BeerGroupPickerView{
		AccountID:   account.ID,
		AccountName: account.Name,
		Query:       strings.TrimSpace(query),
	}
	if view.AccountName == "" {
		view.AccountName = "Onbekend account"
	}
	if account.DebtorNumber != nil {
		view.DebtorLabel = fmt.Sprintf("%d", *account.DebtorNumber)
	}

	needle := strings.ToLower(view.Query)
	for _, group := range groups {
		if needle != "" && !strings.Contains(strings.ToLower(group.Name), needle) {
			continue
		}
		option := BeerGroupPickerOption{
			Group:     group,
			TypeLabel: webalmanaktemplates.GroupTypeLabel(group.GroupType),
		}
		if !group.IsPubliclyVisible() {
			option.TypeLabel += " · verborgen"
		}
		if group.DebtorNumber != nil {
			option.DebtorLabel = fmt.Sprintf("Debiteurnummer %d", *group.DebtorNumber)
			if account.DebtorNumber != nil && *group.DebtorNumber == *account.DebtorNumber {
				option.DebtorLabel += " (huidige koppeling)"
				option.MatchesDebtor = true
			}
		} else {
			option.DebtorLabel = "Nog geen debiteurnummer"
		}
		view.Groups = append(view.Groups, option)
	}
	sort.SliceStable(view.Groups, func(i, j int) bool {
		left := strings.ToLower(view.Groups[i].Group.Name)
		right := strings.ToLower(view.Groups[j].Group.Name)
		if left == right {
			return view.Groups[i].Group.ID < view.Groups[j].Group.ID
		}
		return left < right
	})
	return view
}

type BeerJobRow struct {
	Job          store.BeerSyncJob
	DayLabel     string
	StatusLabel  string
	StartedLabel string
	NextLabel    string
	Error        string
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
	Query            string
	MappingFilter    string
	JobFrom          string
	JobTo            string
	JobRangeActive   bool
	JobRangeError    string
	SyncFrom         string
	SyncTo           string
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

	latestClosed := beerdomain.LatestClosedDay(now)
	view := BeerAdminView{
		Configured:   configured,
		AccountCount: len(accounts),
		SyncFrom:     beerdomain.FormatDate(latestClosed.AddDate(0, 0, -6)),
		SyncTo:       beerdomain.FormatDate(latestClosed),
		SyncDay:      beerdomain.FormatDate(latestClosed),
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
			DayLabel:    beerdomain.FormatDisplayDate(job.BusinessDate),
			StatusLabel: beerJobStatusLabel(job.Status),
			Error:       format.Truncate(job.LastError, 160),
		}
		if job.StartedAt != nil && !job.StartedAt.IsZero() {
			row.StartedLabel = job.StartedAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
		}
		if job.Status == store.BeerSyncJobFailed && !job.NextAttemptAt.IsZero() {
			row.NextLabel = job.NextAttemptAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
		}
		view.Jobs = append(view.Jobs, row)
	}

	return view
}

// ApplyAccountFilter filters the visible kassa-accounts by name/debtor number
// and linking state while keeping the summary counts based on all accounts.
func (v *BeerAdminView) ApplyAccountFilter(query string, mapping string) {
	v.Query = strings.TrimSpace(query)
	v.MappingFilter = normalizeBeerMappingFilter(mapping)
	if v.Query == "" && v.MappingFilter == "" {
		return
	}
	needle := strings.ToLower(v.Query)
	filtered := make([]BeerAccountRow, 0, len(v.Accounts))
	for _, row := range v.Accounts {
		if v.MappingFilter == beerMappingLinked && !row.Mapped {
			continue
		}
		if v.MappingFilter == beerMappingUnlinked && row.Mapped {
			continue
		}
		if needle != "" {
			haystack := strings.ToLower(row.Account.Name + " " + row.DebtorLabel + " " + row.OwnerName)
			if !strings.Contains(haystack, needle) {
				continue
			}
		}
		filtered = append(filtered, row)
	}
	v.Accounts = filtered
}

func (v BeerAdminView) HasAccountFilter() bool {
	return v.Query != "" || v.MappingFilter != ""
}

func (v BeerAdminView) JobsAllHref() string {
	values := url.Values{}
	if v.Query != "" {
		values.Set("q", v.Query)
	}
	if v.MappingFilter != "" {
		values.Set("mapping", v.MappingFilter)
	}
	values.Set("job_from", "")
	values.Set("job_to", "")
	return "/admin/pas?" + values.Encode()
}

func (v BeerAdminView) AccountsAllHref() string {
	values := url.Values{}
	values.Set("job_from", v.JobFrom)
	values.Set("job_to", v.JobTo)
	return "/admin/pas?" + values.Encode()
}

func normalizeBeerMappingFilter(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case beerMappingLinked:
		return beerMappingLinked
	case beerMappingUnlinked:
		return beerMappingUnlinked
	default:
		return ""
	}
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
