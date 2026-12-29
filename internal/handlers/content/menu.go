package content

import (
	"net/http"
	"strconv"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	menutemplates "sjb_site/internal/templates/menu"

	"github.com/go-chi/chi/v5"
)

type MenuHandler struct {
	menuStore store.MenuStore
}

type MenuHandlerParams struct {
	MenuStore store.MenuStore
}

func NewMenuHandler(params MenuHandlerParams) *MenuHandler {
	return &MenuHandler{
		menuStore: params.MenuStore,
	}
}

func (h *MenuHandler) Day(w http.ResponseWriter, r *http.Request) {
	menuID, err := strconv.ParseUint(chi.URLParam(r, "menuId"), 10, 64)
	if err != nil || menuID == 0 {
		handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, menutemplates.MenuError("Ongeldig menu."))
		return
	}
	menu := h.menuStore.GetMenu(strconv.FormatUint(menuID, 10))
	handlers.RenderTemplate(w, r, menutemplates.MenuDay(menu))
}

func (h *MenuHandler) Week(w http.ResponseWriter, r *http.Request) {
	page := chi.URLParam(r, "pageId")
	pageInt, err := strconv.Atoi(page)
	if err != nil {
		http.Error(w, "Invalid page", http.StatusBadRequest)
		return
	}

	menus, err := h.menuStore.GetMenuRange(pageInt, 5)
	if err != nil {
		http.Error(w, "Error getting menu", http.StatusInternalServerError)
		return
	}

	for i := range *menus {
		if (*menus)[i].ID == 0 {
			(*menus)[i].ID = uint(pageInt + i)
			(*menus)[i].Name = "Onbekend"
			(*menus)[i].Date = time.Unix(int64((pageInt+i)*60*60*24), 0)
		}
	}

	handlers.RenderTemplate(w, r, menutemplates.WeekMenu(menus))
}

func (h *MenuHandler) Eettafel(w http.ResponseWriter, r *http.Request) {
	pageInt := int(time.Now().Unix() / 60 / 60 / 24)

	// Get monday of the week, or next week if it is saturday or sunday.
	weekDay := int(time.Now().Weekday())
	offset := 1 - weekDay

	if weekDay == 6 {
		offset += 7
	}

	pageInt += offset

	handlers.RenderTemplate(w, r, menutemplates.Eettafel(pageInt))
}
