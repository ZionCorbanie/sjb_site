package handlers

import (
	"log/slog"
	"net/http"
	"sjb_site/internal/format"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"strings"
)

const activityTextLimit = 255

// RecordActivity stores a meaningful mutation in the admin activity log.
// Logging failures must never break the action that was already performed.
func RecordActivity(activityStore store.ActivityStore, r *http.Request, entityType, action string, entityID uint, summary string) {
	if activityStore == nil {
		return
	}

	actor := middleware.GetUser(r.Context())
	if actor == nil {
		return
	}

	actorName := strings.TrimSpace(actor.FirstName + " " + actor.LastName)
	if actorName == "" {
		actorName = actor.Username
	}

	entry := &store.ActivityLog{
		ActorID:    actor.ID,
		ActorName:  format.Truncate(actorName, activityTextLimit),
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		Summary:    format.Truncate(strings.TrimSpace(summary), activityTextLimit),
	}

	if err := activityStore.LogActivity(entry); err != nil {
		slog.Warn("Failed to record activity", slog.Any("err", err))
	}
}
