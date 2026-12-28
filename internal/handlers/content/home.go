package content

import (
	"log/slog"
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
	postStore     store.PostStore
	menuStore     store.MenuStore
	updatesStore  store.UpdatesStore
	lastSeenStore store.LastSeenStore
	now           func() time.Time
}

type HomeHandlerParams struct {
	PostStore     store.PostStore
	MenuStore     store.MenuStore
	UpdatesStore  store.UpdatesStore
	LastSeenStore store.LastSeenStore
	Now           func() time.Time
}

func NewHomeHandler(params *HomeHandlerParams) *HomeHandler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &HomeHandler{
		postStore:     params.PostStore,
		menuStore:     params.MenuStore,
		updatesStore:  params.UpdatesStore,
		lastSeenStore: params.LastSeenStore,
		now:           now,
	}
}

func (h *HomeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	now := h.now()
	user := middleware.GetUser(r.Context())
	admin := middleware.IsAdmin(r.Context())
	external := user == nil

	posts, err := h.postStore.GetPostsRange(0, 3, admin, external)
	if err != nil {
		http.Error(w, "Error getting posts", http.StatusInternalServerError)
		return
	}

	menuID := now.Unix() / (60 * 60 * 24)
	menu := menutemplates.MenuDay(h.menuStore.GetMenu(strconv.FormatInt(menuID, 10)))

	updates := []store.SiteUpdate{}
	showUpdates := false
	if user != nil && h.updatesStore != nil && !user.LastSeenAt.IsZero() {
		loaded, err := h.updatesStore.GetUpdatesSince(user.LastSeenAt, 6)
		if err != nil {
			http.Error(w, "Error getting updates since last visit", http.StatusInternalServerError)
			return
		}
		updates = loaded
		showUpdates = len(updates) > 0
	}
	if user != nil && h.lastSeenStore != nil {
		if err := h.lastSeenStore.UpdateLastSeen(user.ID, now); err != nil {
			slog.Warn("Laatst gezien bijwerken mislukt", slog.Uint64("user_id", uint64(user.ID)), slog.Any("err", err))
		}
	}

	var c templ.Component
	if external {
		c = hometemplates.Externe(posts, menu)
	} else {
		c = hometemplates.IndexWithUpdates(posts, menu, updates, showUpdates)
	}

	handlers.RenderPage(w, r, "Sint Jansbrug", c)
}
