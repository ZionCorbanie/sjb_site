package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/templates"
	"sjb_site/internal/templates/components"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"
)

func IsHTMX(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

func RenderTemplate(w http.ResponseWriter, r *http.Request, c templ.Component) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	if err := c.Render(r.Context(), w); err != nil {
		http.Error(w, "Error rendering template", http.StatusInternalServerError)
	}
}

func RenderStatusTemplate(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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

// MultipartUploadErrorMessage returns the user-facing message for a failed
// multipart form parse, including requests that exceed the upload cap.
func MultipartUploadErrorMessage(err error) string {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return "De upload is te groot (maximaal 512 MB)."
	}
	return "Het uploadformulier kon niet worden gelezen."
}

// ParsePathID parses a positive numeric chi URL parameter.
func ParsePathID(r *http.Request, param string) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, param), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("ongeldig id")
	}
	return uint(value), nil
}
