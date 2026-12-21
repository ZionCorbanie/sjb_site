package admin

import (
	"fmt"
	"net/http"
	"sjb_site/internal/format"
	"sjb_site/internal/handlers"
	"sjb_site/internal/store"
	"time"
)

type SjaarschHandler struct {
	store         store.SjaarschStore
	activityStore store.ActivityStore
}

type SjaarschHandlerParams struct {
	SjaarschStore store.SjaarschStore
	ActivityStore store.ActivityStore
}

func NewSjaarschHandler(params SjaarschHandlerParams) *SjaarschHandler {
	return &SjaarschHandler{
		store:         params.SjaarschStore,
		activityStore: params.ActivityStore,
	}
}

func (h *SjaarschHandler) Reset(w http.ResponseWriter, r *http.Request) {
	daily, err := h.store.ResetDailySjaarsch(time.Now())
	if err != nil {
		http.Error(w, "Error resetting sjaarsch van de dag", http.StatusInternalServerError)
		return
	}

	if daily == nil || daily.User == nil {
		handlers.RecordActivity(h.activityStore, r, "sjaarsch", "reset", 0, "Sjaarsch van de dag opnieuw geschud (geen sjaarschen gevonden)")
		handlers.SendPopup(w, "Sjaarsch van de dag opnieuw geschud, maar er zijn geen sjaarschen gevonden.")
		w.WriteHeader(http.StatusOK)
		return
	}

	sjaarsch := daily.User
	name := format.PersonNameOr(sjaarsch.FirstName, sjaarsch.LastName, sjaarsch.Username)
	if name == "" {
		name = fmt.Sprintf("lid #%d", sjaarsch.ID)
	}

	handlers.RecordActivity(h.activityStore, r, "sjaarsch", "reset", sjaarsch.ID, fmt.Sprintf("Sjaarsch van de dag opnieuw geschud: %s", name))
	handlers.SendPopup(w, fmt.Sprintf("Sjaarsch van de dag is nu %s", name))
	w.WriteHeader(http.StatusOK)
}
