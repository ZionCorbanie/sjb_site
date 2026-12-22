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
	"unicode"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/format"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	beertemplates "sjb_site/internal/templates/beer"
	pagetemplates "sjb_site/internal/templates/pages"

	"github.com/go-chi/chi/v5"
	"github.com/goodsign/monday"
)

const (
	defaultRangeDays     = 30
	displayLimit         = 500
	personalBeerValue    = "persoonlijk"
	groupBeerValuePrefix = "groep-"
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

	selection, ok := h.selectionFromQuery(w, r)
	if !ok {
		return
	}
	h.renderMemberBeer(w, r, user, selection)
}

func (h *MemberHandler) Group(w http.ResponseWriter, r *http.Request) {
	group, ok := h.authorizedGroup(w, r)
	if !ok {
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	h.renderMemberBeer(w, r, user, beerSelection{
		Value:   groupBeerValue(group.ID),
		Group:   group,
		IsGroup: true,
	})
}

type beerSelection struct {
	Value   string
	Group   *store.Group
	IsGroup bool
}

func groupBeerValue(groupID uint) string {
	return fmt.Sprintf("%s%d", groupBeerValuePrefix, groupID)
}

func (h *MemberHandler) selectionFromQuery(w http.ResponseWriter, r *http.Request) (beerSelection, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("beer"))
	if raw == "" || raw == personalBeerValue {
		return beerSelection{Value: personalBeerValue}, true
	}
	if !strings.HasPrefix(raw, groupBeerValuePrefix) {
		http.Error(w, "Ongeldige BEER-selectie", http.StatusBadRequest)
		return beerSelection{}, false
	}
	groupID, err := strconv.ParseUint(strings.TrimPrefix(raw, groupBeerValuePrefix), 10, 64)
	if err != nil || groupID == 0 {
		http.Error(w, "Ongeldige BEER-selectie", http.StatusBadRequest)
		return beerSelection{}, false
	}
	group, status, message := h.authorizeGroup(r, uint(groupID))
	if status != 0 {
		http.Error(w, message, status)
		return beerSelection{}, false
	}
	return beerSelection{
		Value:   groupBeerValue(group.ID),
		Group:   group,
		IsGroup: true,
	}, true
}

func (h *MemberHandler) renderMemberBeer(w http.ResponseWriter, r *http.Request, user *store.User, selection beerSelection) {
	groups, err := h.personalGroups(r, user)
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	options := []beertemplates.BeerOption{{Value: personalBeerValue, Label: "Persoonlijke Pas"}}
	hasSelection := selection.Value == personalBeerValue
	for _, group := range groups {
		options = append(options, beertemplates.BeerOption{Value: group.Value, Label: group.Name})
		if group.Value == selection.Value {
			hasSelection = true
		}
	}
	if !hasSelection && selection.Group != nil {
		options = append(options, beertemplates.BeerOption{Value: selection.Value, Label: format.GroupName(selection.Group)})
	}
	if len(options) > 1 {
		sort.SliceStable(options[1:], func(i, j int) bool {
			return strings.ToLower(options[i+1].Label) < strings.ToLower(options[j+1].Label)
		})
	}

	var account *store.BeerAccount
	exportBase := "/leden/beer-en-pas/export.csv"
	if selection.IsGroup {
		account, err = h.accountForDebtor(selection.Group.DebtorNumber)
		exportBase = fmt.Sprintf("/leden/beer-en-pas/groep/%d/export.csv", selection.Group.ID)
	} else {
		account, err = h.accountForDebtor(user.DebtorNumber)
	}
	if err != nil {
		http.Error(w, "Error getting BEER account", http.StatusInternalServerError)
		return
	}

	from, to, rangeErr := parseDateRange(r, h.now())
	view, err := h.buildView(r, account, from, to, pageOptions{
		isGroup:      selection.IsGroup,
		filterAction: "/leden/beer-en-pas",
		exportBase:   exportBase,
		viewMode:     parseBeerViewMode(r.URL.Query().Get("weergave")),
	})
	if err != nil {
		http.Error(w, "Error getting BEER transactions", http.StatusInternalServerError)
		return
	}
	view.SelectedBeer = selection.Value
	view.BeerOptions = options
	if rangeErr != nil {
		view.Error = rangeErr.Error()
	}
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, beertemplates.BeerResults(view))
		return
	}
	handlers.RenderTemplate(w, r, pagetemplates.MemberBeerEnPasPage(view))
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
	if middleware.GetUser(r.Context()) == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return nil, false
	}
	groupID, err := strconv.ParseUint(chi.URLParam(r, "groupId"), 10, 64)
	if err != nil || groupID == 0 {
		http.Error(w, "Ongeldige groep", http.StatusBadRequest)
		return nil, false
	}
	group, status, message := h.authorizeGroup(r, uint(groupID))
	if status != 0 {
		http.Error(w, message, status)
		return nil, false
	}
	return group, true
}

func (h *MemberHandler) authorizeGroup(r *http.Request, groupID uint) (*store.Group, int, string) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		return nil, http.StatusUnauthorized, "Not authorized"
	}
	group, err := h.groupStore.GetGroup(strconv.FormatUint(uint64(groupID), 10))
	if err != nil || group == nil {
		return nil, http.StatusNotFound, "Groep niet gevonden"
	}
	if middleware.IsAdmin(r.Context()) {
		return group, 0, ""
	}
	allowed, err := h.groupUserStore.IsGroupTreasurer(group.ID, user.ID)
	if err != nil {
		return nil, http.StatusInternalServerError, "Error checking group access"
	}
	if !allowed {
		return nil, http.StatusForbidden, "Forbidden"
	}
	return group, 0, ""
}

func (h *MemberHandler) accountForDebtor(debtorNumber *uint) (*store.BeerAccount, error) {
	if debtorNumber == nil || *debtorNumber == 0 {
		return nil, nil
	}
	return h.beerStore.GetBeerAccountByDebtorNumber(*debtorNumber)
}

type pageOptions struct {
	isGroup      bool
	filterAction string
	exportBase   string
	viewMode     string
}

func parseBeerViewMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), beertemplates.ViewModeTable) {
		return beertemplates.ViewModeTable
	}
	return beertemplates.ViewModeSummary
}

func beerViewOptions() []beertemplates.ViewOption {
	return []beertemplates.ViewOption{
		{Value: beertemplates.ViewModeSummary, Label: "Samenvatting per kassadag"},
		{Value: beertemplates.ViewModeTable, Label: "Tabel"},
	}
}

func summarizeTransactionsByDay(transactions []store.BeerTransaction) []beertemplates.DaySummary {
	type articleAggregate struct {
		quantity       int
		unitPriceCents int64
		totalCents     int64
	}
	type dayAggregate struct {
		date       time.Time
		articles   map[string]*articleAggregate
		totalCents int64
	}
	order := []string{}
	days := make(map[string]*dayAggregate)
	for _, transaction := range transactions {
		day := beerdomain.NormalizeDate(transaction.BusinessDate)
		key := beerdomain.FormatDate(day)
		dayAgg, ok := days[key]
		if !ok {
			dayAgg = &dayAggregate{date: day, articles: map[string]*articleAggregate{}}
			days[key] = dayAgg
			order = append(order, key)
		}
		name := strings.TrimSpace(transaction.ArticleName)
		if name == "" {
			name = "Onbekend artikel"
		}
		article, ok := dayAgg.articles[name]
		if !ok {
			article = &articleAggregate{unitPriceCents: transaction.SinglePriceCents}
			dayAgg.articles[name] = article
		} else if article.unitPriceCents == 0 && transaction.SinglePriceCents != 0 {
			article.unitPriceCents = transaction.SinglePriceCents
		}
		article.quantity += transaction.Quantity
		article.totalCents += transaction.AmountCents
		dayAgg.totalCents += transaction.AmountCents
	}
	sort.Strings(order)

	summaries := make([]beertemplates.DaySummary, 0, len(order))
	for _, key := range order {
		dayAgg := days[key]
		articles := make([]beertemplates.ArticleQuantity, 0, len(dayAgg.articles))
		for name, aggregate := range dayAgg.articles {
			if aggregate.quantity == 0 && aggregate.totalCents == 0 {
				continue
			}
			articles = append(articles, beertemplates.ArticleQuantity{
				Name:           name,
				Quantity:       aggregate.quantity,
				UnitPriceCents: aggregate.unitPriceCents,
				TotalCents:     aggregate.totalCents,
			})
		}
		if len(articles) == 0 {
			continue
		}
		sort.Slice(articles, func(i, j int) bool {
			if articles[i].Quantity != articles[j].Quantity {
				return articles[i].Quantity > articles[j].Quantity
			}
			return strings.ToLower(articles[i].Name) < strings.ToLower(articles[j].Name)
		})
		summaries = append(summaries, beertemplates.DaySummary{
			Date:       dayAgg.date,
			DateLabel:  formatDaySummaryLabel(dayAgg.date),
			Articles:   articles,
			TotalCents: dayAgg.totalCents,
		})
	}
	return summaries
}

func formatDaySummaryLabel(day time.Time) string {
	parts := strings.Fields(monday.Format(day, "Monday 2 January 2006", monday.LocaleNlNL))
	for i, part := range parts {
		runes := []rune(part)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			parts[i] = string(runes)
		}
	}
	return strings.Join(parts, " ")
}

func (h *MemberHandler) buildView(r *http.Request, account *store.BeerAccount, from time.Time, to time.Time, options pageOptions) (beertemplates.PageView, error) {
	viewMode := options.viewMode
	if viewMode != beertemplates.ViewModeTable {
		viewMode = beertemplates.ViewModeSummary
	}
	view := beertemplates.PageView{
		IsGroup:      options.isGroup,
		FilterAction: options.filterAction,
		ExportHref:   hrefWithRange(options.exportBase, from, to),
		Account:      account,
		From:         from,
		To:           to,
		FromValue:    beerdomain.FormatDate(from),
		ToValue:      beerdomain.FormatDate(to),
		DisplayLimit: displayLimit,
		ViewMode:     viewMode,
		ViewOptions:  beerViewOptions(),
	}
	if account == nil {
		return view, nil
	}

	limit := displayLimit
	if viewMode == beertemplates.ViewModeSummary {
		limit = 0
	}
	transactions, count, total, err := h.beerStore.GetBeerTransactions(account.ID, from, to, limit, 0)
	if err != nil {
		return beertemplates.PageView{}, err
	}
	view.TotalCount = count
	view.TotalCents = total
	if viewMode == beertemplates.ViewModeTable {
		view.Transactions = transactions
	} else {
		view.DaySummaries = summarizeTransactionsByDay(transactions)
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
			Value:      groupBeerValue(group.ID),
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
