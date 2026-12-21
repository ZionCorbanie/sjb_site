package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"

	"github.com/a-h/templ"
)

func IsHTMX(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

func RenderTemplate(w http.ResponseWriter, r *http.Request, c templ.Component) {
	if err := c.Render(r.Context(), w); err != nil {
		http.Error(w, "Error rendering template", http.StatusInternalServerError)
	}
}

func RenderStatusTemplate(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.WriteHeader(status)
	RenderTemplate(w, r, c)
}

// StaticPage returns a handler for a full-page component that renders its own
// document layout (for example via ContentLayout).
func StaticPage(c templ.Component) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		RenderTemplate(w, r, c)
	}
}

func RenderPage(w http.ResponseWriter, r *http.Request, title string, c templ.Component) {
	RenderTemplate(w, r, templates.Layout(c, title))
}

func RenderCardPage(w http.ResponseWriter, r *http.Request, title string, c templ.Component) {
	RenderPage(w, r, title, components.Card(c))
}

func RenderStatusCardPage(w http.ResponseWriter, r *http.Request, status int, title string, c templ.Component) {
	RenderStatusTemplate(w, r, status, templates.Layout(components.Card(c), title))
}

func SendPopup(w http.ResponseWriter, message string) {
	payload, err := json.Marshal(map[string]string{"message": message})
	if err != nil {
		return
	}
	w.Header().Set("HX-Trigger", string(payload))
}
