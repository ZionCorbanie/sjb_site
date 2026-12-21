package pages

import (
	"net/http"

	"sjb_site/internal/handlers"
	pagestemplates "sjb_site/internal/templates/pages"
)

type AboutHandLer struct{}

func NewAboutHandler() *AboutHandLer {
	return &AboutHandLer{}
}

func (h *AboutHandLer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	handlers.RenderTemplate(w, r, pagestemplates.About())
}
