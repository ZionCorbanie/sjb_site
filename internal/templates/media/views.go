package media

import (
	"fmt"
	"strings"
	"time"

	"sjb_site/internal/store"
)

type AlbumCardView struct {
	ID           uint
	Name         string
	ThumbnailURL string
	Date         time.Time
	DateLabel    string
	MediaCount   string
	IsDraft      bool
}

type PhotosView struct {
	Albums    []AlbumCardView
	CanManage bool
}

type AlbumItemView struct {
	Name         string
	URL          string
	ThumbnailURL string
	ViewerURL    string
	IsVideo      bool
}

type AlbumView struct {
	ID           uint
	Name         string
	Subtitle     string
	Banner       string
	ThumbnailURL string
	Items        []AlbumItemView
	IsDraft      bool
	CanManage    bool
}

type MediaViewerView struct {
	Name          string
	FullURL       string
	DisplayURL    string
	ThumbnailURL  string
	IsVideo       bool
	PrevURL       string
	NextURL       string
	PositionLabel string
}

type AdminAlbumFileView struct {
	Name         string
	KindLabel    string
	SizeLabel    string
	ThumbnailURL string
	ViewerURL    string
	IsThumbnail  bool
	IsVideo      bool
}

type AdminAlbumItemView struct {
	Album              store.MediaAlbum
	ThumbnailURL       string
	DirectoryAvailable bool
	DateLabel          string
	MediaCount         string
}

type AdminAlbumsView struct {
	Albums    []AdminAlbumItemView
	Saved     bool
	Deleted   bool
	RootError string
	IsAdmin   bool
}

type AdminAlbumFormView struct {
	IsNew                bool
	Album                store.MediaAlbum
	Directory            string
	AvailableDirectories []string
	ThumbnailOptions     []string
	Thumbnail            string
	ThumbnailURL         string
	Files                []AdminAlbumFileView
	Uploaded             int
	FileDeleted          bool
	FileRenamed          bool
	ThumbnailUpdated     bool
	ErrorMessage         string
	Saved                bool
	RootError            string
	IsAdmin              bool
}

type AdminAlbumUploadView struct {
	Directory    string
	Name         string
	Published    bool
	ErrorMessage string
	RootError    string
	IsAdmin      bool
}

func DateLabel(date time.Time) string {
	if date.IsZero() {
		return ""
	}
	return date.Format("02-01-2006")
}

func photoCountLabel(count int) string {
	if count == 1 {
		return "1 foto"
	}
	return fmt.Sprintf("%d foto's", count)
}

func videoCountLabel(count int) string {
	if count == 1 {
		return "1 video"
	}
	return fmt.Sprintf("%d video's", count)
}

func MediaCountLabel(photos int, videos int) string {
	parts := make([]string, 0, 2)
	if photos > 0 {
		parts = append(parts, photoCountLabel(photos))
	}
	if videos > 0 {
		parts = append(parts, videoCountLabel(videos))
	}
	if len(parts) == 0 {
		return "Nog geen media"
	}
	return strings.Join(parts, ", ")
}

func ThumbnailOrDefault(url string) string {
	if strings.TrimSpace(url) == "" {
		return "/static/img/placeholder-group.png"
	}
	return url
}
