package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"
	posttemplates "sjb_site/internal/templates/posts"

	"github.com/go-chi/chi/v5"
)

type PostHandler struct {
	postStore     store.PostStore
	activityStore store.ActivityStore
}

type PostHandlerParam struct {
	PostStore     store.PostStore
	ActivityStore store.ActivityStore
}

func NewPostHandler(params PostHandlerParam) *PostHandler {
	return &PostHandler{
		postStore:     params.PostStore,
		activityStore: params.ActivityStore,
	}
}

func (h *PostHandler) New(w http.ResponseWriter, r *http.Request) {
	handlers.RenderCardPage(w, r, "Post toevoegen", posttemplates.PostForm(nil))
}

func (h *PostHandler) Create(w http.ResponseWriter, r *http.Request) {
	author := middleware.GetUser(r.Context())
	if author == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Unable to parse form", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	content := r.FormValue("content")
	published := r.FormValue("publiek") == "on"
	external := r.FormValue("extern") == "on"

	if title == "" || content == "" {
		http.Error(w, "Title and content are required", http.StatusBadRequest)
		return
	}

	post := &store.Post{
		Author:    *author,
		AuthorID:  author.ID,
		Title:     title,
		Content:   content,
		Date:      time.Now(),
		Published: published,
		External:  external,
	}

	imagePath, uploaded, err := handlers.SaveUploadedImage(r, "image", "static/uploads/posts", "")
	if err != nil {
		http.Error(w, "Unable to save image", http.StatusInternalServerError)
		return
	}
	if uploaded {
		post.Image = imagePath
	} else {
		post.Image = "/static/img/placeholder-group.png"
	}

	if err := h.postStore.CreatePost(post); err != nil {
		http.Error(w, "Error creating post", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "post", "created", post.ID, fmt.Sprintf("Post “%s” aangemaakt", post.Title))
	handlers.SendPopup(w, "Post aangemaakt")
	w.Header().Set("HX-Redirect", fmt.Sprintf("/post/%d", post.ID))
	w.WriteHeader(http.StatusOK)
}

func (h *PostHandler) Delete(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")

	if !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	post, err := h.postStore.GetPost(postID)
	if err != nil {
		http.Error(w, "Post not found", http.StatusNotFound)
		return
	}

	handlers.RemoveUploadedImage(post.Image, "static/uploads/posts")

	if err := h.postStore.DeletePost(postID); err != nil {
		http.Error(w, "Error deleting post", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "post", "deleted", post.ID, fmt.Sprintf("Post “%s” verwijderd", post.Title))
	handlers.SendPopup(w, "Post verwijderd")
	w.Header().Set("HX-Redirect", "/posts")
	w.WriteHeader(http.StatusOK)
}

func (h *PostHandler) Edit(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")
	post, err := h.postStore.GetPost(postID)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
		return
	}

	c := posttemplates.PostForm(post)
	handlers.RenderTemplate(w, r, templates.NoFooter(components.Card(c), "Sint Jansbrug - post maken"))
}

func (h *PostHandler) Patch(w http.ResponseWriter, r *http.Request) {
	postID, err := strconv.ParseUint(chi.URLParam(r, "postId"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid post id", http.StatusBadRequest)
		return
	}

	if !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Unable to parse form", http.StatusBadRequest)
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	content := r.FormValue("content")
	published := r.FormValue("publiek") == "on"
	external := r.FormValue("extern") == "on"

	if title == "" || content == "" {
		http.Error(w, "Title and content are required", http.StatusBadRequest)
		return
	}

	oldPost, err := h.postStore.GetPost(chi.URLParam(r, "postId"))
	if err != nil {
		http.Error(w, "Post not found", http.StatusNotFound)
		return
	}

	postPatch := store.Post{
		ID:        uint(postID),
		Title:     title,
		Content:   content,
		Image:     oldPost.Image,
		Published: published,
		External:  external,
	}

	imagePath, uploaded, err := handlers.SaveUploadedImage(r, "image", "static/uploads/posts", oldPost.Image)
	if err != nil {
		http.Error(w, "Unable to save image", http.StatusInternalServerError)
		return
	}
	if uploaded {
		postPatch.Image = imagePath
	}

	if err := h.postStore.PatchPost(postPatch); err != nil {
		http.Error(w, "Error updating post", http.StatusInternalServerError)
		return
	}

	handlers.RecordActivity(h.activityStore, r, "post", "updated", oldPost.ID, fmt.Sprintf("Post “%s” aangepast", title))
	handlers.SendPopup(w, "Post aangepast")
	w.Header().Set("HX-Redirect", fmt.Sprintf("/post/%d", postID))
	w.WriteHeader(http.StatusOK)
}
