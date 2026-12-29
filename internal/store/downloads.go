package store

import "time"

// DownloadSection is a heading on the member downloads page.
type DownloadSection struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"type:varchar(255);not null" json:"title"`
	Description string    `gorm:"type:varchar(512)" json:"description"`
	Position    int       `gorm:"not null;default:0" json:"position"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DownloadItem is a downloadable document directly below a download section.
// Filename is the stored filename below the media root in downloads/; OriginalName
// is the document name shown to members and used when downloading the file.
type DownloadItem struct {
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

type DownloadStore interface {
	ListDownloadSections() (*[]DownloadSection, error)
	GetDownloadSection(id uint) (*DownloadSection, error)
	CreateDownloadSection(section *DownloadSection) error
	UpdateDownloadSection(section *DownloadSection) error
	DeleteDownloadSection(id uint) error

	ListDownloadItems() (*[]DownloadItem, error)
	GetDownloadItem(id uint) (*DownloadItem, error)
	CreateDownloadItem(item *DownloadItem) error
	UpdateDownloadItem(item *DownloadItem) error
	DeleteDownloadItem(id uint) error
}
