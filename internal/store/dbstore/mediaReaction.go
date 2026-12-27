package dbstore

import (
	"time"

	"sjb_site/internal/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MediaReactionStore struct {
	db *gorm.DB
}

type MediaReactionStoreParams struct {
	DB *gorm.DB
}

func NewMediaReactionStore(params MediaReactionStoreParams) *MediaReactionStore {
	return &MediaReactionStore{db: params.DB}
}

func (s *MediaReactionStore) SetReaction(albumID uint, filename string, userID uint, emoji string) error {
	reaction := store.MediaReaction{
		AlbumID:  albumID,
		Filename: filename,
		UserID:   userID,
		Emoji:    emoji,
	}
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "album_id"}, {Name: "filename"}, {Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"emoji":      emoji,
			"updated_at": time.Now(),
		}),
	}).Create(&reaction).Error
}

func (s *MediaReactionStore) RemoveReaction(albumID uint, filename string, userID uint) error {
	return s.db.Where("album_id = ? AND filename = ? AND user_id = ?", albumID, filename, userID).
		Delete(&store.MediaReaction{}).Error
}

func (s *MediaReactionStore) GetReactionSummaries(albumID uint, userID uint) (map[string]store.MediaReactionSummary, error) {
	var reactions []store.MediaReaction
	if err := s.db.Where("album_id = ?", albumID).Find(&reactions).Error; err != nil {
		return nil, err
	}
	summaries := make(map[string]store.MediaReactionSummary)
	for _, reaction := range reactions {
		summary := summaries[reaction.Filename]
		if summary.Counts == nil {
			summary.Counts = make(map[string]int)
		}
		summary.Total++
		summary.Counts[reaction.Emoji]++
		if userID != 0 && reaction.UserID == userID {
			summary.UserReaction = reaction.Emoji
		}
		summaries[reaction.Filename] = summary
	}
	return summaries, nil
}

func (s *MediaReactionStore) GetAlbumReactionCounts(albumIDs []uint) (map[uint]int, error) {
	counts := make(map[uint]int, len(albumIDs))
	if len(albumIDs) == 0 {
		return counts, nil
	}
	type row struct {
		AlbumID uint
		Count   int
	}
	var rows []row
	err := s.db.Model(&store.MediaReaction{}).
		Select("album_id, COUNT(*) AS count").
		Where("album_id IN ?", albumIDs).
		Group("album_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.AlbumID] = row.Count
	}
	return counts, nil
}

func (s *MediaReactionStore) RenameReactionsForFile(albumID uint, oldFilename, newFilename string) error {
	return s.db.Model(&store.MediaReaction{}).
		Where("album_id = ? AND filename = ?", albumID, oldFilename).
		Update("filename", newFilename).Error
}

func (s *MediaReactionStore) DeleteReactionsForFile(albumID uint, filename string) error {
	return s.db.Where("album_id = ? AND filename = ?", albumID, filename).
		Delete(&store.MediaReaction{}).Error
}

func (s *MediaReactionStore) DeleteReactionsForAlbum(albumID uint) error {
	return s.db.Where("album_id = ?", albumID).Delete(&store.MediaReaction{}).Error
}
