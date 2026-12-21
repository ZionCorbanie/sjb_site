package content

import (
	"net/http"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	"sjb_site/internal/templates/components"
	promotemplates "sjb_site/internal/templates/promo"

	"github.com/go-chi/chi/v5"
)

type PromoHandler struct {
	promoStore store.PromoStore
}

type PromoHandlerParams struct {
	PromoStore store.PromoStore
}

func NewPromoHandler(params PromoHandlerParams) *PromoHandler {
	return &PromoHandler{
		promoStore: params.PromoStore,
	}
}

func (h *PromoHandler) Show(w http.ResponseWriter, r *http.Request) {
	promos, err := h.promoStore.GetActivePromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, promotemplates.Prikbord(promos))
}

func (h *PromoHandler) Popup(w http.ResponseWriter, r *http.Request) {
	promoID := chi.URLParam(r, "promoId")
	promo, err := h.promoStore.GetPromo(promoID)
	if err != nil {
		http.Error(w, "Promo not found", http.StatusNotFound)
		return
	}

	handlers.RenderTemplate(w, r, components.Popup(promo.Title, promotemplates.PromoContent(promo)))
}
