package dbstore

import (
	"errors"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type DownloadStore struct {
	db *gorm.DB
}

type DownloadStoreParams struct {
	DB *gorm.DB
}

func NewDownloadStore(params DownloadStoreParams) *DownloadStore {
	return &DownloadStore{db: params.DB}
}

func (s *DownloadStore) ListDownloadSections() (*[]store.DownloadSection, error) {
	var sections []store.DownloadSection
	if err := s.db.Order("position ASC, id ASC").Find(&sections).Error; err != nil {
		return nil, err
	}
	return &sections, nil
}

func (s *DownloadStore) GetDownloadSection(id uint) (*store.DownloadSection, error) {
	var section store.DownloadSection
	if err := s.db.First(&section, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &section, nil
}

func (s *DownloadStore) CreateDownloadSection(section *store.DownloadSection) error {
	return s.db.Create(section).Error
}

func (s *DownloadStore) UpdateDownloadSection(section *store.DownloadSection) error {
	return s.db.Model(&store.DownloadSection{}).
		Where("id = ?", section.ID).
		Updates(map[string]any{
			"title":       section.Title,
			"description": section.Description,
			"position":    section.Position,
		}).Error
}

func (s *DownloadStore) DeleteDownloadSection(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var subsectionIDs []uint
		if err := tx.Model(&store.DownloadSubsection{}).
			Where("section_id = ?", id).
			Pluck("id", &subsectionIDs).Error; err != nil {
			return err
		}
		if len(subsectionIDs) > 0 {
			if err := tx.Where("subsection_id IN ?", subsectionIDs).Delete(&store.DownloadItem{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("section_id = ?", id).Delete(&store.DownloadSubsection{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.DownloadSection{}, id).Error
	})
}

func (s *DownloadStore) ListDownloadSubsections() (*[]store.DownloadSubsection, error) {
	var subsections []store.DownloadSubsection
	if err := s.db.Order("position ASC, id ASC").Find(&subsections).Error; err != nil {
		return nil, err
	}
	return &subsections, nil
}

func (s *DownloadStore) GetDownloadSubsection(id uint) (*store.DownloadSubsection, error) {
	var subsection store.DownloadSubsection
	if err := s.db.First(&subsection, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &subsection, nil
}

func (s *DownloadStore) CreateDownloadSubsection(subsection *store.DownloadSubsection) error {
	return s.db.Create(subsection).Error
}

func (s *DownloadStore) UpdateDownloadSubsection(subsection *store.DownloadSubsection) error {
	return s.db.Model(&store.DownloadSubsection{}).
		Where("id = ?", subsection.ID).
		Updates(map[string]any{
			"section_id": subsection.SectionID,
			"title":      subsection.Title,
			"position":   subsection.Position,
		}).Error
}

func (s *DownloadStore) DeleteDownloadSubsection(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("subsection_id = ?", id).Delete(&store.DownloadItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.DownloadSubsection{}, id).Error
	})
}

func (s *DownloadStore) ListDownloadItems() (*[]store.DownloadItem, error) {
	var items []store.DownloadItem
	if err := s.db.Order("position ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return &items, nil
}

func (s *DownloadStore) GetDownloadItem(id uint) (*store.DownloadItem, error) {
	var item store.DownloadItem
	if err := s.db.First(&item, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *DownloadStore) CreateDownloadItem(item *store.DownloadItem) error {
	return s.db.Create(item).Error
}

func (s *DownloadStore) UpdateDownloadItem(item *store.DownloadItem) error {
	return s.db.Model(&store.DownloadItem{}).
		Where("id = ?", item.ID).
		Updates(map[string]any{
			"subsection_id": item.SubsectionID,
			"title":         item.Title,
			"description":   item.Description,
			"filename":      item.Filename,
			"original_name": item.OriginalName,
			"size":          item.Size,
			"position":      item.Position,
		}).Error
}

func (s *DownloadStore) DeleteDownloadItem(id uint) error {
	return s.db.Delete(&store.DownloadItem{}, id).Error
}
