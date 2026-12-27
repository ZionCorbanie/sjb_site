package content

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"sjb_site/internal/store"
)

type commentNotificationCommentStore struct {
	store.CommentStore
	comments []store.Comment
	nextID   uint
}

func (s *commentNotificationCommentStore) CreateComment(comment *store.Comment) error {
	s.nextID++
	comment.ID = s.nextID
	s.comments = append(s.comments, *comment)
	return nil
}

func (s *commentNotificationCommentStore) GetCommentsByPost(postID string) (*[]store.Comment, error) {
	result := []store.Comment{}
	for _, comment := range s.comments {
		if strconv.FormatUint(uint64(comment.PostID), 10) == postID {
			result = append(result, comment)
		}
	}
	return &result, nil
}

type commentNotificationPostStore struct {
	store.PostStore
	post store.Post
}

func (s *commentNotificationPostStore) GetPost(string) (*store.Post, error) {
	copied := s.post
	return &copied, nil
}

type commentNotificationStore struct {
	store.NotificationStore
	notifications []store.Notification
}

func (s *commentNotificationStore) CreateNotification(notification *store.Notification) error {
	s.notifications = append(s.notifications, *notification)
	return nil
}

func TestPostCommentNotifiesPostAuthor(t *testing.T) {
	commentStore := &commentNotificationCommentStore{}
	postStore := &commentNotificationPostStore{post: store.Post{ID: 9, Title: "Lustrum", AuthorID: 5}}
	notificationStore := &commentNotificationStore{}
	handler := NewCommentHandler(CommentHandlerParams{
		CommentStore:      commentStore,
		PostStore:         postStore,
		NotificationStore: notificationStore,
	})
	user := &store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Username: "emma.smit"}
	rec := httptest.NewRecorder()
	handler.Create(rec, promoRequest(http.MethodPost, "/comments/9", url.Values{"content": {"Gezellig!"}}, map[string]string{"postId": "9"}, user))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(notificationStore.notifications) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notificationStore.notifications))
	}
	got := notificationStore.notifications[0]
	if got.UserID != 5 || got.Kind != store.NotificationKindComment || !strings.Contains(got.Title, "Lustrum") || got.URL != "/post/9" || !strings.Contains(got.Body, "Gezellig!") {
		t.Fatalf("unexpected notification: %+v", got)
	}
}
