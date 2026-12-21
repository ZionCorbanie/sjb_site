package content

import (
	"net/http"
	"strconv"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	hometemplates "sjb_site/internal/templates/home"
	menutemplates "sjb_site/internal/templates/menu"

	"github.com/a-h/templ"
)

type HomeHandler struct {
	postStore store.PostStore
	menuStore store.MenuStore
}

type HomeHandlerParams struct {
	PostStore store.PostStore
	MenuStore store.MenuStore
}

func NewHomeHandler(params *HomeHandlerParams) *HomeHandler {
	return &HomeHandler{
		postStore: params.PostStore,
		menuStore: params.MenuStore,
	}
}

func (h *HomeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	admin := middleware.IsAdmin(r.Context())
	external := user == nil

	posts, err := h.postStore.GetPostsRange(0, 3, admin, external)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}

	menuID := time.Now().Unix() / (60 * 60 * 24)
	menu := menutemplates.MenuDay(h.menuStore.GetMenu(strconv.FormatInt(menuID, 10)))

	var c templ.Component
	if external {
		c = hometemplates.Externe(posts, menu)
	} else {
		c = hometemplates.Index(posts, menu)
	}

	handlers.RenderPage(w, r, "Sint Jansbrug", c)
}
