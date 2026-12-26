package woonkaart

import (
	"net/http"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	woonkaarttemplates "sjb_site/internal/templates/woonkaart"
)

// MemberStore returns the current members that may appear on the map.
type MemberStore interface {
	GetWoonkaartMembers() ([]store.User, error)
}

// HouseStore returns house groups with their separate house details.
type HouseStore interface {
	GetWoonkaartHouses() ([]store.Group, error)
}

type HandlerParams struct {
	MemberStore MemberStore
	HouseStore  HouseStore
	Now         func() time.Time
}

type Handler struct {
	memberStore MemberStore
	houseStore  HouseStore
	now         func() time.Time
}

func NewHandler(params HandlerParams) *Handler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &Handler{
		memberStore: params.MemberStore,
		houseStore:  params.HouseStore,
		now:         now,
	}
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	members, err := h.memberStore.GetWoonkaartMembers()
	if err != nil {
		http.Error(w, "Error getting members for the map", http.StatusInternalServerError)
		return
	}
	houses, err := h.houseStore.GetWoonkaartHouses()
	if err != nil {
		http.Error(w, "Error getting houses for the map", http.StatusInternalServerError)
		return
	}
	view := woonkaarttemplates.NewPublicPageView(members, houses, h.now())
	handlers.RenderTemplate(w, r, woonkaarttemplates.PublicPage(view))
}
