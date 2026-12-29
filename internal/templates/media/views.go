package media

import (
	"fmt"
	"strings"
	"time"

	"sjb_site/internal/store"
)

type AlbumCardView struct {
	ID            uint
	Name          string
	ThumbnailURL  string
	Date          time.Time
	DateLabel     string
	MediaCount    string
	ReactionCount int
	IsDraft       bool
}

type ReactionOptionView struct {
	Emoji  string
	Label  string
	Count  int
	Active bool
}

type PhotosView struct {
	Albums    []AlbumCardView
	CanManage bool
}

type AlbumItemView struct {
	Name            string
	URL             string
	ThumbnailURL    string
	ViewerURL       string
	IsVideo         bool
	ReactionTotal   int
	ReactionSummary store.MediaReactionSummary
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
	Name            string
	Filename        string
	FullURL         string
	DisplayURL      string
	ThumbnailURL    string
	AlbumURL        string
	IsVideo         bool
	PrevURL         string
	NextURL         string
	PositionLabel   string
	ReactionAction  string
	ReactionTotal   int
	ReactionOptions []ReactionOptionView
}

type PhotoWidgetView struct {
	AlbumID      uint
	AlbumName    string
	AlbumURL     string
	Filename     string
	ThumbnailURL string
	ViewerURL    string
	DateLabel    string
	RefreshURL   string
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

func DateInputValue(date time.Time) string {
	if date.IsZero() {
		return ""
	}
	return date.Format("2006-01-02")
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

var mediaReactionLabels = map[string]string{
	"❤️": "Vind ik leuk",
	"😂":  "Grappig",
	"🔥":  "Vet",
	"👍":  "Mooi",
}

func BuildReactionOptions(summary store.MediaReactionSummary) []ReactionOptionView {
	options := make([]ReactionOptionView, 0, len(store.MediaReactionEmojis))
	for _, emoji := range store.MediaReactionEmojis {
		label := mediaReactionLabels[emoji]
		if label == "" {
			label = emoji
		}
		options = append(options, ReactionOptionView{
			Emoji:  emoji,
			Label:  label,
			Count:  summary.Counts[emoji],
			Active: summary.UserReaction == emoji,
		})
	}
	return options
}

func ReactionCountLabel(count int) string {
	if count == 1 {
		return "1 reactie"
	}
	return fmt.Sprintf("%d reacties", count)
}

func reactionButtonClass(active bool) string {
	base := "inline-flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 text-sm transition-colors"
	if active {
		return base + " bg-white text-neutral-900 shadow-sm"
	}
	return base + " bg-white/10 text-white hover:bg-white/20"
}
