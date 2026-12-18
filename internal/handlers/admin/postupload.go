package admin

import (
	"encoding/json"
	"net/http"
	"sjb_site/internal/handlers"
	"sjb_site/internal/middleware"
)

type PostUploadHandler struct{}

func NewPostUploadHandler() *PostUploadHandler {
	return &PostUploadHandler{}
}

func (h *PostUploadHandler) Upload(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdmin(r.Context()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	path, uploaded, err := handlers.SaveUploadedImage(r, "image", "static/uploads/posts", "")
	if err != nil {
		http.Error(w, "Unable to save file", http.StatusInternalServerError)
		return
	}
	if !uploaded {
		http.Error(w, "Failed to get image", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"path": path}); err != nil {
		http.Error(w, "Unable to write response", http.StatusInternalServerError)
	}
}
