package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"sjb_site/internal/handlers"
	"sjb_site/internal/mail"
	"sjb_site/internal/store"
	"sjb_site/internal/templates/components"
)

const (
	testMailRecipient = "itb@sintjansbrug.nl"
	testMailSubject   = "Testmail vanaf de SJB-site"
)

type TestMailHandler struct {
	mailer        mail.Mailer
	activityStore store.ActivityStore
}

type TestMailHandlerParams struct {
	Mailer        mail.Mailer
	ActivityStore store.ActivityStore
}

func NewTestMailHandler(params TestMailHandlerParams) *TestMailHandler {
	return &TestMailHandler{
		mailer:        params.Mailer,
		activityStore: params.ActivityStore,
	}
}

// Send emails a test message to the fixed ITB address using the configured
// mailer. The recipient cannot be influenced by the request.
func (h *TestMailHandler) Send(w http.ResponseWriter, r *http.Request) {
	if h.mailer == nil {
		slog.Error("Testmail versturen mislukt: mailer niet geconfigureerd")
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, components.StatusMessage(errors.New("Testmail versturen mislukt"), ""))
		return
	}

	message := mail.Message{
		To:      testMailRecipient,
		Subject: testMailSubject,
		TextBody: fmt.Sprintf(`Dit is een automatische testmail vanaf de beheeromgeving van de SJB-site.

Als je deze e-mail ontvangt, werkt de mailconfiguratie van de site.

Verzonden op %s.
`, time.Now().Format("02-01-2006 15:04:05 MST")),
	}
	if err := h.mailer.SendMail(r.Context(), message); err != nil {
		slog.Error("Testmail versturen mislukt", slog.String("to", testMailRecipient), slog.Any("err", err))
		handlers.RenderStatusTemplate(w, r, http.StatusBadGateway, components.StatusMessage(errors.New("Testmail versturen mislukt"), ""))
		return
	}

	handlers.RecordActivity(h.activityStore, r, "system", "testmail", 0, fmt.Sprintf("Testmail verstuurd naar %s", testMailRecipient))
	handlers.SendPopup(w, fmt.Sprintf("Testmail verstuurd naar %s", testMailRecipient))
	w.WriteHeader(http.StatusOK)
}
