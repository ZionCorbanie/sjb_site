package content

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/format"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/notify"
	"sjb_site/internal/store"
	posttemplates "sjb_site/internal/templates/posts"

	"github.com/go-chi/chi/v5"
)

type CommentHandler struct {
	commentStore      store.CommentStore
	activityStore     store.ActivityStore
	postStore         store.PostStore
	notificationStore store.NotificationStore
}

type CommentHandlerParams struct {
	CommentStore      store.CommentStore
	ActivityStore     store.ActivityStore
	PostStore         store.PostStore
	NotificationStore store.NotificationStore
}

func NewCommentHandler(params CommentHandlerParams) *CommentHandler {
	return &CommentHandler{
		commentStore:      params.CommentStore,
		activityStore:     params.ActivityStore,
		postStore:         params.PostStore,
		notificationStore: params.NotificationStore,
	}
}

func (h *CommentHandler) List(w http.ResponseWriter, r *http.Request) {
	postID := chi.URLParam(r, "postId")
	comments, err := h.commentStore.GetCommentsByPost(postID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, posttemplates.Comments(comments))
}

func (h *CommentHandler) Create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, posttemplates.CommentError("Ongeldig formulier"))
		return
	}

	postID, err := strconv.ParseUint(chi.URLParam(r, "postId"), 10, 64)
	if err != nil {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, posttemplates.CommentError("Ongeldig bericht"))
		return
	}

	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}

	content := strings.TrimSpace(r.Form.Get("content"))
	if content == "" {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, posttemplates.CommentError("Reactie mag niet leeg zijn"))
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
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, posttemplates.CommentError(err.Error()))
		return
	}

	postIDString := strconv.FormatUint(postID, 10)
	if h.postStore != nil && h.notificationStore != nil {
		if post, postErr := h.postStore.GetPost(postIDString); postErr == nil && post != nil && post.AuthorID != 0 && post.AuthorID != user.ID {
			authorName := format.PersonNameOr(user.FirstName, user.LastName, user.Username)
			notify.Send(h.notificationStore, store.Notification{
				UserID: post.AuthorID,
				Kind:   store.NotificationKindComment,
				Title:  fmt.Sprintf("Nieuwe reactie op “%s”", post.Title),
				Body:   fmt.Sprintf("%s reageerde: %s", authorName, format.Truncate(content, 180)),
				URL:    format.PostLink(post.ID),
			})
		}
	}
	comments, err := h.commentStore.GetCommentsByPost(postIDString)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, posttemplates.Comments(comments))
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

	if middleware.IsAdmin(r.Context()) {
		author := strings.TrimSpace(comment.Author.FirstName + " " + comment.Author.LastName)
		if author == "" {
			author = comment.Author.Username
		}
		handlers.RecordActivity(h.activityStore, r, "comment", "deleted", comment.ID, fmt.Sprintf("Reactie van “%s” verwijderd: “%s”", author, strings.TrimSpace(comment.Content)))
	}

	comments, err := h.commentStore.GetCommentsByPost(postID)
	if err != nil {
		http.Error(w, "Error getting comments", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, posttemplates.Comments(comments))
}
