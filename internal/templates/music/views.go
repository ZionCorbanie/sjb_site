package music

import (
	"fmt"
	"strings"
	"time"

	"sjb_site/internal/store"
)

type PublicTrackView struct {
	ID           uint
	Name         string
	KindLabel    string
	SizeLabel    string
	UpdatedLabel string
	FileURL      string
	DownloadURL  string
	MimeType     string
}

type PublicSectionView struct {
	Title       string
	Description string
	Tracks      []PublicTrackView
}

type PublicPageView struct {
	Sections  []PublicSectionView
	CanManage bool
}

type AdminTrackView struct {
	Track        store.MusicTrack
	DisplayName  string
	FileURL      string
	KindLabel    string
	SizeLabel    string
	UpdatedLabel string
	CanMoveUp    bool
	CanMoveDown  bool
}

type AdminSectionView struct {
	Section     store.MusicSection
	Tracks      []AdminTrackView
	CanMoveUp   bool
	CanMoveDown bool
}

type AdminIndexView struct {
	Sections []AdminSectionView
	Saved    bool
	Deleted  bool
}

type AdminSectionFormView struct {
	IsNew        bool
	Section      store.MusicSection
	ErrorMessage string
}

type AdminTrackFormView struct {
	IsNew               bool
	Track               store.MusicTrack
	Section             store.MusicSection
	CurrentFileURL      string
	CurrentKindLabel    string
	CurrentSizeLabel    string
	CurrentUpdatedLabel string
	ErrorMessage        string
}

func TrackURL(id uint) string {
	return fmt.Sprintf("/media/muziek/bestand/%d", id)
}

func TrackDownloadURL(id uint) string {
	return fmt.Sprintf("/media/muziek/bestand/%d/download", id)
}

func TrackDisplayName(name, originalName string) string {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		return trimmed
	}
	return originalName
}

func TrackKindLabel(filename string) string {
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(filename)), ".")
	if index := strings.LastIndex(ext, "."); index >= 0 {
		ext = ext[index+1:]
	}
	if ext == "" {
		return "AUDIO"
	}
	return strings.ToUpper(ext)
}

func FileSizeLabel(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for index, unit := range units {
		value /= 1024
		if value < 1024 || index == len(units)-1 {
			if value >= 10 {
				return fmt.Sprintf("%.0f %s", value, unit)
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", size)
}

func TrackUpdatedLabel(updated time.Time) string {
	if updated.IsZero() {
		return ""
	}
	return updated.Format("02-01-2006")
}
