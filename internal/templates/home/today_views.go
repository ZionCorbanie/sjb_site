package home

type OpeningStatusView struct {
	Name        string
	Hours       string
	StatusLabel string
	Open        bool
}

type TodayEventView struct {
	ID         uint
	Title      string
	When       string
	Location   string
	GroupLabel string
	GoingCount int
	MaybeCount int
}

type TodayView struct {
	Greeting      string
	DateLabel     string
	MenuName      string
	MenuBasis     string
	MenuVlees     string
	MenuVega      string
	MenuToe       string
	MenuAvailable bool
	Openings      []OpeningStatusView
	Events        []TodayEventView
}
