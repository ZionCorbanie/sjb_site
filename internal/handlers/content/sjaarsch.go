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
		http.Error(w, "Error getting sjaarsch van de dag", http.StatusInternalServerError)
		return
	}

	handlers.RenderTemplate(w, r, sjaarschtemplates.Sjaarsch(daily))
}
