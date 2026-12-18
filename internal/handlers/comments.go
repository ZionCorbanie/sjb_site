package handlers

import (
	"net/http"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

type CommentHandler struct {
	commentStore store.CommentStore
}

type CommentHandlerParams struct {
	CommentStore store.CommentStore
}

func NewCommentHandler(params CommentHandlerParams) *CommentHandler {
	return &CommentHandler{
		commentStore: params.CommentStore,
	}
}

func (h *CommentHandler) List(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")
	comments, err := h.commentStore.GetCommentsByPost(postID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	RenderTemplate(w, r, templates.Comments(comments))
}

func (h *CommentHandler) Create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		RenderStatusTemplate(w, r, http.StatusBadRequest, templates.CommentError("Ongeldig formulier"))
		return
	}

	postID, err := strconv.ParseUint(chi.URLParam(r, "postId"), 10, 64)
	if err != nil {
		RenderStatusTemplate(w, r, http.StatusBadRequest, templates.CommentError("Ongeldige post"))
		return
	}

	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	content := strings.TrimSpace(r.Form.Get("content"))
	if content == "" {
		RenderStatusTemplate(w, r, http.StatusBadRequest, templates.CommentError("Comment mag niet leeg zijn"))
		return
	}

	comment := &store.Comment{
		Content:  content,
		Date:     time.Now(),
		Author:   *user,
		PostID:   uint(postID),
		AuthorID: user.ID,
	}

	if err := h.commentStore.CreateComment(comment); err != nil {
		RenderStatusTemplate(w, r, http.StatusBadRequest, templates.CommentError(err.Error()))
		return
	}

	postIDString := strconv.FormatUint(postID, 10)
	comments, err := h.commentStore.GetCommentsByPost(postIDString)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	RenderTemplate(w, r, templates.Comments(comments))
}

func (h *CommentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	commentID := chi.URLParam(r, "commentId")
	postID := chi.URLParam(r, "postId")

	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	comment, err := h.commentStore.GetComment(commentID)
	if err != nil {
		http.Error(w, "Comment not found", http.StatusNotFound)
		return
	}

	if comment.Author.ID != user.ID && !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := h.commentStore.DeleteComment(commentID); err != nil {
		http.Error(w, "Error deleting comment", http.StatusInternalServerError)
		return
	}

	comments, err := h.commentStore.GetCommentsByPost(postID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	RenderTemplate(w, r, templates.Comments(comments))
}
