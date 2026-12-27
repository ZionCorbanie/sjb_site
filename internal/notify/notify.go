// Package notify creates in-app notifications without making callers depend on
// a specific handler. Failures are logged and never break the main action.
package notify

import (
	"log/slog"
	"strings"

	"sjb_site/internal/format"
	"sjb_site/internal/store"
)

func Send(notificationStore store.NotificationStore, notification store.Notification) {
	if notificationStore == nil || notification.UserID == 0 || strings.TrimSpace(notification.Title) == "" {
		return
	}
	notification.Title = format.Truncate(strings.TrimSpace(notification.Title), 255)
	notification.Body = format.Truncate(strings.TrimSpace(notification.Body), 512)
	if len(notification.URL) > 512 {
		notification.URL = notification.URL[:512]
	}
	if notification.Kind == "" {
		notification.Kind = "algemeen"
	}
	if err := notificationStore.CreateNotification(&notification); err != nil {
		slog.Warn("In-app melding opslaan mislukt", slog.Uint64("user_id", uint64(notification.UserID)), slog.Any("err", err))
	}
}
