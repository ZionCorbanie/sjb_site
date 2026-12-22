package webalmanak

import (
	"net/http"
	"strconv"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"

	"github.com/go-chi/chi/v5"
)

type GetJaarclubsHandler struct {
	GroupStore store.GroupStore
}

type GetJaarclubsHandlerParams struct {
	GroupStore store.GroupStore
}

func NewJaarclubsHandler(params GetJaarclubsHandlerParams) *GetJaarclubsHandler {
	return &GetJaarclubsHandler{
		GroupStore: params.GroupStore,
	}
}

func (h *GetJaarclubsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	jaar, err := strconv.ParseInt(chi.URLParam(r, "jaarlaag"), 10, 0)
	if err != nil {
		handlers.RenderCardPage(w, r, "Sint Jansbrug - Jaarclubs", webalmanaktemplates.Jaarclubs())
		return
	}

	groups, err := h.GroupStore.GetJaarclubs(int(jaar))
	if err != nil {
		http.Error(w, "Error getting jaarclubs", http.StatusInternalServerError)
		return
	}
	if groups != nil {
		visible := store.FilterPublicGroups(*groups)
		groups = &visible
	}
	if groups == nil || len(*groups) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}

	handlers.RenderTemplate(w, r, webalmanaktemplates.JaarclubRow(groups, int(jaar)))
}
