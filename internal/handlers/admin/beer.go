package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	admintemplates "sjb_site/internal/templates/admin"
)

type BeerHandler struct {
	beerStore     store.BeerStore
	engine        *beerdomain.Engine
	activityStore store.ActivityStore
	now           func() time.Time
	runAsync      func(func())
}

type BeerHandlerParams struct {
	BeerStore     store.BeerStore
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
		from, err = beerdomain.ParseDate(fromRaw)
		if err != nil {
			h.render(w, r, http.StatusBadRequest, "", "Kies een geldige startdatum.")
			return
		}
		to, err = beerdomain.ParseDate(toRaw)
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
		handlers.RecordActivity(h.activityStore, r, "beer", "sync", 0, "BEER-synchronisatie "+beerdomain.FormatDate(from)+" t/m "+beerdomain.FormatDate(to)+" uitgevoerd")
		h.triggerProcessing()
		http.Redirect(w, r, "/admin/pas?status=sync_queued", http.StatusSeeOther)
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
	day, err := beerdomain.ParseDate(r.FormValue("day"))
	if err != nil {
		h.render(w, r, http.StatusBadRequest, "", "Kies een geldige kassadag.")
		return
	}
	if err := h.engine.EnqueueDay(day, h.now()); err != nil {
		h.render(w, r, http.StatusInternalServerError, "", err.Error())
		return
	}
	handlers.RecordActivity(h.activityStore, r, "beer", "resync_day", 0, "Kassadag "+beerdomain.FormatDate(day)+" opnieuw in wachtrij gezet")
	h.triggerProcessing()
	http.Redirect(w, r, "/admin/pas?status=day_queued", http.StatusSeeOther)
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
	jobs, err := h.beerStore.GetBeerSyncJobs(50)
	if err != nil {
		http.Error(w, "Error getting BEER sync jobs", http.StatusInternalServerError)
		return
	}
	state, err := h.beerStore.GetBeerSyncState()
	if err != nil {
		http.Error(w, "Error getting BEER sync state", http.StatusInternalServerError)
		return
	}

	view := admintemplates.NewBeerAdminView(accounts, owners, jobs, state, h.configured(), h.now())
	view.Notice = notice
	view.Error = errorMessage
	view.ApplyAccountFilter(r.URL.Query().Get("q"), r.URL.Query().Get("mapping"))
	handlers.RenderStatusCardPage(w, r, status, "Sint Jansbrug - Pas en BEER", admintemplates.BeerAdmin(view))
}
