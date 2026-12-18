package admin

import (
	"net/http"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"strconv"
	"strings"
	"time"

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

func (h *PromoHandler) New(w http.ResponseWriter, r *http.Request) {
	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.RenderCardPage(w, r, "Promo maken", templates.Promos(promos))
}

func (h *PromoHandler) Edit(w http.ResponseWriter, r *http.Request) {
	promoID := chi.URLParam(r, "promoId")

	promo, err := h.promoStore.GetPromo(promoID)
	if err != nil {
		http.Error(w, "Promo not found", http.StatusNotFound)
		return
	}

	handlers.RenderTemplate(w, r, templates.PromoForm(promo))
}

func (h *PromoHandler) Put(w http.ResponseWriter, r *http.Request) {
	promoID, err := strconv.ParseUint(chi.URLParam(r, "promoId"), 10, 64)
	if err != nil {
		if r.Method != http.MethodPost {
			http.Error(w, "Invalid promo id", http.StatusBadRequest)
			return
		}
		promoID = 0
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Unable to parse form", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	content := strings.TrimSpace(r.FormValue("content"))
	startDate, err := time.Parse("2006-01-02", r.Form.Get("startDate"))
	if err != nil {
		http.Error(w, "Invalid start date", http.StatusBadRequest)
		return
	}
	endDate, err := time.Parse("2006-01-02", r.Form.Get("endDate"))
	if err != nil {
		http.Error(w, "Invalid end date", http.StatusBadRequest)
		return
	}

	if title == "" || content == "" {
		http.Error(w, "Promo heeft titel en content nodig", http.StatusBadRequest)
		return
	}

	image := "/static/img/placeholder-group.png"
	if promoID != 0 {
		oldPromo, err := h.promoStore.GetPromo(strconv.FormatUint(promoID, 10))
		if err != nil {
			http.Error(w, "Promo not found", http.StatusNotFound)
			return
		}
		image = oldPromo.Image
	}

	promo := &store.Promo{
		ID:          uint(promoID),
		Title:       title,
		Description: content,
		StartDate:   startDate,
		EndDate:     endDate,
		Image:       image,
	}

	newImage, uploaded, err := handlers.SaveUploadedImage(r, "image", "static/uploads/promo", image)
	if err != nil {
		http.Error(w, "Unable to save image", http.StatusInternalServerError)
		return
	}
	if uploaded {
		promo.Image = newImage
	}

	if err := h.promoStore.SavePromo(promo); err != nil {
		http.Error(w, "Error saving promo", http.StatusInternalServerError)
		return
	}

	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	if promoID == 0 {
		handlers.SendPopup(w, "Promo aangemaakt")
	} else {
		handlers.SendPopup(w, "Promo aangepast")
	}
	handlers.RenderTemplate(w, r, templates.Promos(promos))
}

func (h *PromoHandler) Delete(w http.ResponseWriter, r *http.Request) {
	promoID := chi.URLParam(r, "promoId")

	if err := h.promoStore.DeletePromo(promoID); err != nil {
		http.Error(w, "Error deleting promo", http.StatusInternalServerError)
		return
	}

	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.SendPopup(w, "Promo verwijderd")
	handlers.RenderTemplate(w, r, templates.Promos(promos))
}

func (h *PromoHandler) DeleteInactive(w http.ResponseWriter, r *http.Request) {
	if err := h.promoStore.DeleteInactivePromos(); err != nil {
		http.Error(w, "Error deleting inactive promos", http.StatusInternalServerError)
		return
	}

	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.SendPopup(w, "Alle inactieve promos verwijderd")
	handlers.RenderTemplate(w, r, templates.Promos(promos))
}
