package store

import "time"

const (
	UpdateKindPost    = "post"
	UpdateKindAlbum   = "album"
	UpdateKindBromtol = "bromtol"
	UpdateKindMusic   = "music"
)

// SiteUpdate is a member-visible item that appeared since a member's previous
// visit to the site.
type SiteUpdate struct {
	Kind  string
	Title string
	URL   string
	Date  time.Time
}

type UpdatesStore interface {
	GetUpdatesSince(since time.Time, limit int) ([]SiteUpdate, error)
}

type LastSeenStore interface {
	UpdateLastSeen(userID uint, at time.Time) error
}
