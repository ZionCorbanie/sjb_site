package handlers

import (
	"net/http"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"strconv"
	"time"

	"github.com/a-h/templ"
)

type HomeHandler struct {
	postStore     store.PostStore
	menuStore     store.MenuStore
	sjaarschStore store.SjaarschStore
}

type HomeHandlerParams struct {
	PostStore     store.PostStore
	MenuStore     store.MenuStore
	SjaarschStore store.SjaarschStore
}

func NewHomeHandler(params *HomeHandlerParams) *HomeHandler {
	return &HomeHandler{
		postStore:     params.PostStore,
		menuStore:     params.MenuStore,
		sjaarschStore: params.SjaarschStore,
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
	menu := templates.MenuDay(h.menuStore.GetMenu(strconv.FormatInt(menuID, 10)))

	var c templ.Component
	if external {
		c = templates.Externe(posts, menu)
	} else {
		var sjaarsch *store.User
		var jaarclub *store.Group
		if h.sjaarschStore != nil {
			daily, err := h.sjaarschStore.GetDailySjaarsch(time.Now())
			if err != nil {
				http.Error(w, "Error getting sjaarsch van de dag", http.StatusInternalServerError)
				return
			}
			if daily != nil {
				sjaarsch = daily.User
				jaarclub = daily.Jaarclub
			}
		}
		c = templates.Index(sjaarsch, jaarclub, posts, menu)
	}

	RenderPage(w, r, "Sint Jansbrug", c)
}
