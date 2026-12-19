package dbstore

import (
	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type StatsStore struct {
	db *gorm.DB
}

type StatsStoreParams struct {
	DB *gorm.DB
}

func NewStatsStore(params StatsStoreParams) *StatsStore {
	return &StatsStore{
		db: params.DB,
	}
}

func (s *StatsStore) GetAdminStats() (store.AdminStats, error) {
	var stats store.AdminStats

	queries := []struct {
		value *int64
		query *gorm.DB
	}{
		{&stats.Users, s.db.Model(&store.User{})},
		{&stats.Groups, s.db.Model(&store.Group{})},
		{&stats.Posts, s.db.Model(&store.Post{})},
		{&stats.Comments, s.db.Model(&store.Comment{})},
		{&stats.Polls, s.db.Model(&store.Poll{})},
		{&stats.Promos, s.db.Model(&store.Promo{})},
	}

	for _, item := range queries {
		if err := item.query.Count(item.value).Error; err != nil {
			return store.AdminStats{}, err
		}
	}

	return stats, nil
}
