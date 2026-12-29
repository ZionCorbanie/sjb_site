package store

import "time"

// MusicSection is a heading on the member music page.
type MusicSection struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"type:varchar(255);not null" json:"title"`
	Description string    `gorm:"type:varchar(512)" json:"description"`
	Position    int       `gorm:"not null;default:0" json:"position"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// MusicTrack is an audio file directly below a music section. Name is optional;
// when empty, OriginalName is shown to members. Filename is the stored filename
// below the media root in muziek/.
type MusicTrack struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	SectionID    uint      `gorm:"not null;index" json:"section_id"`
	Name         string    `gorm:"type:varchar(255)" json:"name"`
	Filename     string    `gorm:"type:varchar(512);not null" json:"filename"`
	OriginalName string    `gorm:"type:varchar(512);not null" json:"original_name"`
	Size         int64     `gorm:"not null;default:0" json:"size"`
	Position     int       `gorm:"not null;default:0" json:"position"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type MusicStore interface {
	ListMusicSections() (*[]MusicSection, error)
	GetMusicSection(id uint) (*MusicSection, error)
	CreateMusicSection(section *MusicSection) error
	UpdateMusicSection(section *MusicSection) error
	DeleteMusicSection(id uint) error

	ListMusicTracks() (*[]MusicTrack, error)
	GetMusicTrack(id uint) (*MusicTrack, error)
	CreateMusicTrack(track *MusicTrack) error
	UpdateMusicTrack(track *MusicTrack) error
	DeleteMusicTrack(id uint) error
}
