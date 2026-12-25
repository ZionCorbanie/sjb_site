package downloads

import (
	"fmt"
	"strings"
	"time"

	"sjb_site/internal/store"
)

type PublicDownloadView struct {
	Name         string
	KindLabel    string
	SizeLabel    string
	UpdatedLabel string
	DownloadURL  string
}

type PublicSectionView struct {
	Title       string
	Description string
	Downloads   []PublicDownloadView
}

type PublicPageView struct {
	Sections  []PublicSectionView
	CanManage bool
}

type AdminDownloadView struct {
	Download     store.DownloadItem
	DisplayName  string
	DownloadURL  string
	KindLabel    string
	SizeLabel    string
	UpdatedLabel string
	CanMoveUp    bool
	CanMoveDown  bool
}

type AdminSectionView struct {
	Section     store.DownloadSection
	Downloads   []AdminDownloadView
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
	Section      store.DownloadSection
	ErrorMessage string
}

type AdminDownloadFormView struct {
	IsNew               bool
	Download            store.DownloadItem
	Section             store.DownloadSection
	CurrentDownloadURL  string
	CurrentKindLabel    string
	CurrentSizeLabel    string
	CurrentUpdatedLabel string
	ErrorMessage        string
}

func DownloadURL(id uint) string {
	return fmt.Sprintf("/leden/downloads/bestand/%d", id)
}

func DownloadDisplayName(name, originalName string) string {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		return trimmed
	}
	return originalName
}

func DownloadKindLabel(filename string) string {
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(filename)), ".")
	if index := strings.LastIndex(ext, "."); index >= 0 {
		ext = ext[index+1:]
	}
	if ext == "" {
		return "BESTAND"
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

func DownloadUpdatedLabel(updated time.Time) string {
	if updated.IsZero() {
		return ""
	}
	return updated.Format("02-01-2006")
}
