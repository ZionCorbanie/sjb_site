package notifications

import (
	"net/http"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	notificationtemplates "sjb_site/internal/templates/notifications"
)

type Handler struct {
	store store.NotificationStore
	now   func() time.Time
}

type HandlerParams struct {
	Store store.NotificationStore
	Now   func() time.Time
}

func NewHandler(params HandlerParams) *Handler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &Handler{store: params.Store, now: now}
}

func setNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	notifications, err := h.store.GetNotifications(user.ID, 100)
	if err != nil {
		http.Error(w, "Error getting notifications", http.StatusInternalServerError)
		return
	}
	unread, err := h.store.CountUnreadNotifications(user.ID)
	if err != nil {
		http.Error(w, "Error counting notifications", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, notificationtemplates.NotificationsPage(notifications, unread))
}

func (h *Handler) Count(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	unread, err := h.store.CountUnreadNotifications(user.ID)
	if err != nil {
		http.Error(w, "Error counting notifications", http.StatusInternalServerError)
		return
	}
	handlers.RenderTemplate(w, r, notificationtemplates.NotificationBadge(unread))
}

func (h *Handler) Popup(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	notifications, err := h.store.GetNotifications(user.ID, 5)
	if err != nil {
		http.Error(w, "Error getting notifications", http.StatusInternalServerError)
		return
	}
	if err := h.store.MarkAllNotificationsRead(user.ID, h.now()); err != nil {
		http.Error(w, "Error updating notifications", http.StatusInternalServerError)
		return
	}
	w.Header().Set("HX-Trigger", "notificationsChanged")
	handlers.RenderTemplate(w, r, notificationtemplates.NotificationPopup(notifications))
}

func (h *Handler) Open(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	notificationID, err := handlers.ParsePathID(r, "notificationId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	notification, err := h.store.GetNotification(notificationID, user.ID)
	if err != nil {
		http.Error(w, "Error getting notification", http.StatusInternalServerError)
		return
	}
	if notification == nil {
		http.NotFound(w, r)
		return
	}
	if err := h.store.MarkNotificationRead(user.ID, notification.ID, h.now()); err != nil {
		http.Error(w, "Error updating notification", http.StatusInternalServerError)
		return
	}
	target := "/meldingen"
	if strings.HasPrefix(notification.URL, "/") && !strings.HasPrefix(notification.URL, "//") {
		target = notification.URL
	}
	w.Header().Set("HX-Trigger", "notificationsChanged")
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *Handler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	if err := h.store.MarkAllNotificationsRead(user.ID, h.now()); err != nil {
		http.Error(w, "Error updating notifications", http.StatusInternalServerError)
		return
	}
	notifications, err := h.store.GetNotifications(user.ID, 100)
	if err != nil {
		http.Error(w, "Error getting notifications", http.StatusInternalServerError)
		return
	}
	unread, err := h.store.CountUnreadNotifications(user.ID)
	if err != nil {
		http.Error(w, "Error counting notifications", http.StatusInternalServerError)
		return
	}
	w.Header().Set("HX-Trigger", "notificationsChanged")
	handlers.RenderTemplate(w, r, notificationtemplates.NotificationsContent(notifications, unread))
}
