package handlers

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
)

type stubActivityStore struct {
	entries []store.ActivityLog
}

func (s *stubActivityStore) LogActivity(entry *store.ActivityLog) error {
	s.entries = append(s.entries, *entry)
	return nil
}

func (s *stubActivityStore) GetActivities(filter store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return nil, 0, nil
}

func (s *stubActivityStore) GetRecentActivities(limit int) (*[]store.ActivityLog, error) {
	return nil, nil
}

func TestRecordActivityStoresActorAndMetadata(t *testing.T) {
	activityStore := &stubActivityStore{}
	req := httptest.NewRequest("POST", "/admin/posts/12/status", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &store.User{
		ID:        4,
		FirstName: "Sanne",
		LastName:  "Bakker",
	}))

	RecordActivity(activityStore, req, "post", "updated", 12, "Post “Test” aangepast")

	if len(activityStore.entries) != 1 {
		t.Fatalf("expected 1 activity entry, got %d", len(activityStore.entries))
	}
	entry := activityStore.entries[0]
	if entry.ActorID != 4 || entry.ActorName != "Sanne Bakker" {
		t.Fatalf("unexpected actor: %+v", entry)
	}
	if entry.EntityType != "post" || entry.EntityID != 12 || entry.Action != "updated" {
		t.Fatalf("unexpected metadata: %+v", entry)
	}
	if entry.Summary != "Post “Test” aangepast" {
		t.Fatalf("unexpected summary: %q", entry.Summary)
	}
}

func TestRecordActivityTruncatesLongText(t *testing.T) {
	activityStore := &stubActivityStore{}
	req := httptest.NewRequest("POST", "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserKey, &store.User{
		ID:        1,
		FirstName: strings.Repeat("a", 200),
		LastName:  strings.Repeat("b", 200),
	}))

	RecordActivity(activityStore, req, "post", "created", 1, strings.Repeat("x", 400))

	entry := activityStore.entries[0]
	if len([]rune(entry.ActorName)) != activityTextLimit {
		t.Fatalf("expected actor name at limit %d, got %d", activityTextLimit, len([]rune(entry.ActorName)))
	}
	if len([]rune(entry.Summary)) != activityTextLimit {
		t.Fatalf("expected summary at limit %d, got %d", activityTextLimit, len([]rune(entry.Summary)))
	}
	if !strings.HasSuffix(entry.Summary, "...") {
		t.Fatalf("expected truncated summary to end with ellipsis, got %q", entry.Summary)
	}
}
