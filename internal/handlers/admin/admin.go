package admin

import (
	"net/http"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	admintemplates "sjb_site/internal/templates/admin"
)

type AdminHandler struct {
	postStore     store.PostStore
	commentStore  store.CommentStore
	activityStore store.ActivityStore
	statsStore    store.StatsStore
}

type AdminHandlerParams struct {
	PostStore     store.PostStore
	CommentStore  store.CommentStore
	ActivityStore store.ActivityStore
	StatsStore    store.StatsStore
}

func NewAdminHandler(params AdminHandlerParams) *AdminHandler {
	return &AdminHandler{
		postStore:     params.PostStore,
		commentStore:  params.CommentStore,
		activityStore: params.ActivityStore,
		statsStore:    params.StatsStore,
	}
}

func (h *AdminHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	posts, err := h.postStore.GetPostsRange(0, 5, true, false)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}

	comments, err := h.commentStore.GetRecentComments(5)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	activities, err := h.activityStore.GetRecentActivities(8)
	if err != nil {
		http.Error(w, "Error getting activities", http.StatusInternalServerError)
		return
	}

	stats, err := h.statsStore.GetAdminStats()
	if err != nil {
		http.Error(w, "Error getting statistics", http.StatusInternalServerError)
		return
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Beheer", admintemplates.Admin(posts, comments, activities, stats))
}
