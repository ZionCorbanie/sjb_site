package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	mediatemplates "sjb_site/internal/templates/media"
)

const (
	maxBromtolTitleLength  = 255
	maxBromtolRequestBytes = mediafiles.MaxBromtolPDFBytes + (2 << 20)
	bromtolFormParseMemory = 32 << 20
)

type BromtolManageHandler struct {
	bromtolStore  store.BromtolStore
	files         *mediafiles.Service
	activityStore store.ActivityStore
	thumbnailer   mediafiles.PDFThumbnailer
}

type BromtolManageHandlerParams struct {
	BromtolStore  store.BromtolStore
	Files         *mediafiles.Service
	ActivityStore store.ActivityStore
	Thumbnailer   mediafiles.PDFThumbnailer
}

func NewBromtolManageHandler(params BromtolManageHandlerParams) *BromtolManageHandler {
	thumbnailer := params.Thumbnailer
	if thumbnailer == nil {
		thumbnailer = mediafiles.NewPDPopplerThumbnailer()
	}
	return &BromtolManageHandler{
		bromtolStore:  params.BromtolStore,
		files:         params.Files,
		activityStore: params.ActivityStore,
		thumbnailer:   thumbnailer,
	}
}

func validateBromtolTitle(title string) string {
	if title == "" {
		return "Vul een titel voor de Bromtol in."
	}
	if len([]rune(title)) > maxBromtolTitleLength {
		return "De titel mag maximaal 255 tekens bevatten."
	}
	return ""
}

func bromtolDateLabel(record store.Bromtol) string {
	return mediatemplates.DateLabel(record.Date)
}

func (h *BromtolManageHandler) newFormView(r *http.Request, title, message string) mediatemplates.AdminBromtolFormView {
	return mediatemplates.AdminBromtolFormView{
		IsNew:        true,
		Bromtol:      store.Bromtol{Title: title},
		ErrorMessage: message,
		IsAdmin:      middleware.IsAdmin(r.Context()),
	}
}

func (h *BromtolManageHandler) editFormView(r *http.Request, record store.Bromtol, message string, saved bool) mediatemplates.AdminBromtolFormView {
	thumbnailURL := ""
	if record.Thumbnail != "" {
		thumbnailURL = bromtolThumbnailURL(record.ID)
	}
	dateInput := ""
	if !record.Date.IsZero() {
		dateInput = record.Date.Format("2006-01-02")
	}
	return mediatemplates.AdminBromtolFormView{
		IsNew:        false,
		Bromtol:      record,
		DateInput:    dateInput,
		ThumbnailURL: thumbnailURL,
		PDFURL:       bromtolPDFURL(record.ID),
		Saved:        saved,
		ErrorMessage: message,
		IsAdmin:      middleware.IsAdmin(r.Context()),
	}
}

func parseBromtolDate(raw string, fallback time.Time) (time.Time, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, ""
	}
	parsed, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return time.Time{}, "Vul een geldige uitbrengdatum in (jjjj-mm-dd)."
	}
	return parsed, ""
}

func (h *BromtolManageHandler) renderForm(w http.ResponseWriter, r *http.Request, status int, view mediatemplates.AdminBromtolFormView) {
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, "Sint Jansbrug - Bromtol", mediatemplates.AdminBromtolForm(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, "Sint Jansbrug - Bromtol", mediatemplates.AdminBromtolForm(view))
}

func (h *BromtolManageHandler) List(w http.ResponseWriter, r *http.Request) {
	bromtols, err := h.bromtolStore.ListBromtols()
	if err != nil {
		http.Error(w, "Error getting Bromtols", http.StatusInternalServerError)
		return
	}
	items := make([]mediatemplates.AdminBromtolItemView, 0, len(*bromtols))
	for _, record := range *bromtols {
		thumbnailURL := ""
		if record.Thumbnail != "" {
			thumbnailURL = bromtolThumbnailURL(record.ID)
		}
		items = append(items, mediatemplates.AdminBromtolItemView{
			Bromtol:      record,
			PDFURL:       bromtolPDFURL(record.ID),
			ThumbnailURL: thumbnailURL,
			DateLabel:    bromtolDateLabel(record),
		})
	}
	handlers.RenderCardPage(w, r, "Sint Jansbrug - Bromtols beheren", mediatemplates.AdminBromtols(mediatemplates.AdminBromtolListView{
		Items:   items,
		Saved:   r.URL.Query().Get("saved") == "1",
		Deleted: r.URL.Query().Get("deleted") == "1",
		IsAdmin: middleware.IsAdmin(r.Context()),
	}))
}

func (h *BromtolManageHandler) New(w http.ResponseWriter, r *http.Request) {
	h.renderForm(w, r, http.StatusOK, h.newFormView(r, "", ""))
}

func (h *BromtolManageHandler) getRecord(w http.ResponseWriter, r *http.Request) (*store.Bromtol, bool) {
	id, err := parseBromtolID(r)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
		return nil, false
	}
	record, err := h.bromtolStore.GetBromtol(id)
	if err != nil {
		http.Error(w, "Error getting Bromtol", http.StatusInternalServerError)
		return nil, false
	}
	if record == nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
		return nil, false
	}
	return record, true
}

func (h *BromtolManageHandler) Edit(w http.ResponseWriter, r *http.Request) {
	record, ok := h.getRecord(w, r)
	if !ok {
		return
	}
	h.renderForm(w, r, http.StatusOK, h.editFormView(r, *record, "", r.URL.Query().Get("saved") == "1"))
}

func bromtolRequestError(err error) (int, string) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return http.StatusBadRequest, "De upload is te groot (maximaal 512 MB)."
	}
	return http.StatusBadRequest, "Het uploadformulier kon niet worden gelezen."
}

func bromtolSaveError(err error) (int, string) {
	switch {
	case errors.Is(err, mediafiles.ErrInvalidPDF):
		return http.StatusBadRequest, "Het gekozen bestand is geen geldige PDF."
	case errors.Is(err, mediafiles.ErrPDFTooLarge):
		return http.StatusBadRequest, "De PDF is te groot (maximaal 512 MB)."
	case errors.Is(err, fs.ErrPermission):
		return http.StatusInternalServerError, "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT."
	case errors.Is(err, fs.ErrNotExist):
		return http.StatusInternalServerError, "De mediacatalogus is niet gevonden of niet leesbaar. Controleer MEDIA_ROOT en de mediaopslag."
	default:
		slog.Error("Bromtol-PDF verwerken mislukt", slog.Any("err", err))
		return http.StatusInternalServerError, "De Bromtol kon niet worden verwerkt."
	}
}

func (h *BromtolManageHandler) saveUploadedPDF(ctx context.Context, header *multipart.FileHeader, src io.Reader) (string, string, int, string) {
	if header == nil || strings.TrimSpace(header.Filename) == "" {
		return "", "", http.StatusBadRequest, "Kies een PDF-bestand."
	}
	if header.Size <= 0 {
		return "", "", http.StatusBadRequest, "Het gekozen PDF-bestand is leeg."
	}
	if header.Size > mediafiles.MaxBromtolPDFBytes {
		return "", "", http.StatusBadRequest, "De PDF is te groot (maximaal 512 MB)."
	}
	originalName := strings.ReplaceAll(strings.TrimSpace(header.Filename), "\\", "/")
	if !strings.EqualFold(path.Ext(originalName), ".pdf") {
		return "", "", http.StatusBadRequest, "Upload een PDF-bestand (.pdf)."
	}

	filename, err := h.files.SaveBromtolPDF(originalName, src, mediafiles.MaxBromtolPDFBytes)
	if err != nil {
		status, message := bromtolSaveError(err)
		return "", "", status, message
	}
	thumbnail, err := h.files.GenerateBromtolThumbnail(ctx, filename, h.thumbnailer)
	if err != nil {
		slog.Warn("Bromtol-thumbnail genereren mislukt", slog.Any("err", err))
		_ = h.files.DeleteBromtolPDF(filename)
		return "", "", http.StatusBadRequest, "De PDF kon niet worden gelezen of er kon geen thumbnail worden gemaakt."
	}
	return filename, thumbnail, 0, ""
}

func (h *BromtolManageHandler) cleanupFiles(filename, thumbnail string) {
	if filename != "" {
		if err := h.files.DeleteBromtolPDF(filename); err != nil {
			slog.Warn("Bromtol-PDF opruimen mislukt", slog.String("filename", filename), slog.Any("err", err))
		}
	}
	if thumbnail != "" {
		if err := h.files.DeleteBromtolThumbnail(thumbnail); err != nil {
			slog.Warn("Bromtol-thumbnail opruimen mislukt", slog.String("thumbnail", thumbnail), slog.Any("err", err))
		}
	}
}

func (h *BromtolManageHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBromtolRequestBytes)
	parseErr := r.ParseMultipartForm(bromtolFormParseMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		status, message := bromtolRequestError(parseErr)
		h.renderForm(w, r, status, h.newFormView(r, "", message))
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if message := validateBromtolTitle(title); message != "" {
		h.renderForm(w, r, http.StatusBadRequest, h.newFormView(r, title, message))
		return
	}
	file, header, err := r.FormFile("pdf")
	if err != nil {
		message := "Het PDF-bestand kon niet worden gelezen."
		if errors.Is(err, http.ErrMissingFile) {
			message = "Kies een PDF-bestand om te uploaden."
		}
		h.renderForm(w, r, http.StatusBadRequest, h.newFormView(r, title, message))
		return
	}
	defer file.Close()

	filename, thumbnail, status, message := h.saveUploadedPDF(r.Context(), header, file)
	if message != "" {
		h.renderForm(w, r, status, h.newFormView(r, title, message))
		return
	}
	record := &store.Bromtol{
		Title:     title,
		Filename:  filename,
		Thumbnail: thumbnail,
		Date:      time.Now(),
	}
	if err := h.bromtolStore.CreateBromtol(record); err != nil {
		h.cleanupFiles(filename, thumbnail)
		slog.Error("Bromtol opslaan mislukt", slog.Any("err", err))
		h.renderForm(w, r, http.StatusInternalServerError, h.newFormView(r, title, "De Bromtol kon niet worden opgeslagen."))
		return
	}

	handlers.RecordActivity(h.activityStore, r, "media", "bromtol_created", record.ID, fmt.Sprintf("Bromtol “%s” geüpload", record.Title))
	http.Redirect(w, r, "/media/bromtol/beheer?saved=1", http.StatusSeeOther)
}

func (h *BromtolManageHandler) Update(w http.ResponseWriter, r *http.Request) {
	existing, ok := h.getRecord(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBromtolRequestBytes)
	parseErr := r.ParseMultipartForm(bromtolFormParseMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		status, message := bromtolRequestError(parseErr)
		h.renderForm(w, r, status, h.editFormView(r, *existing, message, false))
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	viewRecord := *existing
	viewRecord.Title = title
	if message := validateBromtolTitle(title); message != "" {
		h.renderForm(w, r, http.StatusBadRequest, h.editFormView(r, viewRecord, message, false))
		return
	}
	rawDate := strings.TrimSpace(r.FormValue("date"))
	releaseDate, dateMessage := parseBromtolDate(rawDate, existing.Date)
	if dateMessage != "" {
		view := h.editFormView(r, viewRecord, dateMessage, false)
		view.DateInput = rawDate
		h.renderForm(w, r, http.StatusBadRequest, view)
		return
	}

	var newFilename, newThumbnail string
	replacePDF := false
	file, header, err := r.FormFile("pdf")
	if err == nil {
		defer file.Close()
		if header != nil && strings.TrimSpace(header.Filename) != "" {
			replacePDF = true
			var status int
			var message string
			newFilename, newThumbnail, status, message = h.saveUploadedPDF(r.Context(), header, file)
			if message != "" {
				h.renderForm(w, r, status, h.editFormView(r, viewRecord, message, false))
				return
			}
		}
	} else if !errors.Is(err, http.ErrMissingFile) {
		h.renderForm(w, r, http.StatusBadRequest, h.editFormView(r, viewRecord, "Het PDF-bestand kon niet worden gelezen.", false))
		return
	}

	updated := *existing
	updated.Title = title
	updated.Date = releaseDate
	if replacePDF {
		updated.Filename = newFilename
		updated.Thumbnail = newThumbnail
	}
	if err := h.bromtolStore.UpdateBromtol(&updated); err != nil {
		if replacePDF {
			h.cleanupFiles(newFilename, newThumbnail)
		}
		slog.Error("Bromtol bijwerken mislukt", slog.Uint64("bromtol_id", uint64(updated.ID)), slog.Any("err", err))
		h.renderForm(w, r, http.StatusInternalServerError, h.editFormView(r, viewRecord, "De Bromtol kon niet worden opgeslagen.", false))
		return
	}
	if replacePDF {
		h.cleanupFiles(existing.Filename, existing.Thumbnail)
	}

	handlers.RecordActivity(h.activityStore, r, "media", "bromtol_updated", updated.ID, fmt.Sprintf("Bromtol “%s” aangepast", updated.Title))
	http.Redirect(w, r, fmt.Sprintf("/media/bromtol/beheer/%d?saved=1", updated.ID), http.StatusSeeOther)
}

func (h *BromtolManageHandler) Delete(w http.ResponseWriter, r *http.Request) {
	record, ok := h.getRecord(w, r)
	if !ok {
		return
	}
	if err := h.bromtolStore.DeleteBromtol(record.ID); err != nil {
		slog.Error("Bromtol verwijderen mislukt", slog.Uint64("bromtol_id", uint64(record.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting Bromtol", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles(record.Filename, record.Thumbnail)
	handlers.RecordActivity(h.activityStore, r, "media", "bromtol_deleted", record.ID, fmt.Sprintf("Bromtol “%s” verwijderd", record.Title))
	http.Redirect(w, r, "/media/bromtol/beheer?deleted=1", http.StatusSeeOther)
}
