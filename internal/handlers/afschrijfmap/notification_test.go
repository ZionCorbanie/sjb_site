package afschrijfmap

import (
	"net/http/httptest"
	"testing"

	"sjb_site/internal/store"
)

type recordingAfschrijfNotificationStore struct {
	store.NotificationStore
	notifications []store.Notification
}

func (s *recordingAfschrijfNotificationStore) CreateNotification(notification *store.Notification) error {
	s.notifications = append(s.notifications, *notification)
	return nil
}

func TestReservationMailAlsoCreatesInAppNotification(t *testing.T) {
	notifications := &recordingAfschrijfNotificationStore{}
	handler := NewHandler(HandlerParams{NotificationStore: notifications})
	req := httptest.NewRequest("GET", "http://localhost/leden/afschrijfmap/nieuw", nil)
	recipient := store.User{ID: 7, FirstName: "Emma", LastName: "Smit", Email: "emma@sjb.local"}
	reservation := store.AfschrijfReservation{ID: 3, Title: "Borrel", Grouping: "Jaarclub", Date: "2026-12-28", StartSlot: 14, EndSlot: 18, Status: store.ReservationStatusPending}

	handler.sendReservationMail(req, recipient, "Afschrijfmap: aanvraag ontvangen - Borrel", "Je aanvraag is ontvangen.", reservation, nil, []string{"2026-12-28"})

	if len(notifications.notifications) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifications.notifications))
	}
	got := notifications.notifications[0]
	if got.UserID != 7 || got.Kind != store.NotificationKindAfschrijfmap || got.Title != "Afschrijfmap: aanvraag ontvangen - Borrel" || got.URL != "/leden/afschrijfmap/mijn" {
		t.Fatalf("unexpected notification: %+v", got)
	}
}
