package dbstore

import (
	"sort"
	"strings"
	"time"

	"sjb_site/internal/store"

	"gorm.io/gorm"
)

type UpdatesStore struct {
	db *gorm.DB
}

type UpdatesStoreParams struct {
	DB *gorm.DB
}

func NewUpdatesStore(params UpdatesStoreParams) *UpdatesStore {
	return &UpdatesStore{db: params.DB}
}

// GetUpdatesSince collects newly published posts, published albums, Bromtols
// and music tracks since the given moment, newest first.
func (s *UpdatesStore) GetUpdatesSince(since time.Time, limit int) ([]store.SiteUpdate, error) {
	updates := []store.SiteUpdate{}
	if s == nil || s.db == nil || since.IsZero() {
		return updates, nil
	}
	if limit <= 0 {
		limit = 6
	}

	var posts []store.Post
	if err := s.db.Where("published = ? AND date > ?", true, since).
		Order("date DESC, id DESC").Limit(limit).Find(&posts).Error; err != nil {
		return nil, err
	}
	for _, post := range posts {
		updates = append(updates, store.SiteUpdate{
			Kind:  store.UpdateKindPost,
			Title: post.Title,
			URL:   "/post/" + formatUint(post.ID),
			Date:  post.Date,
		})
	}

	var albums []store.MediaAlbum
	if err := s.db.Where("published = ? AND updated_at > ?", true, since).
		Order("updated_at DESC, id DESC").Limit(limit).Find(&albums).Error; err != nil {
		return nil, err
	}
	for _, album := range albums {
		date := album.UpdatedAt
		if date.IsZero() {
			date = album.Date
		}
		updates = append(updates, store.SiteUpdate{
			Kind:  store.UpdateKindAlbum,
			Title: album.Name,
			URL:   "/media/fotos/" + formatUint(album.ID),
			Date:  date,
		})
	}

	var bromtols []store.Bromtol
	if err := s.db.Where("created_at > ?", since).
		Order("created_at DESC, id DESC").Limit(limit).Find(&bromtols).Error; err != nil {
		return nil, err
	}
	for _, bromtol := range bromtols {
		updates = append(updates, store.SiteUpdate{
			Kind:  store.UpdateKindBromtol,
			Title: bromtol.Title,
			URL:   "/media/bromtol",
			Date:  bromtol.CreatedAt,
		})
	}

	var tracks []store.MusicTrack
	if err := s.db.Where("created_at > ?", since).
		Order("created_at DESC, id DESC").Limit(limit).Find(&tracks).Error; err != nil {
		return nil, err
	}
	for _, track := range tracks {
		title := strings.TrimSpace(track.Name)
		if title == "" {
			title = strings.TrimSpace(track.OriginalName)
		}
		if title == "" {
			title = "Muzieknummer"
		}
		updates = append(updates, store.SiteUpdate{
			Kind:  store.UpdateKindMusic,
			Title: title,
			URL:   "/media/muziek",
			Date:  track.CreatedAt,
		})
	}

	sort.SliceStable(updates, func(i, j int) bool {
		return updates[i].Date.After(updates[j].Date)
	})
	if len(updates) > limit {
		updates = updates[:limit]
	}
	return updates, nil
}

func formatUint(value uint) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	pos := len(digits)
	for value > 0 {
		pos--
		digits[pos] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[pos:])
}
