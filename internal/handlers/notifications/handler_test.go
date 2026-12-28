package notifications

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"

	"github.com/go-chi/chi/v5"
)

type fakeNotificationStore struct {
	notifications []store.Notification
	nextID        uint
}

func (s *fakeNotificationStore) CreateNotification(n *store.Notification) error {
	s.nextID++
	n.ID = s.nextID
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	}
	s.notifications = append(s.notifications, *n)
	return nil
}
func (s *fakeNotificationStore) GetNotification(id uint, userID uint) (*store.Notification, error) {
	for _, n := range s.notifications {
		if n.ID == id && n.UserID == userID {
			copied := n
			return &copied, nil
		}
	}
	return nil, nil
}
func (s *fakeNotificationStore) GetNotifications(userID uint, limit int) ([]store.Notification, error) {
	result := []store.Notification{}
	for _, n := range s.notifications {
		if n.UserID == userID {
			result = append(result, n)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].ID > result[j].ID
	})
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}
func (s *fakeNotificationStore) CountUnreadNotifications(userID uint) (int64, error) {
	var count int64
	for _, n := range s.notifications {
		if n.UserID == userID && n.ReadAt == nil {
			count++
		}
	}
	return count, nil
}
func (s *fakeNotificationStore) MarkNotificationRead(userID uint, id uint, at time.Time) error {
	for i := range s.notifications {
		if s.notifications[i].ID == id && s.notifications[i].UserID == userID && s.notifications[i].ReadAt == nil {
			s.notifications[i].ReadAt = &at
		}
	}
	return nil
}
func (s *fakeNotificationStore) MarkAllNotificationsRead(userID uint, at time.Time) error {
	for i := range s.notifications {
		if s.notifications[i].UserID == userID && s.notifications[i].ReadAt == nil {
			s.notifications[i].ReadAt = &at
		}
	}
	return nil
}

func notificationRequest(method, target, notificationID string, user *store.User) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	if notificationID != "" {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("notificationId", notificationID)
		ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	}
	return req.WithContext(ctx)
}

func TestNotificationsListAndCount(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	readAt := now.Add(-time.Hour)
	st := &fakeNotificationStore{notifications: []store.Notification{
		{ID: 1, UserID: 7, Kind: store.NotificationKindAgenda, Title: "Herinnering: Borrel", Body: "Vandaag om 20:00", URL: "/agenda", CreatedAt: now},
		{ID: 2, UserID: 7, Kind: store.NotificationKindComment, Title: "Nieuwe reactie", URL: "/post/9", CreatedAt: now, ReadAt: &readAt},
		{ID: 3, UserID: 8, Kind: store.NotificationKindAgenda, Title: "Voor iemand anders", CreatedAt: now},
	}}
	handler := NewHandler(HandlerParams{Store: st, Now: func() time.Time { return now }})
	user := &store.User{ID: 7, UserType: "lid"}

	rec := httptest.NewRecorder()
	handler.List(rec, notificationRequest(http.MethodGet, "/meldingen", "", user))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Meldingen", "1 ongelezen melding", "Herinnering: Borrel", "Vandaag om 20:00", "Nieuwe reactie", "/meldingen/1/open", "Alles als gelezen markeren"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in notifications page", want)
		}
	}
	if strings.Contains(body, "Voor iemand anders") {
		t.Fatalf("did not expect another user's notification")
	}

	countRec := httptest.NewRecorder()
	handler.Count(countRec, notificationRequest(http.MethodGet, "/meldingen/teller", "", user))
	if countRec.Code != http.StatusOK || !strings.Contains(countRec.Body.String(), ">1<") {
		t.Fatalf("unexpected count response: %d %s", countRec.Code, countRec.Body.String())
	}
}

func TestNotificationsOpenMarksReadAndRedirectsSafely(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	st := &fakeNotificationStore{notifications: []store.Notification{
		{ID: 1, UserID: 7, Kind: store.NotificationKindAgenda, Title: "Borrel", URL: "/agenda", CreatedAt: now},
		{ID: 2, UserID: 7, Kind: store.NotificationKindComment, Title: "Extern", URL: "https://evil.example/", CreatedAt: now},
	}}
	handler := NewHandler(HandlerParams{Store: st, Now: func() time.Time { return now }})
	user := &store.User{ID: 7, UserType: "lid"}

	rec := httptest.NewRecorder()
	handler.Open(rec, notificationRequest(http.MethodGet, "/meldingen/1/open", "1", user))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/agenda" {
		t.Fatalf("open response = %d location=%q", rec.Code, rec.Header().Get("Location"))
	}
	if st.notifications[0].ReadAt == nil {
		t.Fatalf("expected notification to be marked read")
	}

	externalRec := httptest.NewRecorder()
	handler.Open(externalRec, notificationRequest(http.MethodGet, "/meldingen/2/open", "2", user))
	if externalRec.Code != http.StatusSeeOther || externalRec.Header().Get("Location") != "/meldingen" {
		t.Fatalf("external url should redirect safely, got %q", externalRec.Header().Get("Location"))
	}

	otherRec := httptest.NewRecorder()
	handler.Open(otherRec, notificationRequest(http.MethodGet, "/meldingen/1/open", "1", &store.User{ID: 8}))
	if otherRec.Code != http.StatusNotFound {
		t.Fatalf("other user open status = %d, want 404", otherRec.Code)
	}
}

func TestNotificationsMarkAllRead(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	st := &fakeNotificationStore{notifications: []store.Notification{
		{ID: 1, UserID: 7, Title: "A", CreatedAt: now},
		{ID: 2, UserID: 7, Title: "B", CreatedAt: now},
	}}
	handler := NewHandler(HandlerParams{Store: st, Now: func() time.Time { return now }})
	rec := httptest.NewRecorder()
	handler.MarkAllRead(rec, notificationRequest(http.MethodPost, "/meldingen/gelezen", "", &store.User{ID: 7}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("HX-Trigger") != "notificationsChanged" {
		t.Fatalf("expected HX-Trigger notificationsChanged, got %q", rec.Header().Get("HX-Trigger"))
	}
	if !strings.Contains(rec.Body.String(), "Geen ongelezen meldingen") {
		t.Fatalf("expected cleared unread state: %s", rec.Body.String())
	}
	for _, n := range st.notifications {
		if n.ReadAt == nil {
			t.Fatalf("expected notification %s to be read", strconv.FormatUint(uint64(n.ID), 10))
		}
	}
}

func TestNotificationsPopupShowsLatestFiveAndMarksAllRead(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	st := &fakeNotificationStore{}
	for i := 1; i <= 6; i++ {
		st.notifications = append(st.notifications, store.Notification{
			ID:        uint(i),
			UserID:    7,
			Kind:      store.NotificationKindAgenda,
			Title:     "Melding " + strconv.Itoa(i),
			CreatedAt: now.Add(time.Duration(i) * time.Minute),
		})
	}
	handler := NewHandler(HandlerParams{Store: st, Now: func() time.Time { return now }})

	rec := httptest.NewRecorder()
	handler.Popup(rec, notificationRequest(http.MethodGet, "/meldingen/popup", "", &store.User{ID: 7}))
	if rec.Code != http.StatusOK {
		t.Fatalf("popup status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected no-store cache header, got %q", rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("HX-Trigger") != "notificationsChanged" {
		t.Fatalf("expected notificationsChanged trigger, got %q", rec.Header().Get("HX-Trigger"))
	}
	body := rec.Body.String()
	for _, want := range []string{"Melding 6", "Melding 5", "Melding 4", "Melding 3", "Melding 2", "Alle meldingen bekijken", `data-notification-close`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in popup body", want)
		}
	}
	if strings.Contains(body, "Melding 1") {
		t.Fatalf("popup should only show latest five notifications")
	}
	for _, n := range st.notifications {
		if n.ReadAt == nil {
			t.Fatalf("expected notification %d to be marked read after opening popup", n.ID)
		}
	}

	countRec := httptest.NewRecorder()
	handler.Count(countRec, notificationRequest(http.MethodGet, "/meldingen/teller", "", &store.User{ID: 7}))
	if strings.Contains(countRec.Body.String(), ">") {
		t.Fatalf("expected empty badge after popup marked all read, got %q", countRec.Body.String())
	}
}
