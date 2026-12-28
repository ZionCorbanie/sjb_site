package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	posttemplates "sjb_site/internal/templates/posts"

	"github.com/go-chi/chi/v5"
)

const adminPostsPerPage = 10

func (h *PostHandler) List(w http.ResponseWriter, r *http.Request) {
	view, err := h.buildPostListView(r)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}

	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, posttemplates.AdminPostResults(view))
		return
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Berichten beheren", posttemplates.AdminPosts(view))
}

func (h *PostHandler) buildPostListView(r *http.Request) (posttemplates.AdminPostListView, error) {
	values := r.URL.Query()
	search := strings.TrimSpace(values.Get("q"))

	dateMode := values.Get("date_mode")
	if dateMode != "before" {
		dateMode = "after"
	}

	dateRaw := strings.TrimSpace(values.Get("date"))
	var date time.Time
	if dateRaw != "" {
		parsed, err := time.ParseInLocation("2006-01-02", dateRaw, time.Local)
		if err != nil {
			dateRaw = ""
		} else {
			date = parsed
		}
	}

	sortOrder := values.Get("sort")
	if sortOrder != "oldest" {
		sortOrder = "newest"
	}

	page, err := strconv.Atoi(values.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	perPage := adminPostsPerPage
	filter := store.PostFilter{
		Search:   search,
		DateMode: dateMode,
		Date:     date,
		Sort:     sortOrder,
		Page:     page - 1,
		PerPage:  perPage,
	}

	posts, total, err := h.postStore.GetAdminPosts(filter)
	if err != nil {
		return posttemplates.AdminPostListView{}, err
	}

	totalPages := int((total + int64(perPage) - 1) / int64(perPage))
	if totalPages > 0 && page > totalPages {
		page = totalPages
		filter.Page = page - 1
		posts, total, err = h.postStore.GetAdminPosts(filter)
		if err != nil {
			return posttemplates.AdminPostListView{}, err
		}
	}

	return posttemplates.AdminPostListView{
		Posts:      *posts,
		Total:      total,
		Page:       page,
		TotalPages: totalPages,
		Query:      search,
		DateMode:   dateMode,
		Date:       dateRaw,
		Sort:       sortOrder,
	}, nil
}

func (h *PostHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return
	}

	var published, external bool
	var action, verb, popup string
	switch r.FormValue("status") {
	case "hidden":
		published, external = false, false
		action, verb, popup = "hidden", "verborgen", "Bericht verborgen"
	case "internal":
		published, external = true, false
		action, verb, popup = "internal", "intern gemaakt", "Bericht intern gemaakt"
	case "public":
		published, external = true, true
		action, verb, popup = "published", "publiek gemaakt", "Bericht publiek gemaakt"
	default:
		http.Error(w, "Ongeldige status", http.StatusBadRequest)
		return
	}

	post, err := h.postStore.GetPost(postID)
	if err != nil {
		http.Error(w, "Bericht niet gevonden", http.StatusNotFound)
		return
	}

	if err := h.postStore.SetPostVisibility(postID, published, external); err != nil {
		http.Error(w, "Error updating post", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "post", action, post.ID, fmt.Sprintf("Bericht “%s” %s", post.Title, verb))
	handlers.SendPopup(w, popup)

	view, err := h.buildPostListView(r)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, posttemplates.AdminPostResults(view))
}

func (h *PostHandler) DeleteFromList(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")

	post, err := h.postStore.GetPost(postID)
	if err != nil {
		http.Error(w, "Bericht niet gevonden", http.StatusNotFound)
		return
	}

	handlers.RemoveUploadedImage(post.Image, "posts")
	if err := h.postStore.DeletePost(postID); err != nil {
		http.Error(w, "Error deleting post", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "post", "deleted", post.ID, fmt.Sprintf("Bericht “%s” verwijderd", post.Title))
	handlers.SendPopup(w, "Bericht verwijderd")

	view, err := h.buildPostListView(r)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, posttemplates.AdminPostResults(view))
}
