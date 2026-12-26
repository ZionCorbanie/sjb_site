package content

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"
	posttemplates "sjb_site/internal/templates/posts"

	"github.com/go-chi/chi/v5"
)

const postsPerPage = 5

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
	query := r.URL.Query()
	pageInt, err := strconv.Atoi(query.Get("page"))
	if err != nil || pageInt < 0 {
		pageInt = 0
	}
	search := strings.TrimSpace(query.Get("q"))

	user := middleware.GetUser(r.Context())
	admin := middleware.IsAdmin(r.Context())
	external := user == nil

	filter := store.PostFilter{
		Search:        search,
		SearchContent: search != "",
		PublishedOnly: !admin,
		ExternalOnly:  external,
		Page:          pageInt,
		PerPage:       postsPerPage,
	}
	posts, total, err := h.postStore.GetAdminPosts(filter)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}

	postList := []store.Post{}
	if posts != nil {
		postList = *posts
	}
	totalPages := int((total + postsPerPage - 1) / postsPerPage)
	view := posttemplates.PostListView{
		Posts:      postList,
		Page:       pageInt,
		Total:      total,
		TotalPages: totalPages,
		Query:      search,
	}

	if handlers.IsHTMX(r) {
		handlers.RenderTemplate(w, r, posttemplates.PostListResults(view))
		return
	}
	handlers.RenderTemplate(w, r, posttemplates.PostListPage(view))
}
