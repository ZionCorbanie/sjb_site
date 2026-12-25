package dbstore

import (
	"errors"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type BromtolStore struct {
	db *gorm.DB
}

type BromtolStoreParams struct {
	DB *gorm.DB
}

func NewBromtolStore(params BromtolStoreParams) *BromtolStore {
	return &BromtolStore{db: params.DB}
}

func (s *BromtolStore) ListBromtols() (*[]store.Bromtol, error) {
	var bromtols []store.Bromtol
	if err := s.db.Order("date DESC, id DESC").Find(&bromtols).Error; err != nil {
		return nil, err
	}
	return &bromtols, nil
}

func (s *BromtolStore) GetBromtol(id uint) (*store.Bromtol, error) {
	var bromtol store.Bromtol
	if err := s.db.First(&bromtol, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &bromtol, nil
}

func (s *BromtolStore) CreateBromtol(bromtol *store.Bromtol) error {
	return s.db.Create(bromtol).Error
}

func (s *BromtolStore) UpdateBromtol(bromtol *store.Bromtol) error {
	return s.db.Model(&store.Bromtol{}).
		Where("id = ?", bromtol.ID).
		Updates(map[string]any{
			"title":     bromtol.Title,
			"filename":  bromtol.Filename,
			"thumbnail": bromtol.Thumbnail,
			"date":      bromtol.Date,
		}).Error
}

func (s *BromtolStore) DeleteBromtol(id uint) error {
	return s.db.Delete(&store.Bromtol{}, id).Error
}
