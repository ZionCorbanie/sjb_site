package handlers

import (
	"net/http"
	"strings"
)

// StaticFileHandler serves the generated CSS, vendored scripts and static
// images under /static/. Versioned URLs (created by stylesheetHref) are
// immutable; other assets get a short cache lifetime so updates are still
// picked up without a full cache-busting rebuild.
func StaticFileHandler(dir string) http.Handler {
	files := http.StripPrefix("/static/", http.FileServer(http.Dir(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") {
			switch {
			case r.URL.Query().Get("v") != "":
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case strings.HasPrefix(r.URL.Path, "/static/img/"):
				w.Header().Set("Cache-Control", "public, max-age=86400")
			default:
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
		}
		files.ServeHTTP(w, r)
	})
}
