package home

type TodayEventView struct {
	ID         uint
	Title      string
	When       string
	Location   string
	GroupLabel string
	GoingCount int
	MaybeCount int
}

type TodayPromoView struct {
	ID    uint
	Title string
	Image string
}

type TodayView struct {
	DateLabel     string
	MenuName      string
	MenuBasis     string
	MenuVlees     string
	MenuVega      string
	MenuToe       string
	MenuAvailable bool
	Events        []TodayEventView
	Promo         *TodayPromoView
}
