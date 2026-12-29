package content

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates/components"
	promotemplates "sjb_site/internal/templates/promo"

	"github.com/go-chi/chi/v5"
)

type PromoHandler struct {
	promoStore        store.PromoStore
	promoCommentStore store.PromoCommentStore
	activityStore     store.ActivityStore
}

type PromoHandlerParams struct {
	PromoStore        store.PromoStore
	PromoCommentStore store.PromoCommentStore
	ActivityStore     store.ActivityStore
}

func NewPromoHandler(params PromoHandlerParams) *PromoHandler {
	return &PromoHandler{
		promoStore:        params.PromoStore,
		promoCommentStore: params.PromoCommentStore,
		activityStore:     params.ActivityStore,
	}
}

func (h *PromoHandler) Show(w http.ResponseWriter, r *http.Request) {
	promos, err := h.promoStore.GetActivePromos()
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, promotemplates.PrikbordError())
		return
	}
	if promos != nil && len(*promos) > 1 {
		shuffled := append([]store.Promo(nil), (*promos)...)
		rand.Shuffle(len(shuffled), func(i, j int) {
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		})
		promos = &shuffled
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

func (h *PromoHandler) Comments(w http.ResponseWriter, r *http.Request) {
	if h.promoCommentStore == nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}
	promoID := chi.URLParam(r, "promoId")
	comments, err := h.promoCommentStore.GetPromoComments(promoID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, promotemplates.PromoComments(promoID, comments))
}

func (h *PromoHandler) CreateComment(w http.ResponseWriter, r *http.Request) {
	if h.promoCommentStore == nil {
		http.Error(w, "Error creating comment", http.StatusInternalServerError)
		return
	}
	promoID := chi.URLParam(r, "promoId")
	promoIDValue, err := strconv.ParseUint(promoID, 10, 64)
	if err != nil || promoIDValue == 0 {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, promotemplates.PromoCommentError("Ongeldige promo"))
		return
	}
	if err := r.ParseForm(); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, promotemplates.PromoCommentError("Ongeldig formulier"))
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	if h.promoStore != nil {
		if _, err := h.promoStore.GetPromo(promoID); err != nil {
			handlers.RenderStatusTemplate(w, r, http.StatusNotFound, promotemplates.PromoCommentError("Promo niet gevonden"))
			return
		}
	}

	content := strings.TrimSpace(r.Form.Get("content"))
	if content == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, promotemplates.PromoCommentError("Reactie mag niet leeg zijn"))
		return
	}
	if utf8.RuneCountInString(content) > 128 {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, promotemplates.PromoCommentError("Reactie mag maximaal 128 tekens bevatten."))
		return
	}

	comment := &store.PromoComment{
		Content:  content,
		Date:     time.Now(),
		Author:   *user,
		AuthorID: user.ID,
		PromoID:  uint(promoIDValue),
	}
	if err := h.promoCommentStore.CreatePromoComment(comment); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, promotemplates.PromoCommentError(err.Error()))
		return
	}

	comments, err := h.promoCommentStore.GetPromoComments(promoID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, promotemplates.PromoComments(promoID, comments))
}

func (h *PromoHandler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	if h.promoCommentStore == nil {
		http.Error(w, "Error deleting comment", http.StatusInternalServerError)
		return
	}
	promoID := chi.URLParam(r, "promoId")
	commentID := chi.URLParam(r, "commentId")

	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	comment, err := h.promoCommentStore.GetPromoComment(commentID)
	if err != nil {
		http.Error(w, "Comment not found", http.StatusNotFound)
		return
	}
	promoIDValue, err := strconv.ParseUint(promoID, 10, 64)
	if err != nil || comment.PromoID != uint(promoIDValue) {
		http.Error(w, "Comment not found", http.StatusNotFound)
		return
	}
	if comment.Author.ID != user.ID && !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err := h.promoCommentStore.DeletePromoComment(commentID); err != nil {
		http.Error(w, "Error deleting comment", http.StatusInternalServerError)
		return
	}

	if middleware.IsAdmin(r.Context()) {
		author := strings.TrimSpace(comment.Author.FirstName + " " + comment.Author.LastName)
		if author == "" {
			author = comment.Author.Username
		}
		handlers.RecordActivity(h.activityStore, r, "comment", "deleted", comment.ID, fmt.Sprintf("Reactie van “%s” verwijderd: “%s”", author, strings.TrimSpace(comment.Content)))
	}

	comments, err := h.promoCommentStore.GetPromoComments(promoID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, promotemplates.PromoComments(promoID, comments))
}
