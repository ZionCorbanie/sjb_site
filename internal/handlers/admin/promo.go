package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	promotemplates "sjb_site/internal/templates/promo"

	"github.com/go-chi/chi/v5"
)

type PromoHandler struct {
	promoStore    store.PromoStore
	activityStore store.ActivityStore
}

type PromoHandlerParams struct {
	PromoStore    store.PromoStore
	ActivityStore store.ActivityStore
}

func NewPromoHandler(params PromoHandlerParams) *PromoHandler {
	return &PromoHandler{
		promoStore:    params.PromoStore,
		activityStore: params.ActivityStore,
	}
}

func (h *PromoHandler) New(w http.ResponseWriter, r *http.Request) {
	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, promotemplates.AdminPromoEditor(nil))
		return
	}

	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Prikbord beheren", promotemplates.AdminPromos(promos))
}

func (h *PromoHandler) Edit(w http.ResponseWriter, r *http.Request) {
	promoID := chi.URLParam(r, "promoId")

	promo, err := h.promoStore.GetPromo(promoID)
	if err != nil {
		http.Error(w, "Promo not found", http.StatusNotFound)
		return
	}

	handlers.RenderTemplate(w, r, promotemplates.AdminPromoEditor(promo))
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
	if title == "" || content == "" {
		renderFormError(w, r, "promo-form-error", "Vul een titel en bericht in.")
		return
	}

	startDate, err := time.Parse("2006-01-02", r.Form.Get("startDate"))
	if err != nil {
		renderFormError(w, r, "promo-form-error", "Kies een geldige start- en einddatum.")
		return
	}
	endDate, err := time.Parse("2006-01-02", r.Form.Get("endDate"))
	if err != nil {
		renderFormError(w, r, "promo-form-error", "Kies een geldige start- en einddatum.")
		return
	}
	if endDate.Before(startDate) {
		renderFormError(w, r, "promo-form-error", "De einddatum mag niet voor de startdatum liggen.")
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

	newImage, uploaded, err := handlers.SaveUploadedImage(r, "image", "promo", image)
	if err != nil {
		if handlers.IsImageUploadValidationError(err) {
			renderFormError(w, r, "promo-form-error", err.Error())
			return
		}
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
		handlers.RecordActivity(h.activityStore, r, "promo", "created", promo.ID, fmt.Sprintf("Promo “%s” aangemaakt", title))
		handlers.SendPopup(w, "Promo aangemaakt")
	} else {
		handlers.RecordActivity(h.activityStore, r, "promo", "updated", promo.ID, fmt.Sprintf("Promo “%s” aangepast", title))
		handlers.SendPopup(w, "Promo aangepast")
	}
	handlers.RenderTemplate(w, r, promotemplates.AdminPromos(promos))
}

func (h *PromoHandler) Delete(w http.ResponseWriter, r *http.Request) {
	promoID := chi.URLParam(r, "promoId")

	promo, err := h.promoStore.GetPromo(promoID)
	if err != nil {
		http.Error(w, "Promo not found", http.StatusNotFound)
		return
	}

	handlers.RemoveUploadedImage(promo.Image, "promo")
	if err := h.promoStore.DeletePromo(promoID); err != nil {
		http.Error(w, "Error deleting promo", http.StatusInternalServerError)
		return
	}

	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "promo", "deleted", promo.ID, fmt.Sprintf("Promo “%s” verwijderd", promo.Title))
	handlers.SendPopup(w, "Promo verwijderd")
	handlers.RenderTemplate(w, r, promotemplates.AdminPromos(promos))
}

func (h *PromoHandler) DeleteInactive(w http.ResponseWriter, r *http.Request) {
	existing, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	now := time.Now()
	if err := h.promoStore.DeleteInactivePromos(); err != nil {
		http.Error(w, "Error deleting inactive promos", http.StatusInternalServerError)
		return
	}

	if existing != nil {
		for _, promo := range *existing {
			if now.After(promo.EndDate) {
				handlers.RemoveUploadedImage(promo.Image, "promo")
			}
		}
	}

	promos, err := h.promoStore.GetAllPromos()
	if err != nil {
		http.Error(w, "Error getting promos", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "promo", "deleted", 0, "Inactieve promo's verwijderd")
	handlers.SendPopup(w, "Inactieve promo's verwijderd")
	handlers.RenderTemplate(w, r, promotemplates.AdminPromos(promos))
}
