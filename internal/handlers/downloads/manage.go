package downloads

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/store"
	downloadtemplates "sjb_site/internal/templates/downloads"
)

const (
	maxDownloadTitleLength       = 255
	maxDownloadDescriptionLength = 512
	maxDownloadRequestBytes      = mediafiles.MaxDownloadFileBytes + (2 << 20)
	downloadFormParseMemory      = 32 << 20
)

type ManageHandler struct {
	downloadStore store.DownloadStore
	files         *mediafiles.Service
	activityStore store.ActivityStore
}

type ManageHandlerParams struct {
	DownloadStore store.DownloadStore
	Files         *mediafiles.Service
	ActivityStore store.ActivityStore
}

func NewManageHandler(params ManageHandlerParams) *ManageHandler {
	return &ManageHandler{
		downloadStore: params.DownloadStore,
		files:         params.Files,
		activityStore: params.ActivityStore,
	}
}

func validateDownloadText(title, description string) string {
	if title == "" {
		return "Vul een titel in."
	}
	if len([]rune(title)) > maxDownloadTitleLength {
		return "De titel mag maximaal 255 tekens bevatten."
	}
	if len([]rune(description)) > maxDownloadDescriptionLength {
		return "De omschrijving mag maximaal 512 tekens bevatten."
	}
	return ""
}

func parseDownloadPosition(raw string, fallback int) (int, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, ""
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 || value > 99999 {
		return 0, "Vul een geldige volgorde in (0 tot en met 99999)."
	}
	return value, ""
}

func parseDownloadPathID(r *http.Request, param string) (uint, error) {
	return parseDownloadID(r, param)
}

func (h *ManageHandler) renderSectionForm(w http.ResponseWriter, r *http.Request, status int, view downloadtemplates.AdminSectionFormView) {
	title := "Sint Jansbrug - Downloadkop bewerken"
	if view.IsNew {
		title = "Sint Jansbrug - Nieuwe downloadkop"
	}
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, title, downloadtemplates.AdminSectionForm(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, title, downloadtemplates.AdminSectionForm(view))
}

func (h *ManageHandler) renderSubsectionForm(w http.ResponseWriter, r *http.Request, status int, view downloadtemplates.AdminSubsectionFormView) {
	title := "Sint Jansbrug - Subkop bewerken"
	if view.IsNew {
		title = "Sint Jansbrug - Nieuwe subkop"
	}
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, title, downloadtemplates.AdminSubsectionForm(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, title, downloadtemplates.AdminSubsectionForm(view))
}

func (h *ManageHandler) renderDownloadForm(w http.ResponseWriter, r *http.Request, status int, view downloadtemplates.AdminDownloadFormView) {
	title := "Sint Jansbrug - Document bewerken"
	if view.IsNew {
		title = "Sint Jansbrug - Document toevoegen"
	}
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, title, downloadtemplates.AdminDownloadForm(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, title, downloadtemplates.AdminDownloadForm(view))
}

func (h *ManageHandler) Index(w http.ResponseWriter, r *http.Request) {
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

	sectionViews := make([]downloadtemplates.AdminSectionView, 0, len(*sections))
	for _, section := range *sections {
		subsectionViews := make([]downloadtemplates.AdminSubsectionView, 0, len(subsectionsBySection[section.ID]))
		for _, subsection := range subsectionsBySection[section.ID] {
			downloadViews := make([]downloadtemplates.AdminDownloadView, 0, len(itemsBySubsection[subsection.ID]))
			for _, item := range itemsBySubsection[subsection.ID] {
				downloadViews = append(downloadViews, downloadtemplates.AdminDownloadView{
					Download:     item,
					DownloadURL:  downloadtemplates.DownloadURL(item.ID),
					KindLabel:    downloadtemplates.DownloadKindLabel(item.OriginalName),
					SizeLabel:    downloadtemplates.FileSizeLabel(item.Size),
					UpdatedLabel: downloadtemplates.DownloadUpdatedLabel(item.UpdatedAt),
				})
			}
			subsectionViews = append(subsectionViews, downloadtemplates.AdminSubsectionView{
				Subsection: subsection,
				Downloads:  downloadViews,
			})
		}
		sectionViews = append(sectionViews, downloadtemplates.AdminSectionView{
			Section:     section,
			Subsections: subsectionViews,
		})
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Downloads beheren", downloadtemplates.AdminIndex(downloadtemplates.AdminIndexView{
		Sections: sectionViews,
		Saved:    r.URL.Query().Get("saved") == "1",
		Deleted:  r.URL.Query().Get("deleted") == "1",
	}))
}

func (h *ManageHandler) nextSectionPosition() int {
	sections, err := h.downloadStore.ListDownloadSections()
	if err != nil {
		return 0
	}
	highest := 0
	for _, section := range *sections {
		if section.Position > highest {
			highest = section.Position
		}
	}
	return highest + 1
}

func (h *ManageHandler) nextSubsectionPosition(sectionID uint) int {
	subsections, err := h.downloadStore.ListDownloadSubsections()
	if err != nil {
		return 0
	}
	highest := 0
	for _, subsection := range *subsections {
		if subsection.SectionID == sectionID && subsection.Position > highest {
			highest = subsection.Position
		}
	}
	return highest + 1
}

func (h *ManageHandler) nextDownloadPosition(subsectionID uint) int {
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		return 0
	}
	highest := 0
	for _, item := range *items {
		if item.SubsectionID == subsectionID && item.Position > highest {
			highest = item.Position
		}
	}
	return highest + 1
}

func (h *ManageHandler) NewSection(w http.ResponseWriter, r *http.Request) {
	h.renderSectionForm(w, r, http.StatusOK, downloadtemplates.AdminSectionFormView{
		IsNew:    true,
		Position: strconv.Itoa(h.nextSectionPosition()),
	})
}

func (h *ManageHandler) CreateSection(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderSectionForm(w, r, http.StatusBadRequest, downloadtemplates.AdminSectionFormView{
			IsNew:        true,
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	rawPosition := strings.TrimSpace(r.FormValue("position"))
	view := downloadtemplates.AdminSectionFormView{
		IsNew:    true,
		Section:  store.DownloadSection{Title: title, Description: description},
		Position: rawPosition,
	}
	if message := validateDownloadText(title, description); message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	position, message := parseDownloadPosition(rawPosition, h.nextSectionPosition())
	if message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	section := &store.DownloadSection{Title: title, Description: description, Position: position}
	if err := h.downloadStore.CreateDownloadSection(section); err != nil {
		slog.Error("Downloadkop opslaan mislukt", slog.Any("err", err))
		view.ErrorMessage = "De kop kon niet worden opgeslagen."
		h.renderSectionForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "section_created", section.ID, fmt.Sprintf("Downloadkop “%s” aangemaakt", section.Title))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) EditSection(w http.ResponseWriter, r *http.Request) {
	id, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	section, err := h.downloadStore.GetDownloadSection(id)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return
	}
	if section == nil {
		http.NotFound(w, r)
		return
	}
	h.renderSectionForm(w, r, http.StatusOK, downloadtemplates.AdminSectionFormView{
		Section:  *section,
		Position: strconv.Itoa(section.Position),
	})
}

func (h *ManageHandler) UpdateSection(w http.ResponseWriter, r *http.Request) {
	id, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	existing, err := h.downloadStore.GetDownloadSection(id)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderSectionForm(w, r, http.StatusBadRequest, downloadtemplates.AdminSectionFormView{
			Section:      *existing,
			Position:     strconv.Itoa(existing.Position),
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	rawPosition := strings.TrimSpace(r.FormValue("position"))
	view := downloadtemplates.AdminSectionFormView{
		Section:  store.DownloadSection{ID: existing.ID, Title: title, Description: description},
		Position: rawPosition,
	}
	if message := validateDownloadText(title, description); message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	position, message := parseDownloadPosition(rawPosition, existing.Position)
	if message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	updated := *existing
	updated.Title = title
	updated.Description = description
	updated.Position = position
	if err := h.downloadStore.UpdateDownloadSection(&updated); err != nil {
		slog.Error("Downloadkop bijwerken mislukt", slog.Uint64("section_id", uint64(updated.ID)), slog.Any("err", err))
		view.ErrorMessage = "De kop kon niet worden opgeslagen."
		h.renderSectionForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "section_updated", updated.ID, fmt.Sprintf("Downloadkop “%s” aangepast", updated.Title))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) DeleteSection(w http.ResponseWriter, r *http.Request) {
	id, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	section, err := h.downloadStore.GetDownloadSection(id)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return
	}
	if section == nil {
		http.NotFound(w, r)
		return
	}
	subsections, err := h.downloadStore.ListDownloadSubsections()
	if err != nil {
		http.Error(w, "Error getting download subsections", http.StatusInternalServerError)
		return
	}
	subsectionIDs := map[uint]bool{}
	for _, subsection := range *subsections {
		if subsection.SectionID == section.ID {
			subsectionIDs[subsection.ID] = true
		}
	}
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		http.Error(w, "Error getting downloads", http.StatusInternalServerError)
		return
	}
	var files []string
	for _, item := range *items {
		if subsectionIDs[item.SubsectionID] {
			files = append(files, item.Filename)
		}
	}
	if err := h.downloadStore.DeleteDownloadSection(section.ID); err != nil {
		slog.Error("Downloadkop verwijderen mislukt", slog.Uint64("section_id", uint64(section.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting download section", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles(files)
	handlers.RecordActivity(h.activityStore, r, "downloads", "section_deleted", section.ID, fmt.Sprintf("Downloadkop “%s” verwijderd", section.Title))
	http.Redirect(w, r, "/admin/downloads?deleted=1", http.StatusSeeOther)
}

func (h *ManageHandler) NewSubsection(w http.ResponseWriter, r *http.Request) {
	sectionID, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	section, err := h.downloadStore.GetDownloadSection(sectionID)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return
	}
	if section == nil {
		http.NotFound(w, r)
		return
	}
	h.renderSubsectionForm(w, r, http.StatusOK, downloadtemplates.AdminSubsectionFormView{
		IsNew:    true,
		Section:  *section,
		Position: strconv.Itoa(h.nextSubsectionPosition(section.ID)),
	})
}

func (h *ManageHandler) CreateSubsection(w http.ResponseWriter, r *http.Request) {
	sectionID, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	section, err := h.downloadStore.GetDownloadSection(sectionID)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return
	}
	if section == nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderSubsectionForm(w, r, http.StatusBadRequest, downloadtemplates.AdminSubsectionFormView{
			IsNew:        true,
			Section:      *section,
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	rawPosition := strings.TrimSpace(r.FormValue("position"))
	view := downloadtemplates.AdminSubsectionFormView{
		IsNew:      true,
		Section:    *section,
		Subsection: store.DownloadSubsection{SectionID: section.ID, Title: title},
		Position:   rawPosition,
	}
	if message := validateDownloadText(title, ""); message != "" {
		view.ErrorMessage = message
		h.renderSubsectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	position, message := parseDownloadPosition(rawPosition, h.nextSubsectionPosition(section.ID))
	if message != "" {
		view.ErrorMessage = message
		h.renderSubsectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	subsection := &store.DownloadSubsection{SectionID: section.ID, Title: title, Position: position}
	if err := h.downloadStore.CreateDownloadSubsection(subsection); err != nil {
		slog.Error("Download-subkop opslaan mislukt", slog.Any("err", err))
		view.ErrorMessage = "De subkop kon niet worden opgeslagen."
		h.renderSubsectionForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "subsection_created", subsection.ID, fmt.Sprintf("Download-subkop “%s” aangemaakt", subsection.Title))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) loadSubsectionContext(w http.ResponseWriter, r *http.Request) (*store.DownloadSubsection, *store.DownloadSection, bool) {
	subID, err := parseDownloadPathID(r, "subsectionId")
	if err != nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	subsection, err := h.downloadStore.GetDownloadSubsection(subID)
	if err != nil {
		http.Error(w, "Error getting download subsection", http.StatusInternalServerError)
		return nil, nil, false
	}
	if subsection == nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	section, err := h.downloadStore.GetDownloadSection(subsection.SectionID)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return nil, nil, false
	}
	if section == nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	return subsection, section, true
}

func (h *ManageHandler) EditSubsection(w http.ResponseWriter, r *http.Request) {
	subsection, section, ok := h.loadSubsectionContext(w, r)
	if !ok {
		return
	}
	h.renderSubsectionForm(w, r, http.StatusOK, downloadtemplates.AdminSubsectionFormView{
		Subsection: *subsection,
		Section:    *section,
		Position:   strconv.Itoa(subsection.Position),
	})
}

func (h *ManageHandler) UpdateSubsection(w http.ResponseWriter, r *http.Request) {
	subsection, section, ok := h.loadSubsectionContext(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderSubsectionForm(w, r, http.StatusBadRequest, downloadtemplates.AdminSubsectionFormView{
			Subsection:   *subsection,
			Section:      *section,
			Position:     strconv.Itoa(subsection.Position),
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	rawPosition := strings.TrimSpace(r.FormValue("position"))
	view := downloadtemplates.AdminSubsectionFormView{
		Subsection: store.DownloadSubsection{ID: subsection.ID, SectionID: subsection.SectionID, Title: title},
		Section:    *section,
		Position:   rawPosition,
	}
	if message := validateDownloadText(title, ""); message != "" {
		view.ErrorMessage = message
		h.renderSubsectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	position, message := parseDownloadPosition(rawPosition, subsection.Position)
	if message != "" {
		view.ErrorMessage = message
		h.renderSubsectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	updated := *subsection
	updated.Title = title
	updated.Position = position
	if err := h.downloadStore.UpdateDownloadSubsection(&updated); err != nil {
		slog.Error("Download-subkop bijwerken mislukt", slog.Uint64("subsection_id", uint64(updated.ID)), slog.Any("err", err))
		view.ErrorMessage = "De subkop kon niet worden opgeslagen."
		h.renderSubsectionForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "subsection_updated", updated.ID, fmt.Sprintf("Download-subkop “%s” aangepast", updated.Title))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) DeleteSubsection(w http.ResponseWriter, r *http.Request) {
	subsection, _, ok := h.loadSubsectionContext(w, r)
	if !ok {
		return
	}
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		http.Error(w, "Error getting downloads", http.StatusInternalServerError)
		return
	}
	var files []string
	for _, item := range *items {
		if item.SubsectionID == subsection.ID {
			files = append(files, item.Filename)
		}
	}
	if err := h.downloadStore.DeleteDownloadSubsection(subsection.ID); err != nil {
		slog.Error("Download-subkop verwijderen mislukt", slog.Uint64("subsection_id", uint64(subsection.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting download subsection", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles(files)
	handlers.RecordActivity(h.activityStore, r, "downloads", "subsection_deleted", subsection.ID, fmt.Sprintf("Download-subkop “%s” verwijderd", subsection.Title))
	http.Redirect(w, r, "/admin/downloads?deleted=1", http.StatusSeeOther)
}

func (h *ManageHandler) cleanupFiles(filenames []string) {
	for _, filename := range filenames {
		if err := h.files.DeleteDownloadFile(filename); err != nil {
			slog.Warn("Downloadbestand opruimen mislukt", slog.String("filename", filename), slog.Any("err", err))
		}
	}
}

func downloadSaveError(err error) (int, string) {
	switch {
	case errors.Is(err, mediafiles.ErrInvalidDownload):
		return http.StatusBadRequest, "Kies een ondersteund document (PDF, Word, Excel, PowerPoint, OpenDocument, RTF, TXT of CSV)."
	case errors.Is(err, mediafiles.ErrDownloadTooLarge):
		return http.StatusBadRequest, "Het bestand is te groot (maximaal 512 MB)."
	case errors.Is(err, fs.ErrPermission):
		return http.StatusInternalServerError, "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT."
	case errors.Is(err, fs.ErrNotExist):
		return http.StatusInternalServerError, "De mediacatalogus is niet gevonden of niet leesbaar. Controleer MEDIA_ROOT en de mediaopslag."
	default:
		slog.Error("Downloadbestand verwerken mislukt", slog.Any("err", err))
		return http.StatusInternalServerError, "Het document kon niet worden verwerkt."
	}
}

func (h *ManageHandler) saveUploadedDocument(src *http.Request) (string, string, int64, int, string) {
	file, header, err := src.FormFile("file")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return "", "", 0, http.StatusBadRequest, "Kies een document om te uploaden."
		}
		return "", "", 0, http.StatusBadRequest, "Het document kon niet worden gelezen."
	}
	defer file.Close()
	if header == nil || strings.TrimSpace(header.Filename) == "" {
		return "", "", 0, http.StatusBadRequest, "Kies een document om te uploaden."
	}
	if header.Size <= 0 {
		return "", "", 0, http.StatusBadRequest, "Het gekozen document is leeg."
	}
	if header.Size > mediafiles.MaxDownloadFileBytes {
		return "", "", 0, http.StatusBadRequest, "Het bestand is te groot (maximaal 512 MB)."
	}
	originalName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(header.Filename), "\\", "/"))
	filename, size, err := h.files.SaveDownloadFile(originalName, file, mediafiles.MaxDownloadFileBytes)
	if err != nil {
		status, message := downloadSaveError(err)
		return "", "", 0, status, message
	}
	return filename, originalName, size, 0, ""
}

func (h *ManageHandler) downloadFormView(section store.DownloadSection, subsection store.DownloadSubsection, item store.DownloadItem, isNew bool, rawTitle, rawDescription, rawPosition, message string) downloadtemplates.AdminDownloadFormView {
	view := downloadtemplates.AdminDownloadFormView{
		IsNew:        isNew,
		Section:      section,
		Subsection:   subsection,
		Download:     item,
		Position:     rawPosition,
		ErrorMessage: message,
	}
	view.Download.Title = rawTitle
	view.Download.Description = rawDescription
	if !isNew {
		view.CurrentDownloadURL = downloadtemplates.DownloadURL(item.ID)
		view.CurrentKindLabel = downloadtemplates.DownloadKindLabel(item.OriginalName)
		view.CurrentSizeLabel = downloadtemplates.FileSizeLabel(item.Size)
		view.CurrentUpdatedLabel = downloadtemplates.DownloadUpdatedLabel(item.UpdatedAt)
	}
	return view
}

func requestUploadError(err error) (int, string) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return http.StatusBadRequest, "De upload is te groot (maximaal 512 MB)."
	}
	return http.StatusBadRequest, "Het uploadformulier kon niet worden gelezen."
}

func (h *ManageHandler) NewDownload(w http.ResponseWriter, r *http.Request) {
	subsection, section, ok := h.loadSubsectionContext(w, r)
	if !ok {
		return
	}
	h.renderDownloadForm(w, r, http.StatusOK, h.downloadFormView(*section, *subsection, store.DownloadItem{}, true, "", "", strconv.Itoa(h.nextDownloadPosition(subsection.ID)), ""))
}

func (h *ManageHandler) CreateDownload(w http.ResponseWriter, r *http.Request) {
	subsection, section, ok := h.loadSubsectionContext(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDownloadRequestBytes)
	parseErr := r.ParseMultipartForm(downloadFormParseMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		status, message := requestUploadError(parseErr)
		h.renderDownloadForm(w, r, status, h.downloadFormView(*section, *subsection, store.DownloadItem{}, true, "", "", "", message))
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	rawPosition := strings.TrimSpace(r.FormValue("position"))
	if message := validateDownloadText(title, description); message != "" {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, *subsection, store.DownloadItem{}, true, title, description, rawPosition, message))
		return
	}
	position, message := parseDownloadPosition(rawPosition, h.nextDownloadPosition(subsection.ID))
	if message != "" {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, *subsection, store.DownloadItem{}, true, title, description, rawPosition, message))
		return
	}
	filename, originalName, size, status, message := h.saveUploadedDocument(r)
	if message != "" {
		h.renderDownloadForm(w, r, status, h.downloadFormView(*section, *subsection, store.DownloadItem{}, true, title, description, rawPosition, message))
		return
	}
	item := &store.DownloadItem{
		SubsectionID: subsection.ID,
		Title:        title,
		Description:  description,
		Filename:     filename,
		OriginalName: originalName,
		Size:         size,
		Position:     position,
	}
	if err := h.downloadStore.CreateDownloadItem(item); err != nil {
		h.cleanupFiles([]string{filename})
		slog.Error("Downloaditem opslaan mislukt", slog.Any("err", err))
		h.renderDownloadForm(w, r, http.StatusInternalServerError, h.downloadFormView(*section, *subsection, store.DownloadItem{}, true, title, description, rawPosition, "Het document kon niet worden opgeslagen."))
		return
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_created", item.ID, fmt.Sprintf("Download “%s” toegevoegd", item.Title))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) loadDownloadContext(w http.ResponseWriter, r *http.Request) (*store.DownloadItem, *store.DownloadSubsection, *store.DownloadSection, bool) {
	id, err := parseDownloadPathID(r, "downloadId")
	if err != nil {
		http.NotFound(w, r)
		return nil, nil, nil, false
	}
	item, err := h.downloadStore.GetDownloadItem(id)
	if err != nil {
		http.Error(w, "Error getting download", http.StatusInternalServerError)
		return nil, nil, nil, false
	}
	if item == nil {
		http.NotFound(w, r)
		return nil, nil, nil, false
	}
	subsection, err := h.downloadStore.GetDownloadSubsection(item.SubsectionID)
	if err != nil {
		http.Error(w, "Error getting download subsection", http.StatusInternalServerError)
		return nil, nil, nil, false
	}
	if subsection == nil {
		http.NotFound(w, r)
		return nil, nil, nil, false
	}
	section, err := h.downloadStore.GetDownloadSection(subsection.SectionID)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return nil, nil, nil, false
	}
	if section == nil {
		http.NotFound(w, r)
		return nil, nil, nil, false
	}
	return item, subsection, section, true
}

func (h *ManageHandler) EditDownload(w http.ResponseWriter, r *http.Request) {
	item, subsection, section, ok := h.loadDownloadContext(w, r)
	if !ok {
		return
	}
	h.renderDownloadForm(w, r, http.StatusOK, h.downloadFormView(*section, *subsection, *item, false, item.Title, item.Description, strconv.Itoa(item.Position), ""))
}

func (h *ManageHandler) UpdateDownload(w http.ResponseWriter, r *http.Request) {
	existing, subsection, section, ok := h.loadDownloadContext(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDownloadRequestBytes)
	parseErr := r.ParseMultipartForm(downloadFormParseMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		status, message := requestUploadError(parseErr)
		h.renderDownloadForm(w, r, status, h.downloadFormView(*section, *subsection, *existing, false, existing.Title, existing.Description, strconv.Itoa(existing.Position), message))
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	rawPosition := strings.TrimSpace(r.FormValue("position"))
	if message := validateDownloadText(title, description); message != "" {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, *subsection, *existing, false, title, description, rawPosition, message))
		return
	}
	position, message := parseDownloadPosition(rawPosition, existing.Position)
	if message != "" {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, *subsection, *existing, false, title, description, rawPosition, message))
		return
	}

	var newFilename, newOriginalName string
	var newSize int64
	replaceFile := false
	file, header, err := r.FormFile("file")
	if err == nil {
		_ = file.Close()
		if header != nil && strings.TrimSpace(header.Filename) != "" {
			replaceFile = true
			filename, originalName, size, status, message := h.saveUploadedDocument(r)
			if message != "" {
				h.renderDownloadForm(w, r, status, h.downloadFormView(*section, *subsection, *existing, false, title, description, rawPosition, message))
				return
			}
			newFilename, newOriginalName, newSize = filename, originalName, size
		}
	} else if !errors.Is(err, http.ErrMissingFile) {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, *subsection, *existing, false, title, description, rawPosition, "Het document kon niet worden gelezen."))
		return
	}

	updated := *existing
	updated.Title = title
	updated.Description = description
	updated.Position = position
	if replaceFile {
		updated.Filename = newFilename
		updated.OriginalName = newOriginalName
		updated.Size = newSize
	}
	if err := h.downloadStore.UpdateDownloadItem(&updated); err != nil {
		if replaceFile {
			h.cleanupFiles([]string{newFilename})
		}
		slog.Error("Downloaditem bijwerken mislukt", slog.Uint64("download_id", uint64(updated.ID)), slog.Any("err", err))
		h.renderDownloadForm(w, r, http.StatusInternalServerError, h.downloadFormView(*section, *subsection, *existing, false, title, description, rawPosition, "Het document kon niet worden opgeslagen."))
		return
	}
	if replaceFile {
		h.cleanupFiles([]string{existing.Filename})
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_updated", updated.ID, fmt.Sprintf("Download “%s” aangepast", updated.Title))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) DeleteDownload(w http.ResponseWriter, r *http.Request) {
	item, _, _, ok := h.loadDownloadContext(w, r)
	if !ok {
		return
	}
	if err := h.downloadStore.DeleteDownloadItem(item.ID); err != nil {
		slog.Error("Downloaditem verwijderen mislukt", slog.Uint64("download_id", uint64(item.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting download", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles([]string{item.Filename})
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_deleted", item.ID, fmt.Sprintf("Download “%s” verwijderd", item.Title))
	http.Redirect(w, r, "/admin/downloads?deleted=1", http.StatusSeeOther)
}
