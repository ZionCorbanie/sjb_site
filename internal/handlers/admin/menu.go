package admin

import (
	"fmt"
	"net/http"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	"sjb_site/internal/store/dbstore"
	"sjb_site/internal/templates/components"
	menutemplates "sjb_site/internal/templates/menu"
)

type MenuHandler struct {
	store         *dbstore.MenuStore
	activityStore store.ActivityStore
}

type MenuHandlerParams struct {
	MenuStore     *dbstore.MenuStore
	ActivityStore store.ActivityStore
}

func NewMenuHandler(params MenuHandlerParams) *MenuHandler {
	return &MenuHandler{
		store:         params.MenuStore,
		activityStore: params.ActivityStore,
	}
}

func (h *MenuHandler) New(w http.ResponseWriter, r *http.Request) {
	handlers.RenderCardPage(w, r, "Menu toevoegen", menutemplates.CreateMenu())
}

func (h *MenuHandler) Create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}

	date, err := time.Parse("2006-01-02", r.Form.Get("date"))
	if err != nil {
		http.Error(w, "Ongeldige datum", http.StatusBadRequest)
		return
	}

	id := uint(date.Unix() / (60 * 60 * 24))
	menu := &store.Menu{
		ID:    id,
		Date:  date,
		Name:  r.Form.Get("gerecht"),
		Basis: r.Form.Get("basis"),
		Vlees: r.Form.Get("vlees"),
		Vega:  r.Form.Get("vega"),
		Toe:   r.Form.Get("toe"),
	}

	if err := h.store.CreateMenu(menu); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "menu", "created", menu.ID, fmt.Sprintf("Menu “%s” voor %s aangemaakt", menu.Name, date.Format("02-01-2006")))
	handlers.SendPopup(w, "Menu toegevoegd")
	handlers.RenderTemplate(w, r, components.StatusMessage(nil, "Gerecht toegevoegd"))
}
