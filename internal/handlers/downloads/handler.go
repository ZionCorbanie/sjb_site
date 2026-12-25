package downloads

import (
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	downloadtemplates "sjb_site/internal/templates/downloads"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	downloadStore store.DownloadStore
	files         *mediafiles.Service
}

type HandlerParams struct {
	DownloadStore store.DownloadStore
	Files         *mediafiles.Service
}

func NewHandler(params HandlerParams) *Handler {
	return &Handler{
		downloadStore: params.DownloadStore,
		files:         params.Files,
	}
}

func parseDownloadID(r *http.Request, param string) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, param), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("ongeldige download")
	}
	return uint(value), nil
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	sections, err := h.downloadStore.ListDownloadSections()
	if err != nil {
		http.Error(w, "Error getting download sections", http.StatusInternalServerError)
		return
	}
	subsections, err := h.downloadStore.ListDownloadSubsections()
	if err != nil {
		http.Error(w, "Error getting download subsections", http.StatusInternalServerError)
		return
	}
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		http.Error(w, "Error getting downloads", http.StatusInternalServerError)
		return
	}

	subsectionsBySection := map[uint][]store.DownloadSubsection{}
	for _, subsection := range *subsections {
		subsectionsBySection[subsection.SectionID] = append(subsectionsBySection[subsection.SectionID], subsection)
	}
	itemsBySubsection := map[uint][]store.DownloadItem{}
	for _, item := range *items {
		itemsBySubsection[item.SubsectionID] = append(itemsBySubsection[item.SubsectionID], item)
	}

	sectionViews := make([]downloadtemplates.PublicSectionView, 0, len(*sections))
	for _, section := range *sections {
		subsectionViews := make([]downloadtemplates.PublicSubsectionView, 0, len(subsectionsBySection[section.ID]))
		for _, subsection := range subsectionsBySection[section.ID] {
			downloadViews := make([]downloadtemplates.PublicDownloadView, 0, len(itemsBySubsection[subsection.ID]))
			for _, item := range itemsBySubsection[subsection.ID] {
				downloadViews = append(downloadViews, downloadtemplates.PublicDownloadView{
					ID:           item.ID,
					Title:        item.Title,
					Description:  item.Description,
					KindLabel:    downloadtemplates.DownloadKindLabel(item.OriginalName),
					SizeLabel:    downloadtemplates.FileSizeLabel(item.Size),
					UpdatedLabel: downloadtemplates.DownloadUpdatedLabel(item.UpdatedAt),
					DownloadURL:  downloadtemplates.DownloadURL(item.ID),
					OriginalName: item.OriginalName,
				})
			}
			subsectionViews = append(subsectionViews, downloadtemplates.PublicSubsectionView{
				Title:     subsection.Title,
				Downloads: downloadViews,
			})
		}
		sectionViews = append(sectionViews, downloadtemplates.PublicSectionView{
			Title:       section.Title,
			Description: section.Description,
			Subsections: subsectionViews,
		})
	}

	handlers.RenderTemplate(w, r, downloadtemplates.PublicPage(downloadtemplates.PublicPageView{
		Sections:  sectionViews,
		CanManage: middleware.IsAdmin(r.Context()),
	}))
}

func (h *Handler) File(w http.ResponseWriter, r *http.Request) {
	id, err := parseDownloadID(r, "downloadId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := h.downloadStore.GetDownloadItem(id)
	if err != nil {
		http.Error(w, "Error getting download", http.StatusInternalServerError)
		return
	}
	if item == nil {
		http.NotFound(w, r)
		return
	}
	file, info, err := h.files.OpenDownloadFile(item.Filename)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidDownload) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Downloadbestand openen mislukt", slog.Uint64("download_id", uint64(item.ID)), slog.Any("err", err))
		http.Error(w, "Document niet beschikbaar", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	name := strings.TrimSpace(item.OriginalName)
	if name == "" {
		name = item.Filename
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
