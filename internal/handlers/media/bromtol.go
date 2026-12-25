package media

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	mediatemplates "sjb_site/internal/templates/media"

	"github.com/go-chi/chi/v5"
)

const defaultBromtolPlaceholder = "/static/img/placeholder-group.png"

type BromtolHandler struct {
	bromtolStore store.BromtolStore
	files        *mediafiles.Service
}

type BromtolHandlerParams struct {
	BromtolStore store.BromtolStore
	Files        *mediafiles.Service
}

func NewBromtolHandler(params BromtolHandlerParams) *BromtolHandler {
	return &BromtolHandler{
		bromtolStore: params.BromtolStore,
		files:        params.Files,
	}
}

func parseBromtolID(r *http.Request) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, "bromtolId"), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("ongeldige bromtol")
	}
	return uint(value), nil
}

func bromtolPDFURL(id uint) string {
	return fmt.Sprintf("/media/bromtol/%d/pdf", id)
}

func bromtolThumbnailURL(id uint) string {
	return fmt.Sprintf("/media/bromtol/%d/thumbnail", id)
}

func canManageBromtols(r *http.Request) bool {
	return middleware.IsAdmin(r.Context()) || middleware.HasPermission(r.Context(), store.PermissionMediaBromtolsManage)
}

func (h *BromtolHandler) getRecord(w http.ResponseWriter, r *http.Request) (*store.Bromtol, bool) {
	id, err := parseBromtolID(r)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	record, err := h.bromtolStore.GetBromtol(id)
	if err != nil {
		http.Error(w, "Error getting Bromtol", http.StatusInternalServerError)
		return nil, false
	}
	if record == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return record, true
}

func (h *BromtolHandler) List(w http.ResponseWriter, r *http.Request) {
	bromtols, err := h.bromtolStore.ListBromtols()
	if err != nil {
		http.Error(w, "Error getting Bromtols", http.StatusInternalServerError)
		return
	}
	items := make([]mediatemplates.BromtolCardView, 0, len(*bromtols))
	for _, record := range *bromtols {
		thumbnailURL := defaultBromtolPlaceholder
		if record.Thumbnail != "" {
			thumbnailURL = bromtolThumbnailURL(record.ID)
		}
		items = append(items, mediatemplates.BromtolCardView{
			ID:           record.ID,
			Title:        record.Title,
			PDFURL:       bromtolPDFURL(record.ID),
			ThumbnailURL: thumbnailURL,
			DateLabel:    mediatemplates.DateLabel(record.Date),
		})
	}
	handlers.RenderTemplate(w, r, mediatemplates.BromtolPage(mediatemplates.BromtolPageView{
		Items:     items,
		CanManage: canManageBromtols(r),
	}))
}

func (h *BromtolHandler) PDF(w http.ResponseWriter, r *http.Request) {
	record, ok := h.getRecord(w, r)
	if !ok {
		return
	}
	file, info, err := h.files.OpenBromtolPDF(record.Filename)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidPDF) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Bromtol-PDF openen mislukt", slog.Uint64("bromtol_id", uint64(record.ID)), slog.Any("err", err))
		http.Error(w, "PDF niet beschikbaar", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", "application/pdf")
	disposition := mime.FormatMediaType("inline", map[string]string{"filename": record.Filename})
	if disposition == "" {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (h *BromtolHandler) Thumbnail(w http.ResponseWriter, r *http.Request) {
	record, ok := h.getRecord(w, r)
	if !ok {
		return
	}
	file, info, err := h.files.OpenBromtolThumbnail(record.Thumbnail)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidPDF) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Bromtol-thumbnail openen mislukt", slog.Uint64("bromtol_id", uint64(record.ID)), slog.Any("err", err))
		http.Error(w, "Thumbnail niet beschikbaar", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
