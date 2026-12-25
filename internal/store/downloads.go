package store

import "time"

// DownloadSection is a top-level heading on the member downloads page.
type DownloadSection struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"type:varchar(255);not null" json:"title"`
	Description string    `gorm:"type:varchar(512)" json:"description"`
	Position    int       `gorm:"not null;default:0" json:"position"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DownloadSubsection is a subheading within a download section.
type DownloadSubsection struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	SectionID uint      `gorm:"not null;index" json:"section_id"`
	Title     string    `gorm:"type:varchar(255);not null" json:"title"`
	Position  int       `gorm:"not null;default:0" json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DownloadItem is a downloadable document. Filename is the stored filename
// below MEDIA_ROOT/downloads/; OriginalName is shown to members when they
// download the file.
type DownloadItem struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	SubsectionID uint      `gorm:"not null;index" json:"subsection_id"`
	Title        string    `gorm:"type:varchar(255);not null" json:"title"`
	Description  string    `gorm:"type:varchar(512)" json:"description"`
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

	ListDownloadSubsections() (*[]DownloadSubsection, error)
	GetDownloadSubsection(id uint) (*DownloadSubsection, error)
	CreateDownloadSubsection(subsection *DownloadSubsection) error
	UpdateDownloadSubsection(subsection *DownloadSubsection) error
	DeleteDownloadSubsection(id uint) error

	ListDownloadItems() (*[]DownloadItem, error)
	GetDownloadItem(id uint) (*DownloadItem, error)
	CreateDownloadItem(item *DownloadItem) error
	UpdateDownloadItem(item *DownloadItem) error
	DeleteDownloadItem(id uint) error
}
