package dbstore

import (
	"errors"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type MediaAlbumStore struct {
	db *gorm.DB
}

type MediaAlbumStoreParams struct {
	DB *gorm.DB
}

func NewMediaAlbumStore(params MediaAlbumStoreParams) *MediaAlbumStore {
	return &MediaAlbumStore{db: params.DB}
}

func (s *MediaAlbumStore) ListAlbums() (*[]store.MediaAlbum, error) {
	var albums []store.MediaAlbum
	if err := s.db.Order("date DESC, id DESC").Find(&albums).Error; err != nil {
		return nil, err
	}
	return &albums, nil
}

func (s *MediaAlbumStore) GetAlbum(id uint) (*store.MediaAlbum, error) {
	var album store.MediaAlbum
	if err := s.db.First(&album, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &album, nil
}

func (s *MediaAlbumStore) GetAlbumByDirectory(directory string) (*store.MediaAlbum, error) {
	var album store.MediaAlbum
	if err := s.db.Where("directory = ?", directory).First(&album).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &album, nil
}

func (s *MediaAlbumStore) CreateAlbum(album *store.MediaAlbum) error {
	return s.db.Create(album).Error
}

func (s *MediaAlbumStore) UpdateAlbum(album *store.MediaAlbum) error {
	return s.db.Model(&store.MediaAlbum{}).
		Where("id = ?", album.ID).
		Updates(map[string]any{
			"name":      album.Name,
			"directory": album.Directory,
			"thumbnail": album.Thumbnail,
			"date":      album.Date,
			"published": album.Published,
		}).Error
}

func (s *MediaAlbumStore) DeleteAlbum(id uint) error {
	return s.db.Delete(&store.MediaAlbum{}, id).Error
}
