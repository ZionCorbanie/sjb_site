package admin

import (
	"net/http"
	"sjb_site/internal/handlers"
	"sjb_site/internal/templates"
)

type AdminHandler struct{}

func NewAdminHandler() *AdminHandler {
	return &AdminHandler{}
}

func (h *AdminHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	handlers.RenderCardPage(w, r, "Sjb admin", templates.Admin())
}
