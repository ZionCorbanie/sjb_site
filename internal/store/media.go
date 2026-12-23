package store

import "time"

// MediaAlbum links a named photo/video album to a directory on the media
// storage mount. The directory and thumbnail are stored relative to the
// configured media root. Unpublished albums are drafts.
type MediaAlbum struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"type:varchar(255);not null" json:"name"`
	Directory string    `gorm:"type:varchar(512);not null;uniqueIndex" json:"directory"`
	Thumbnail string    `gorm:"type:varchar(512)" json:"thumbnail"`
	Date      time.Time `gorm:"not null;index" json:"date"`
	Published bool      `gorm:"not null;default:false;index" json:"published"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MediaAlbumStore interface {
	ListAlbums() (*[]MediaAlbum, error)
	GetAlbum(id uint) (*MediaAlbum, error)
	GetAlbumByDirectory(directory string) (*MediaAlbum, error)
	CreateAlbum(album *MediaAlbum) error
	UpdateAlbum(album *MediaAlbum) error
	DeleteAlbum(id uint) error
}
