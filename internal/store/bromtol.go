package store

import "time"

// Bromtol is one published issue of the association magazine "De Bromtol".
// Filename is stored relative to the bromtols directory below the media root and
// Thumbnail is the generated first-page JPEG in its thumbnails subdirectory.
type Bromtol struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Title     string    `gorm:"type:varchar(255);not null" json:"title"`
	Filename  string    `gorm:"type:varchar(512);not null;uniqueIndex" json:"filename"`
	Thumbnail string    `gorm:"type:varchar(512)" json:"thumbnail"`
	Date      time.Time `gorm:"not null;index" json:"date"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type BromtolStore interface {
	ListBromtols() (*[]Bromtol, error)
	GetBromtol(id uint) (*Bromtol, error)
	CreateBromtol(bromtol *Bromtol) error
	UpdateBromtol(bromtol *Bromtol) error
	DeleteBromtol(id uint) error
}
