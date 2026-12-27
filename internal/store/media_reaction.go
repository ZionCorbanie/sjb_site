package store

import "time"

var MediaReactionEmojis = []string{"❤️", "😂", "🔥", "👍"}

func ValidMediaReactionEmoji(emoji string) bool {
	for _, allowed := range MediaReactionEmojis {
		if emoji == allowed {
			return true
		}
	}
	return false
}

// MediaReaction is one emoji reaction by a member on a media item. A member
// has at most one reaction per item; choosing another emoji replaces it.
type MediaReaction struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	AlbumID   uint      `gorm:"not null;index;uniqueIndex:idx_media_reaction_user_item" json:"album_id"`
	Filename  string    `gorm:"type:varchar(512);not null;index;uniqueIndex:idx_media_reaction_user_item" json:"filename"`
	UserID    uint      `gorm:"not null;index;uniqueIndex:idx_media_reaction_user_item" json:"user_id"`
	User      User      `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
	Emoji     string    `gorm:"type:varchar(16);not null" json:"emoji"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MediaReactionSummary struct {
	Total        int
	Counts       map[string]int
	UserReaction string
}

type MediaReactionStore interface {
	SetReaction(albumID uint, filename string, userID uint, emoji string) error
	RemoveReaction(albumID uint, filename string, userID uint) error
	GetReactionSummaries(albumID uint, userID uint) (map[string]MediaReactionSummary, error)
	GetAlbumReactionCounts(albumIDs []uint) (map[uint]int, error)
	RenameReactionsForFile(albumID uint, oldFilename, newFilename string) error
	DeleteReactionsForFile(albumID uint, filename string) error
	DeleteReactionsForAlbum(albumID uint) error
}
