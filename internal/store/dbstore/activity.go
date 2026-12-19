package dbstore

import (
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type ActivityStore struct {
	db *gorm.DB
}

type ActivityStoreParams struct {
	DB *gorm.DB
}

func NewActivityStore(params ActivityStoreParams) *ActivityStore {
	return &ActivityStore{
		db: params.DB,
	}
}

func (s *ActivityStore) LogActivity(entry *store.ActivityLog) error {
	return s.db.Create(entry).Error
}

func (s *ActivityStore) GetActivities(filter store.ActivityFilter) (*[]store.ActivityLog, int64, error) {
	base := func() *gorm.DB {
		query := s.db.Model(&store.ActivityLog{})
		if filter.EntityType != "" {
			query = query.Where("entity_type = ?", filter.EntityType)
		}
		if filter.Search != "" {
			like := "%" + filter.Search + "%"
			query = query.Where("summary LIKE ? OR actor_name LIKE ?", like, like)
		}
		return query
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	perPage := filter.PerPage
	if perPage <= 0 {
		perPage = 20
	}
	page := filter.Page
	if page < 0 {
		page = 0
	}

	var entries []store.ActivityLog
	err := base().
		Order("created_at DESC, id DESC").
		Offset(page * perPage).
		Limit(perPage).
		Find(&entries).Error
	return &entries, total, err
}

func (s *ActivityStore) GetRecentActivities(limit int) (*[]store.ActivityLog, error) {
	var entries []store.ActivityLog
	if limit <= 0 {
		limit = 8
	}
	err := s.db.Order("created_at DESC, id DESC").Limit(limit).Find(&entries).Error
	return &entries, err
}
