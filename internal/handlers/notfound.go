package handlers

import (
	"net/http"

	"sjb_site/internal/templates"
)

type NotFoundHandler struct{}

func NewNotFoundHandler() *NotFoundHandler {
	return &NotFoundHandler{}
}

func (h *NotFoundHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	RenderStatusCardPage(w, r, http.StatusNotFound, "Not Found", templates.NotFound())
}
