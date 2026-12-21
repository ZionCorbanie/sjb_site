package handlertest

import "sjb_site/internal/store"

// ActivityStore is an in-memory ActivityStore stub for handler tests.
type ActivityStore struct {
	Entries []store.ActivityLog
}

func (s *ActivityStore) LogActivity(entry *store.ActivityLog) error {
	s.Entries = append(s.Entries, *entry)
	return nil
}

func (s *ActivityStore) GetActivities(filter store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	return nil, 0, nil
}

func (s *ActivityStore) GetRecentActivities(limit int) (*[]store.ActivityLog, error) {
	return nil, nil
}
