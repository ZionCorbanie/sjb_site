package media

import "sjb_site/internal/store"

type BromtolCardView struct {
	ID           uint
	Title        string
	PDFURL       string
	ThumbnailURL string
	DateLabel    string
}

type BromtolPageView struct {
	Items     []BromtolCardView
	CanManage bool
}

type AdminBromtolItemView struct {
	Bromtol      store.Bromtol
	PDFURL       string
	ThumbnailURL string
	DateLabel    string
}

type AdminBromtolListView struct {
	Items   []AdminBromtolItemView
	Saved   bool
	Deleted bool
	IsAdmin bool
}

type AdminBromtolFormView struct {
	IsNew        bool
	Bromtol      store.Bromtol
	DateInput    string
	ThumbnailURL string
	PDFURL       string
	Saved        bool
	ErrorMessage string
	IsAdmin      bool
}
