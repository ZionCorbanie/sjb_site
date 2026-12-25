package downloads

import (
	"fmt"
	"strings"
	"time"

	"sjb_site/internal/store"
)

type PublicDownloadView struct {
	ID           uint
	Title        string
	Description  string
	KindLabel    string
	SizeLabel    string
	UpdatedLabel string
	DownloadURL  string
	OriginalName string
}

type PublicSubsectionView struct {
	Title     string
	Downloads []PublicDownloadView
}

type PublicSectionView struct {
	Title       string
	Description string
	Subsections []PublicSubsectionView
}

type PublicPageView struct {
	Sections  []PublicSectionView
	CanManage bool
}

type AdminDownloadView struct {
	Download     store.DownloadItem
	DownloadURL  string
	KindLabel    string
	SizeLabel    string
	UpdatedLabel string
}

type AdminSubsectionView struct {
	Subsection store.DownloadSubsection
	Downloads  []AdminDownloadView
}

type AdminSectionView struct {
	Section     store.DownloadSection
	Subsections []AdminSubsectionView
}

type AdminIndexView struct {
	Sections []AdminSectionView
	Saved    bool
	Deleted  bool
}

type AdminSectionFormView struct {
	IsNew        bool
	Section      store.DownloadSection
	Position     string
	ErrorMessage string
}

type AdminSubsectionFormView struct {
	IsNew        bool
	Subsection   store.DownloadSubsection
	Section      store.DownloadSection
	Position     string
	ErrorMessage string
}

type AdminDownloadFormView struct {
	IsNew               bool
	Download            store.DownloadItem
	Section             store.DownloadSection
	Subsection          store.DownloadSubsection
	Position            string
	CurrentDownloadURL  string
	CurrentKindLabel    string
	CurrentSizeLabel    string
	CurrentUpdatedLabel string
	ErrorMessage        string
}

func DownloadURL(id uint) string {
	return fmt.Sprintf("/leden/downloads/bestand/%d", id)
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
