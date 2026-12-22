package webalmanak

import (
	"net/http"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	webalmanaktemplates "sjb_site/internal/templates/webalmanak"
)

type GetCommissiesHandler struct {
	GroupStore store.GroupStore
}

type GetCommissiesHandlerParams struct {
	GroupStore store.GroupStore
}

func NewCommissiesHandler(params GetCommissiesHandlerParams) *GetCommissiesHandler {
	return &GetCommissiesHandler{
		GroupStore: params.GroupStore,
	}
}

func (h *GetCommissiesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	groups, err := h.GroupStore.GetCommissies()
	if err != nil {
		http.Error(w, "Error getting commissies", http.StatusInternalServerError)
		return
	}
	if groups != nil {
		visible := store.FilterPublicGroups(*groups)
		groups = &visible
	}
	handlers.RenderCardPage(w, r, "Commissies", webalmanaktemplates.Groups(groups))
}
