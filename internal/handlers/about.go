package handlers

import (
	"net/http"
	"sjb_site/internal/templates"
)

type AboutHandLer struct{}

func NewAboutHandler() *AboutHandLer {
	return &AboutHandLer{}
}

func (h *AboutHandLer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	RenderTemplate(w, r, templates.About())
}
