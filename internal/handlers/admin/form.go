package admin

import (
	"net/http"
	"sjb_site/internal/handlers"
	"sjb_site/internal/templates"
)

func renderFormError(w http.ResponseWriter, r *http.Request, targetID string, message string) {
	handlers.RenderStatusTemplate(w, r, http.StatusBadRequest, templates.AdminFormError(targetID, message))
}
