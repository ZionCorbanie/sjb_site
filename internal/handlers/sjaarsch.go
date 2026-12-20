package handlers

import (
	"net/http"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	"time"
)

type SjaarschHandler struct {
	sjaarschStore store.SjaarschStore
}

type SjaarschHandlerParams struct {
	SjaarschStore store.SjaarschStore
}

func NewSjaarschHandler(params SjaarschHandlerParams) *SjaarschHandler {
	return &SjaarschHandler{
		sjaarschStore: params.SjaarschStore,
	}
}

func (h *SjaarschHandler) Show(w http.ResponseWriter, r *http.Request) {
	daily, err := h.sjaarschStore.GetDailySjaarsch(time.Now())
	if err != nil {
		http.Error(w, "Error getting sjaarsch van de dag", http.StatusInternalServerError)
		return
	}

	RenderTemplate(w, r, templates.Sjaarsch(daily))
}
