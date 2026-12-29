package content

import (
	"net/http"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	sjaarschtemplates "sjb_site/internal/templates/sjaarsch"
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
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, sjaarschtemplates.SjaarschError())
		return
	}

	handlers.RenderTemplate(w, r, sjaarschtemplates.Sjaarsch(daily))
}
