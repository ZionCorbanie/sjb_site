package content

import (
	"fmt"
	"net/http"
	"strconv"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"
	posttemplates "sjb_site/internal/templates/posts"

	"github.com/go-chi/chi/v5"
)

type PostHandler struct {
	postStore store.PostStore
}

type PostHandlerParams struct {
	PostStore store.PostStore
}

func NewPostHandler(params PostHandlerParams) *PostHandler {
	return &PostHandler{
		postStore: params.PostStore,
	}
}

func (h *PostHandler) Show(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")
	post, err := h.postStore.GetPost(postID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	user := middleware.GetUser(r.Context())
	if !middleware.IsAdmin(r.Context()) {
		if !post.Published {
			handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "404", templates.NotFound())
			return
		}
		if user == nil && !post.External {
			target := r.URL.Path
			http.Redirect(w, r, fmt.Sprintf("/login?redirect=%s", target), http.StatusFound)
			return
		}
	}

	handlers.RenderTemplate(w, r, templates.BannerLayout(components.Card(posttemplates.Post(post)), post.Image, post.Title))
}

func (h *PostHandler) List(w http.ResponseWriter, r *http.Request) {
	page := r.URL.Query().Get("page")
	if page == "" {
		page = "0"
	}
	pageInt, err := strconv.Atoi(page)
	if err != nil {
		pageInt = 0
	}
	if pageInt < 0 {
		pageInt = 0
	}

	user := middleware.GetUser(r.Context())
	admin := middleware.IsAdmin(r.Context())
	external := user == nil

	posts, err := h.postStore.GetPostsRange(pageInt*5, 5, admin, external)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}

	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, posttemplates.PostsPage(posts, pageInt))
		return
	}

	handlers.RenderCardPage(w, r, "Posts", posttemplates.Posts(posts, pageInt))
}
