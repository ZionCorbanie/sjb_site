package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	admintemplates "sjb_site/internal/templates/admin"
)

const (
	syncJobsDisplayLimit = 100
	defaultSyncJobsDays  = 7
)

type BeerHandler struct {
	beerStore     store.BeerStore
	groupStore    store.GroupStore
	engine        *beerdomain.Engine
	activityStore store.ActivityStore
	now           func() time.Time
	runAsync      func(func())
}

type BeerHandlerParams struct {
	BeerStore     store.BeerStore
	GroupStore    store.GroupStore
	Engine        *beerdomain.Engine
	ActivityStore store.ActivityStore
	Now           func() time.Time
	Async         func(func())
}

func NewBeerHandler(params BeerHandlerParams) *BeerHandler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	runAsync := params.Async
	if runAsync == nil {
		runAsync = func(fn func()) { go fn() }
	}
	return &BeerHandler{
		beerStore:     params.BeerStore,
		groupStore:    params.GroupStore,
		engine:        params.Engine,
		activityStore: params.ActivityStore,
		now:           now,
		runAsync:      runAsync,
	}
}

func (h *BeerHandler) Show(w http.ResponseWriter, r *http.Request) {
	notice := ""
	errorMessage := ""
	switch r.URL.Query().Get("status") {
	case "sync_ok":
		notice = "Synchronisatie afgerond."
	case "sync_error":
		errorMessage = "Synchronisatie is niet gelukt. Bekijk de laatste fout en de synchronisatietaken."
	case "sync_locked":
		errorMessage = "Er loopt al een synchronisatie. Probeer het later opnieuw."
	case "sync_queued":
		notice = "Synchronisatie van de gekozen periode staat in de wachtrij."
	case "day_queued":
		notice = "Kassadag staat opnieuw in de wachtrij."
	}
	h.render(w, r, http.StatusOK, notice, errorMessage)
}

func (h *BeerHandler) Sync(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		h.render(w, r, http.StatusServiceUnavailable, "", "POS-koppeling is niet geconfigureerd.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.render(w, r, http.StatusBadRequest, "", "Het formulier kon niet worden gelezen.")
		return
	}
	fromRaw := strings.TrimSpace(r.FormValue("from"))
	toRaw := strings.TrimSpace(r.FormValue("to"))
	useRange := fromRaw != "" || toRaw != ""
	var from, to time.Time
	if useRange {
		var err error
		from, err = beerdomain.ParseInputDate(fromRaw)
		if err != nil {
			h.render(w, r, http.StatusBadRequest, "", "Kies een geldige startdatum.")
			return
		}
		to, err = beerdomain.ParseInputDate(toRaw)
		if err != nil {
			h.render(w, r, http.StatusBadRequest, "", "Kies een geldige einddatum.")
			return
		}
		if err := beerdomain.ValidateSyncRange(from, to); err != nil {
			h.render(w, r, http.StatusBadRequest, "", err.Error())
			return
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if useRange {
		if err := h.engine.QueueRange(ctx, from, to, h.now()); err != nil {
			if errors.Is(err, store.ErrBeerSyncLocked) {
				http.Redirect(w, r, "/admin/pas?status=sync_locked", http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, "/admin/pas?status=sync_error", http.StatusSeeOther)
			return
		}
		handlers.RecordActivity(h.activityStore, r, "beer", "sync", 0, "BEER-synchronisatie "+beerdomain.FormatDisplayDate(from)+" t/m "+beerdomain.FormatDisplayDate(to)+" uitgevoerd")
		h.triggerProcessing()
		values := url.Values{}
		values.Set("status", "sync_queued")
		values.Set("job_from", beerdomain.FormatDate(from))
		values.Set("job_to", beerdomain.FormatDate(to))
		http.Redirect(w, r, "/admin/pas?"+values.Encode(), http.StatusSeeOther)
		return
	}
	if err := h.engine.SyncNow(ctx, h.now()); err != nil {
		if errors.Is(err, store.ErrBeerSyncLocked) {
			http.Redirect(w, r, "/admin/pas?status=sync_locked", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/admin/pas?status=sync_error", http.StatusSeeOther)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "beer", "sync", 0, "BEER-synchronisatie uitgevoerd")
	http.Redirect(w, r, "/admin/pas?status=sync_ok", http.StatusSeeOther)
}

func (h *BeerHandler) SyncDay(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		h.render(w, r, http.StatusServiceUnavailable, "", "POS-koppeling is niet geconfigureerd.")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.render(w, r, http.StatusBadRequest, "", "Het formulier kon niet worden gelezen.")
		return
	}
	day, err := beerdomain.ParseInputDate(r.FormValue("day"))
	if err != nil {
		h.render(w, r, http.StatusBadRequest, "", "Kies een geldige kassadag.")
		return
	}
	if err := h.engine.EnqueueDay(day, h.now()); err != nil {
		h.render(w, r, http.StatusInternalServerError, "", err.Error())
		return
	}
	handlers.RecordActivity(h.activityStore, r, "beer", "resync_day", 0, "Kassadag "+beerdomain.FormatDisplayDate(day)+" opnieuw in wachtrij gezet")
	h.triggerProcessing()
	values := url.Values{}
	values.Set("status", "day_queued")
	values.Set("job_from", beerdomain.FormatDate(day))
	values.Set("job_to", beerdomain.FormatDate(day))
	http.Redirect(w, r, "/admin/pas?"+values.Encode(), http.StatusSeeOther)
}

func (h *BeerHandler) configured() bool {
	return h.engine != nil && h.engine.Configured()
}

func (h *BeerHandler) triggerProcessing() {
	if !h.configured() {
		return
	}
	now := h.now()
	h.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := h.engine.ProcessDue(ctx, now, 25); err != nil && !errors.Is(err, store.ErrBeerSyncLocked) {
			slog.Warn("Beer wachtrij verwerken mislukt", slog.Any("err", err))
		}
	})
}

func (h *BeerHandler) render(w http.ResponseWriter, r *http.Request, status int, notice string, errorMessage string) {
	accounts, err := h.beerStore.GetAllBeerAccounts()
	if err != nil {
		http.Error(w, "Error getting BEER accounts", http.StatusInternalServerError)
		return
	}
	owners, err := h.beerStore.GetBeerDebtorOwners()
	if err != nil {
		http.Error(w, "Error getting debtor owners", http.StatusInternalServerError)
		return
	}
	from, to, fromValue, toValue, jobRangeActive, jobRangeErr := h.parseJobRange(r)
	var jobs []store.BeerSyncJob
	if jobRangeErr == "" {
		jobs, err = h.beerStore.GetBeerSyncJobsBetween(from, to, syncJobsDisplayLimit)
		if err != nil {
			http.Error(w, "Error getting BEER sync jobs", http.StatusInternalServerError)
			return
		}
	}
	state, err := h.beerStore.GetBeerSyncState()
	if err != nil {
		http.Error(w, "Error getting BEER sync state", http.StatusInternalServerError)
		return
	}

	view := admintemplates.NewBeerAdminView(accounts, owners, jobs, state, h.configured(), h.now())
	view.JobFrom = fromValue
	view.JobTo = toValue
	view.JobRangeActive = jobRangeActive
	view.JobRangeError = jobRangeErr
	view.Notice = notice
	view.Error = errorMessage
	view.ApplyAccountFilter(r.URL.Query().Get("q"), r.URL.Query().Get("mapping"))
	if handlers.IsHTMX(r) {
		switch r.Header.Get("HX-Target") {
		case "beer-jobs-results":
			handlers.RenderTemplate(w, r, admintemplates.BeerJobsHTMXResults(view))
			return
		case "beer-accounts-results":
			handlers.RenderTemplate(w, r, admintemplates.BeerAccountsHTMXResults(view))
			return
		}
	}
	handlers.RenderStatusCardPage(w, r, status, "Sint Jansbrug - Pas en BEER", admintemplates.BeerAdmin(view))
}

func (h *BeerHandler) GroupPicker(w http.ResponseWriter, r *http.Request) {
	account, ok := h.loadPickerAccount(w, r)
	if !ok {
		return
	}
	view, err := h.groupPickerView(account, r.URL.Query().Get("q"))
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, admintemplates.BeerGroupPickerPopup(view))
}

func (h *BeerHandler) SearchGroups(w http.ResponseWriter, r *http.Request) {
	account, ok := h.loadPickerAccount(w, r)
	if !ok {
		return
	}
	view, err := h.groupPickerView(account, r.URL.Query().Get("q"))
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, admintemplates.BeerGroupPickerResults(view))
}

func (h *BeerHandler) AssignGroup(w http.ResponseWriter, r *http.Request) {
	account, ok := h.loadPickerAccount(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderGroupPickerError(w, r, account, "Het formulier kon niet worden gelezen.", http.StatusBadRequest)
		return
	}
	groupID, err := strconv.ParseUint(strings.TrimSpace(r.FormValue("group_id")), 10, 64)
	if err != nil || groupID == 0 {
		h.renderGroupPickerError(w, r, account, "Kies een geldige groep.", http.StatusBadRequest)
		return
	}
	if h.groupStore == nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	group, err := h.groupStore.GetGroup(strconv.FormatUint(groupID, 10))
	if err != nil || group == nil {
		h.renderGroupPickerError(w, r, account, "Groep niet gevonden.", http.StatusNotFound)
		return
	}
	parent, err := h.groupStore.GetParentGroup(group.ID)
	if err != nil {
		http.Error(w, "Error getting parent group", http.StatusInternalServerError)
		return
	}
	parentID := uint(0)
	if parent != nil {
		parentID = parent.ID
	}

	debtor := *account.DebtorNumber
	changed := group.DebtorNumber == nil || *group.DebtorNumber != debtor
	if changed {
		group.DebtorNumber = &debtor
		if err := h.groupStore.SaveGroup(group, parentID); err != nil {
			if errors.Is(err, store.ErrDebtorNumberInUse) {
				h.renderGroupPickerError(w, r, account, debtorNumberErrorMessage(err), http.StatusBadRequest)
				return
			}
			http.Error(w, "Error saving group", http.StatusInternalServerError)
			return
		}
		handlers.RecordActivity(h.activityStore, r, "group", "debtor_linked", group.ID, fmt.Sprintf("Debiteurnummer %d gekoppeld aan groep “%s”", debtor, group.Name))
		handlers.SendPopup(w, fmt.Sprintf("Debiteurnummer %d gekoppeld", debtor))
	} else {
		handlers.SendPopup(w, "Geen wijzigingen")
	}
	w.Header().Set("HX-Refresh", "true")
	w.WriteHeader(http.StatusOK)
}

func (h *BeerHandler) loadPickerAccount(w http.ResponseWriter, r *http.Request) (*store.BeerAccount, bool) {
	accountID, err := parseIDParam(r, "accountId")
	if err != nil {
		http.Error(w, "Ongeldig kassa-account", http.StatusBadRequest)
		return nil, false
	}
	account, err := h.beerStore.GetBeerAccountByID(accountID)
	if err != nil {
		http.Error(w, "Error getting BEER account", http.StatusInternalServerError)
		return nil, false
	}
	if account == nil {
		http.Error(w, "Kassa-account niet gevonden", http.StatusNotFound)
		return nil, false
	}
	if account.DebtorNumber == nil || *account.DebtorNumber == 0 {
		http.Error(w, "Dit kassa-account heeft geen debiteurnummer.", http.StatusBadRequest)
		return nil, false
	}
	return account, true
}

func (h *BeerHandler) groupPickerView(account *store.BeerAccount, query string) (admintemplates.BeerGroupPickerView, error) {
	if h.groupStore == nil {
		return admintemplates.BeerGroupPickerView{}, errors.New("group store not configured")
	}
	groups, err := h.groupStore.GetAllGroups()
	if err != nil {
		return admintemplates.BeerGroupPickerView{}, err
	}
	groupList := []store.Group{}
	if groups != nil {
		groupList = *groups
	}
	return admintemplates.NewBeerGroupPickerView(*account, groupList, query), nil
}

func (h *BeerHandler) renderGroupPickerError(w http.ResponseWriter, r *http.Request, account *store.BeerAccount, message string, status int) {
	view, err := h.groupPickerView(account, "")
	if err != nil {
		http.Error(w, "Error getting groups", http.StatusInternalServerError)
		return
	}
	view.Error = message
	handlers.RenderStatusTemplate(w, r, status, admintemplates.BeerGroupPickerPopup(view))
}

func (h *BeerHandler) parseJobRange(r *http.Request) (from time.Time, to time.Time, fromValue string, toValue string, active bool, rangeErr string) {
	query := r.URL.Query()
	_, hasFrom := query["job_from"]
	_, hasTo := query["job_to"]
	if !hasFrom && !hasTo {
		latestClosed := beerdomain.LatestClosedDay(h.now())
		from = latestClosed.AddDate(0, 0, -(defaultSyncJobsDays - 1))
		to = latestClosed
		return from, to, beerdomain.FormatDate(from), beerdomain.FormatDate(to), true, ""
	}
	fromValue = strings.TrimSpace(query.Get("job_from"))
	toValue = strings.TrimSpace(query.Get("job_to"))
	if fromValue != "" {
		parsed, err := beerdomain.ParseInputDate(fromValue)
		if err != nil {
			return time.Time{}, time.Time{}, fromValue, toValue, false, "Kies een geldige startdatum."
		}
		from = parsed
		fromValue = beerdomain.FormatDate(parsed)
	}
	if toValue != "" {
		parsed, err := beerdomain.ParseInputDate(toValue)
		if err != nil {
			return time.Time{}, time.Time{}, fromValue, toValue, false, "Kies een geldige einddatum."
		}
		to = parsed
		toValue = beerdomain.FormatDate(parsed)
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return from, to, fromValue, toValue, false, "De einddatum mag niet voor de startdatum liggen."
	}
	return from, to, fromValue, toValue, !from.IsZero() || !to.IsZero(), ""
}
