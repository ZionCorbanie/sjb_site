package dbstore

import (
	"errors"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type MusicStore struct {
	db *gorm.DB
}

type MusicStoreParams struct {
	DB *gorm.DB
}

func NewMusicStore(params MusicStoreParams) *MusicStore {
	return &MusicStore{db: params.DB}
}

func (s *MusicStore) ListMusicSections() (*[]store.MusicSection, error) {
	var sections []store.MusicSection
	if err := s.db.Order("position ASC, id ASC").Find(&sections).Error; err != nil {
		return nil, err
	}
	return &sections, nil
}

func (s *MusicStore) GetMusicSection(id uint) (*store.MusicSection, error) {
	var section store.MusicSection
	if err := s.db.First(&section, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &section, nil
}

func (s *MusicStore) CreateMusicSection(section *store.MusicSection) error {
	return s.db.Create(section).Error
}

func (s *MusicStore) UpdateMusicSection(section *store.MusicSection) error {
	return s.db.Model(&store.MusicSection{}).
		Where("id = ?", section.ID).
		Updates(map[string]any{
			"title":       section.Title,
			"description": section.Description,
			"position":    section.Position,
		}).Error
}

func (s *MusicStore) DeleteMusicSection(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("section_id = ?", id).Delete(&store.MusicTrack{}).Error; err != nil {
			return err
		}
		return tx.Delete(&store.MusicSection{}, id).Error
	})
}

func (s *MusicStore) ListMusicTracks() (*[]store.MusicTrack, error) {
	var tracks []store.MusicTrack
	if err := s.db.Order("position ASC, id ASC").Find(&tracks).Error; err != nil {
		return nil, err
	}
	return &tracks, nil
}

func (s *MusicStore) GetMusicTrack(id uint) (*store.MusicTrack, error) {
	var track store.MusicTrack
	if err := s.db.First(&track, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &track, nil
}

func (s *MusicStore) CreateMusicTrack(track *store.MusicTrack) error {
	return s.db.Create(track).Error
}

func (s *MusicStore) UpdateMusicTrack(track *store.MusicTrack) error {
	return s.db.Model(&store.MusicTrack{}).
		Where("id = ?", track.ID).
		Updates(map[string]any{
			"section_id":    track.SectionID,
			"name":          track.Name,
			"filename":      track.Filename,
			"original_name": track.OriginalName,
			"size":          track.Size,
			"position":      track.Position,
		}).Error
}

func (s *MusicStore) DeleteMusicTrack(id uint) error {
	return s.db.Delete(&store.MusicTrack{}, id).Error
}
