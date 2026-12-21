package pages

import (
	"net/http"
	"strconv"

	"sjb_site/internal/handlers"
	hometemplates "sjb_site/internal/templates/home"
	pagestemplates "sjb_site/internal/templates/pages"
)

type GetInfoHandler struct{}

func NewInfoHandler() *GetInfoHandler {
	return &GetInfoHandler{}
}

func (h *GetInfoHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	item := r.URL.Query().Get("item")
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "Invalid index", http.StatusBadRequest)
		return
	}

	content := pagestemplates.InfoContent(item)
	handlers.RenderTemplate(w, r, hometemplates.Info(index, content))
}
