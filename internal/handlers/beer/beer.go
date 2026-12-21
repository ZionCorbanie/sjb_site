package beer

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/format"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	beertemplates "sjb_site/internal/templates/beer"
	pagetemplates "sjb_site/internal/templates/pages"

	"github.com/go-chi/chi/v5"
)

const (
	defaultRangeDays = 30
	displayLimit     = 500
)

type MemberHandler struct {
	beerStore      store.BeerStore
	groupStore     store.GroupStore
	groupUserStore store.GroupUserStore
	now            func() time.Time
}

type MemberHandlerParams struct {
	BeerStore      store.BeerStore
	GroupStore     store.GroupStore
	GroupUserStore store.GroupUserStore
	Now            func() time.Time
}

func NewMemberHandler(params MemberHandlerParams) *MemberHandler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &MemberHandler{
		beerStore:      params.BeerStore,
		groupStore:     params.GroupStore,
		groupUserStore: params.GroupUserStore,
		now:            now,
	}
}

func (h *MemberHandler) Personal(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	account, err := h.accountForDebtor(user.DebtorNumber)
	if err != nil {
		http.Error(w, "Error getting BEER account", http.StatusInternalServerError)
		return
	}
	groups, err := h.personalGroups(r, user)
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}

	from, to, rangeErr := parseDateRange(r, h.now())
	view, err := h.buildView(r, account, from, to, pageOptions{
		filterAction: "/leden/beer-en-pas",
		exportBase:   "/leden/beer-en-pas/export.csv",
		groups:       groups,
		isAdmin:      middleware.IsAdmin(r.Context()),
	})
	if err != nil {
		http.Error(w, "Error getting BEER transactions", http.StatusInternalServerError)
		return
	}
	if rangeErr != nil {
		view.Error = rangeErr.Error()
	}
	handlers.RenderTemplate(w, r, pagetemplates.MemberBeerEnPasPage(view))
}

func (h *MemberHandler) Group(w http.ResponseWriter, r *http.Request) {
	group, ok := h.authorizedGroup(w, r)
	if !ok {
		return
	}

	account, err := h.accountForDebtor(group.DebtorNumber)
	if err != nil {
		http.Error(w, "Error getting BEER account", http.StatusInternalServerError)
		return
	}

	from, to, rangeErr := parseDateRange(r, h.now())
	base := fmt.Sprintf("/leden/beer-en-pas/groep/%d", group.ID)
	view, err := h.buildView(r, account, from, to, pageOptions{
		isGroup:      true,
		groupName:    format.GroupName(group),
		filterAction: base,
		exportBase:   base + "/export.csv",
		backHref:     "/leden/beer-en-pas",
	})
	if err != nil {
		http.Error(w, "Error getting BEER transactions", http.StatusInternalServerError)
		return
	}
	if rangeErr != nil {
		view.Error = rangeErr.Error()
	}
	handlers.RenderTemplate(w, r, beertemplates.GroupBeerPage(view))
}

func (h *MemberHandler) ExportPersonalCSV(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	account, err := h.accountForDebtor(user.DebtorNumber)
	if err != nil {
		http.Error(w, "Error getting BEER account", http.StatusInternalServerError)
		return
	}
	if account == nil {
		http.Error(w, "Geen BEER-account gevonden", http.StatusNotFound)
		return
	}
	from, to, err := parseDateRange(r, h.now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	identifier := strings.TrimSpace(user.Username)
	if identifier == "" {
		identifier = fmt.Sprintf("lid-%d", user.ID)
	}
	h.exportCSV(w, r, account.ID, from, to, identifier)
}

func (h *MemberHandler) ExportGroupCSV(w http.ResponseWriter, r *http.Request) {
	group, ok := h.authorizedGroup(w, r)
	if !ok {
		return
	}
	account, err := h.accountForDebtor(group.DebtorNumber)
	if err != nil {
		http.Error(w, "Error getting BEER account", http.StatusInternalServerError)
		return
	}
	if account == nil {
		http.Error(w, "Geen BEER-account gevonden", http.StatusNotFound)
		return
	}
	from, to, err := parseDateRange(r, h.now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	identifier := fmt.Sprintf("groep-%d-%s", group.ID, format.GroupName(group))
	h.exportCSV(w, r, account.ID, from, to, identifier)
}

func (h *MemberHandler) exportCSV(w http.ResponseWriter, r *http.Request, accountID uint, from time.Time, to time.Time, identifier string) {
	transactions, _, _, err := h.beerStore.GetBeerTransactions(accountID, from, to, 0, 0)
	if err != nil {
		http.Error(w, "Error getting BEER transactions", http.StatusInternalServerError)
		return
	}
	filename := beerdomain.CSVFilename(identifier, from, to)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if err := beerdomain.WriteTransactionsCSV(w, transactions); err != nil {
		return
	}
}

func (h *MemberHandler) authorizedGroup(w http.ResponseWriter, r *http.Request) (*store.Group, bool) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return nil, false
	}
	groupID, err := strconv.ParseUint(chi.URLParam(r, "groupId"), 10, 64)
	if err != nil || groupID == 0 {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return nil, false
	}
	group, err := h.groupStore.GetGroup(strconv.FormatUint(groupID, 10))
	if err != nil || group == nil {
		http.Error(w, "Groep niet gevonden", http.StatusNotFound)
		return nil, false
	}
	if middleware.IsAdmin(r.Context()) {
		return group, true
	}
	allowed, err := h.groupUserStore.IsGroupTreasurer(group.ID, user.ID)
	if err != nil {
		http.Error(w, "Error checking group access", http.StatusInternalServerError)
		return nil, false
	}
	if !allowed {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return nil, false
	}
	return group, true
}

func (h *MemberHandler) accountForDebtor(debtorNumber *uint) (*store.BeerAccount, error) {
	if debtorNumber == nil || *debtorNumber == 0 {
		return nil, nil
	}
	return h.beerStore.GetBeerAccountByDebtorNumber(*debtorNumber)
}

type pageOptions struct {
	isGroup      bool
	groupName    string
	filterAction string
	exportBase   string
	backHref     string
	groups       []beertemplates.GroupLink
	isAdmin      bool
}

func (h *MemberHandler) buildView(r *http.Request, account *store.BeerAccount, from time.Time, to time.Time, options pageOptions) (beertemplates.PageView, error) {
	now := h.now()
	latestClosed := beerdomain.LatestClosedDay(now)
	view := beertemplates.PageView{
		IsGroup:         options.isGroup,
		GroupName:       options.groupName,
		FilterAction:    options.filterAction,
		ExportHref:      hrefWithRange(options.exportBase, from, to),
		BackHref:        options.backHref,
		Account:         account,
		From:            from,
		To:              to,
		FromValue:       beerdomain.FormatDisplayDate(from),
		ToValue:         beerdomain.FormatDisplayDate(to),
		LatestClosedDay: beerdomain.FormatDisplayDate(latestClosed),
		DisplayLimit:    displayLimit,
		Presets:         rangePresets(options.filterAction, latestClosed),
		Groups:          options.groups,
		IsAdmin:         options.isAdmin,
	}
	if account == nil {
		return view, nil
	}

	transactions, count, total, err := h.beerStore.GetBeerTransactions(account.ID, from, to, displayLimit, 0)
	if err != nil {
		return beertemplates.PageView{}, err
	}
	view.Transactions = transactions
	view.TotalCount = count
	view.TotalCents = total
	if account.DebtorNumber != nil {
		view.DebtorLabel = strconv.FormatUint(uint64(*account.DebtorNumber), 10)
	} else {
		view.DebtorLabel = "Onbekend"
	}
	if account.UpdatedAt.IsZero() {
		view.LastSyncLabel = "Nog niet"
	} else {
		view.LastSyncLabel = account.UpdatedAt.In(beerdomain.Amsterdam()).Format("02-01-2006 15:04")
	}
	return view, nil
}

func parseDateRange(r *http.Request, now time.Time) (time.Time, time.Time, error) {
	latestClosed := beerdomain.LatestClosedDay(now)
	defaultFrom := latestClosed.AddDate(0, 0, -(defaultRangeDays - 1))
	defaultTo := latestClosed
	from, to := defaultFrom, defaultTo

	fromRaw := strings.TrimSpace(r.URL.Query().Get("from"))
	toRaw := strings.TrimSpace(r.URL.Query().Get("to"))
	if fromRaw != "" {
		parsed, err := beerdomain.ParseInputDate(fromRaw)
		if err != nil {
			return defaultFrom, defaultTo, errors.New("Kies een geldige startdatum.")
		}
		from = parsed
	}
	if toRaw != "" {
		parsed, err := beerdomain.ParseInputDate(toRaw)
		if err != nil {
			return defaultFrom, defaultTo, errors.New("Kies een geldige einddatum.")
		}
		to = parsed
	}
	if to.Before(from) {
		return defaultFrom, defaultTo, errors.New("De einddatum mag niet voor de startdatum liggen.")
	}
	return from, to, nil
}

func hrefWithRange(base string, from time.Time, to time.Time) string {
	values := url.Values{}
	values.Set("from", beerdomain.FormatDate(from))
	values.Set("to", beerdomain.FormatDate(to))
	return base + "?" + values.Encode()
}

func rangePresets(action string, latestClosed time.Time) []beertemplates.PresetLink {
	monthStart := time.Date(latestClosed.Year(), latestClosed.Month(), 1, 0, 0, 0, 0, time.UTC)
	yearStart := time.Date(latestClosed.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	allStart := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	return []beertemplates.PresetLink{
		{Label: "Laatste 30 dagen", Href: hrefWithRange(action, latestClosed.AddDate(0, 0, -(defaultRangeDays-1)), latestClosed)},
		{Label: "Deze maand", Href: hrefWithRange(action, monthStart, latestClosed)},
		{Label: "Dit jaar", Href: hrefWithRange(action, yearStart, latestClosed)},
		{Label: "Alles", Href: hrefWithRange(action, allStart, latestClosed)},
	}
}

func (h *MemberHandler) personalGroups(r *http.Request, user *store.User) ([]beertemplates.GroupLink, error) {
	groupUsers, err := h.groupUserStore.GetGroupUserByUser(strconv.FormatUint(uint64(user.ID), 10))
	if err != nil {
		return nil, err
	}
	seen := map[uint]bool{}
	links := []beertemplates.GroupLink{}
	add := func(group store.Group) {
		if group.ID == 0 || seen[group.ID] {
			return
		}
		seen[group.ID] = true
		links = append(links, beertemplates.GroupLink{
			Name:       format.GroupName(&group),
			Href:       fmt.Sprintf("/leden/beer-en-pas/groep/%d", group.ID),
			HasAccount: group.DebtorNumber != nil && *group.DebtorNumber != 0,
		})
	}
	if groupUsers != nil {
		for _, membership := range *groupUsers {
			if membership.Function == "penningmeester" && membership.Status == "lid" {
				add(membership.Group)
			}
		}
	}
	if middleware.IsAdmin(r.Context()) {
		groups, err := h.groupStore.GetAllGroups()
		if err != nil {
			return nil, err
		}
		if groups != nil {
			for _, group := range *groups {
				if group.DebtorNumber != nil && *group.DebtorNumber != 0 {
					add(group)
				}
			}
		}
	}
	sort.Slice(links, func(i, j int) bool { return links[i].Name < links[j].Name })
	return links, nil
}
