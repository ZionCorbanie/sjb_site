package agenda

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/mail"
	"sjb_site/internal/store"
)

type recordingMailer struct {
	messages []mail.Message
}

type recordingNotificationStore struct {
	store.NotificationStore
	notifications []store.Notification
}

func (s *recordingNotificationStore) CreateNotification(notification *store.Notification) error {
	s.notifications = append(s.notifications, *notification)
	return nil
}

func (m *recordingMailer) SendMail(_ context.Context, message mail.Message) error {
	m.messages = append(m.messages, message)
	return nil
}

type reminderTestStore struct {
	store.CalendarStore
	events    []store.CalendarItem
	attendees map[uint][]store.User
	reminders map[string]bool
}

func (s *reminderTestStore) GetCalendarItemsStartingBetween(from, to time.Time) ([]store.CalendarItem, error) {
	items := []store.CalendarItem{}
	for _, event := range s.events {
		if event.StartDate.After(from) && !event.StartDate.After(to) {
			items = append(items, event)
		}
	}
	return items, nil
}

func (s *reminderTestStore) GetCalendarAttendees(eventID uint) ([]store.User, error) {
	return append([]store.User(nil), s.attendees[eventID]...), nil
}

func reminderKey(eventID, userID uint, kind string) string {
	return strconv.FormatUint(uint64(eventID), 10) + ":" + strconv.FormatUint(uint64(userID), 10) + ":" + kind
}

func (s *reminderTestStore) HasCalendarReminder(eventID, userID uint, kind string) (bool, error) {
	return s.reminders[reminderKey(eventID, userID, kind)], nil
}

func (s *reminderTestStore) RecordCalendarReminder(reminder *store.CalendarReminder) error {
	s.reminders[reminderKey(reminder.CalendarItemID, reminder.UserID, reminder.Kind)] = true
	return nil
}

func TestReminderNotifierSendsDayBeforeAndSoonOnlyOnce(t *testing.T) {
	start := time.Date(2026, 12, 28, 20, 0, 0, 0, time.Local)
	eventStore := &reminderTestStore{
		events: []store.CalendarItem{{
			ID:          5,
			Title:       "Feestavond",
			Description: "Gezellig dansen",
			StartDate:   start,
			EndDate:     start.Add(4 * time.Hour),
			Location:    "Sociëteit",
		}},
		attendees: map[uint][]store.User{
			5: {
				{ID: 1, FirstName: "Emma", LastName: "Smit", Email: "emma@sjb.local"},
				{ID: 2, FirstName: "Daan", LastName: "Visser", Email: "daan@sjb.local"},
				{ID: 3, FirstName: "Zonder", LastName: "Mail", Email: ""},
			},
		},
		reminders: map[string]bool{},
	}
	mailer := &recordingMailer{}
	notificationStore := &recordingNotificationStore{}
	notifier := NewReminderNotifier(ReminderNotifierParams{
		Store:             eventStore,
		NotificationStore: notificationStore,
		Mailer:            mailer,
		BaseURL:           "https://sjb.local",
	})

	dayBefore := start.Add(-20 * time.Hour)
	sent, err := notifier.SendDue(context.Background(), dayBefore)
	if err != nil {
		t.Fatalf("SendDue: %v", err)
	}
	if sent != 2 || len(mailer.messages) != 2 {
		t.Fatalf("day-before sent=%d messages=%d, want 2", sent, len(mailer.messages))
	}
	for _, message := range mailer.messages {
		if !strings.Contains(message.Subject, "Feestavond") || !strings.Contains(message.TextBody, "https://sjb.local/agenda") || !strings.Contains(message.TextBody, "Sociëteit") {
			t.Fatalf("unexpected reminder mail: %+v", message)
		}
	}

	sent, err = notifier.SendDue(context.Background(), dayBefore.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("SendDue duplicate: %v", err)
	}
	if sent != 0 || len(mailer.messages) != 2 {
		t.Fatalf("duplicate send sent=%d messages=%d, want 0/2", sent, len(mailer.messages))
	}

	soon := start.Add(-2 * time.Hour)
	sent, err = notifier.SendDue(context.Background(), soon)
	if err != nil {
		t.Fatalf("SendDue soon: %v", err)
	}
	if sent != 2 || len(mailer.messages) != 4 {
		t.Fatalf("soon sent=%d messages=%d, want 2/4", sent, len(mailer.messages))
	}
	for _, message := range mailer.messages[2:] {
		if !strings.Contains(message.TextBody, "Over een paar uur") {
			t.Fatalf("expected soon reminder text, got %q", message.TextBody)
		}
	}
	if len(notificationStore.notifications) != 4 {
		t.Fatalf("in-app notifications = %d, want 4", len(notificationStore.notifications))
	}
	for _, notification := range notificationStore.notifications {
		if notification.UserID == 0 || notification.Kind != store.NotificationKindAgenda || !strings.Contains(notification.Title, "Feestavond") {
			t.Fatalf("unexpected notification: %+v", notification)
		}
	}

	sent, err = notifier.SendDue(context.Background(), soon.Add(time.Minute))
	if err != nil {
		t.Fatalf("SendDue duplicate soon: %v", err)
	}
	if sent != 0 || len(mailer.messages) != 4 {
		t.Fatalf("duplicate soon sent=%d messages=%d, want 0/4", sent, len(mailer.messages))
	}
}

func TestReminderNotifierSkipsEventsOutsideWindow(t *testing.T) {
	start := time.Date(2026, 12, 30, 20, 0, 0, 0, time.Local)
	eventStore := &reminderTestStore{
		events: []store.CalendarItem{{ID: 9, Title: "Ver weg", StartDate: start}},
		attendees: map[uint][]store.User{
			9: {{ID: 1, Email: "emma@sjb.local"}},
		},
		reminders: map[string]bool{},
	}
	mailer := &recordingMailer{}
	notifier := NewReminderNotifier(ReminderNotifierParams{Store: eventStore, Mailer: mailer})

	sent, err := notifier.SendDue(context.Background(), start.Add(-48*time.Hour))
	if err != nil {
		t.Fatalf("SendDue: %v", err)
	}
	if sent != 0 || len(mailer.messages) != 0 {
		t.Fatalf("expected no reminder outside window, sent=%d messages=%d", sent, len(mailer.messages))
	}
}
