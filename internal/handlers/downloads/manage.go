package downloads

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/store"
	downloadtemplates "sjb_site/internal/templates/downloads"
)

const (
	maxDownloadTitleLength       = 255
	maxDownloadNameLength        = 255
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

func validateSectionText(title, description string) string {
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

func validateDownloadName(name string) string {
	if len([]rune(name)) > maxDownloadNameLength {
		return "De naam mag maximaal 255 tekens bevatten."
	}
	return ""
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
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		http.Error(w, "Error getting downloads", http.StatusInternalServerError)
		return
	}

	itemsBySection := map[uint][]store.DownloadItem{}
	for _, item := range *items {
		itemsBySection[item.SectionID] = append(itemsBySection[item.SectionID], item)
	}

	sectionViews := make([]downloadtemplates.AdminSectionView, 0, len(*sections))
	for sectionIndex, section := range *sections {
		sectionItems := itemsBySection[section.ID]
		downloadViews := make([]downloadtemplates.AdminDownloadView, 0, len(sectionItems))
		for itemIndex, item := range sectionItems {
			downloadViews = append(downloadViews, downloadtemplates.AdminDownloadView{
				Download:     item,
				DisplayName:  downloadtemplates.DownloadDisplayName(item.Name, item.OriginalName),
				DownloadURL:  downloadtemplates.DownloadURL(item.ID),
				KindLabel:    downloadtemplates.DownloadKindLabel(item.OriginalName),
				SizeLabel:    downloadtemplates.FileSizeLabel(item.Size),
				UpdatedLabel: downloadtemplates.DownloadUpdatedLabel(item.UpdatedAt),
				CanMoveUp:    itemIndex > 0,
				CanMoveDown:  itemIndex < len(sectionItems)-1,
			})
		}
		sectionViews = append(sectionViews, downloadtemplates.AdminSectionView{
			Section:     section,
			Downloads:   downloadViews,
			CanMoveUp:   sectionIndex > 0,
			CanMoveDown: sectionIndex < len(*sections)-1,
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
		return 1
	}
	highest := 0
	for _, section := range *sections {
		if section.Position > highest {
			highest = section.Position
		}
	}
	return highest + 1
}

func (h *ManageHandler) nextDownloadPosition(sectionID uint) int {
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		return 1
	}
	highest := 0
	for _, item := range *items {
		if item.SectionID == sectionID && item.Position > highest {
			highest = item.Position
		}
	}
	return highest + 1
}

func (h *ManageHandler) NewSection(w http.ResponseWriter, r *http.Request) {
	h.renderSectionForm(w, r, http.StatusOK, downloadtemplates.AdminSectionFormView{IsNew: true})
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
	view := downloadtemplates.AdminSectionFormView{
		IsNew:   true,
		Section: store.DownloadSection{Title: title, Description: description},
	}
	if message := validateSectionText(title, description); message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	section := &store.DownloadSection{Title: title, Description: description, Position: h.nextSectionPosition()}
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
	h.renderSectionForm(w, r, http.StatusOK, downloadtemplates.AdminSectionFormView{Section: *section})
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
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	view := downloadtemplates.AdminSectionFormView{
		Section: store.DownloadSection{ID: existing.ID, Title: title, Description: description},
	}
	if message := validateSectionText(title, description); message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	updated := *existing
	updated.Title = title
	updated.Description = description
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
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		http.Error(w, "Error getting downloads", http.StatusInternalServerError)
		return
	}
	var files []string
	for _, item := range *items {
		if item.SectionID == section.ID {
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

func (h *ManageHandler) moveSection(w http.ResponseWriter, r *http.Request, direction int) {
	id, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sections, err := h.downloadStore.ListDownloadSections()
	if err != nil {
		http.Error(w, "Error getting download sections", http.StatusInternalServerError)
		return
	}
	list := *sections
	index := -1
	for i := range list {
		if list[i].ID == id {
			index = i
			break
		}
	}
	if index == -1 {
		http.NotFound(w, r)
		return
	}
	target := index + direction
	if target < 0 || target >= len(list) {
		http.Redirect(w, r, "/admin/downloads", http.StatusSeeOther)
		return
	}
	list[index], list[target] = list[target], list[index]
	for i := range list {
		position := i + 1
		if list[i].Position == position {
			continue
		}
		list[i].Position = position
		if err := h.downloadStore.UpdateDownloadSection(&list[i]); err != nil {
			slog.Error("Volgorde downloadkoppen opslaan mislukt", slog.Uint64("section_id", uint64(list[i].ID)), slog.Any("err", err))
			http.Error(w, "Error reordering download sections", http.StatusInternalServerError)
			return
		}
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "section_reordered", id, "Volgorde van downloadkoppen aangepast")
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) moveDownload(w http.ResponseWriter, r *http.Request, direction int) {
	id, err := parseDownloadPathID(r, "downloadId")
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
	items, err := h.downloadStore.ListDownloadItems()
	if err != nil {
		http.Error(w, "Error getting downloads", http.StatusInternalServerError)
		return
	}
	var sectionItems []store.DownloadItem
	index := -1
	for _, candidate := range *items {
		if candidate.SectionID != item.SectionID {
			continue
		}
		if candidate.ID == item.ID {
			index = len(sectionItems)
		}
		sectionItems = append(sectionItems, candidate)
	}
	if index == -1 {
		http.NotFound(w, r)
		return
	}
	target := index + direction
	if target < 0 || target >= len(sectionItems) {
		http.Redirect(w, r, "/admin/downloads", http.StatusSeeOther)
		return
	}
	sectionItems[index], sectionItems[target] = sectionItems[target], sectionItems[index]
	for i := range sectionItems {
		position := i + 1
		if sectionItems[i].Position == position {
			continue
		}
		sectionItems[i].Position = position
		if err := h.downloadStore.UpdateDownloadItem(&sectionItems[i]); err != nil {
			slog.Error("Volgorde downloaddocumenten opslaan mislukt", slog.Uint64("download_id", uint64(sectionItems[i].ID)), slog.Any("err", err))
			http.Error(w, "Error reordering downloads", http.StatusInternalServerError)
			return
		}
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_reordered", id, "Volgorde van downloads aangepast")
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) MoveSectionUp(w http.ResponseWriter, r *http.Request) {
	h.moveSection(w, r, -1)
}

func (h *ManageHandler) MoveSectionDown(w http.ResponseWriter, r *http.Request) {
	h.moveSection(w, r, 1)
}

func (h *ManageHandler) MoveDownloadUp(w http.ResponseWriter, r *http.Request) {
	h.moveDownload(w, r, -1)
}

func (h *ManageHandler) MoveDownloadDown(w http.ResponseWriter, r *http.Request) {
	h.moveDownload(w, r, 1)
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

func (h *ManageHandler) downloadFormView(section store.DownloadSection, item store.DownloadItem, isNew bool, message string) downloadtemplates.AdminDownloadFormView {
	view := downloadtemplates.AdminDownloadFormView{
		IsNew:        isNew,
		Section:      section,
		Download:     item,
		ErrorMessage: message,
	}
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

func (h *ManageHandler) loadSection(w http.ResponseWriter, r *http.Request) (*store.DownloadSection, bool) {
	sectionID, err := parseDownloadPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	section, err := h.downloadStore.GetDownloadSection(sectionID)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return nil, false
	}
	if section == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return section, true
}

func (h *ManageHandler) NewDownload(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadSection(w, r)
	if !ok {
		return
	}
	h.renderDownloadForm(w, r, http.StatusOK, h.downloadFormView(*section, store.DownloadItem{}, true, ""))
}

func (h *ManageHandler) CreateDownload(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadSection(w, r)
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
		h.renderDownloadForm(w, r, status, h.downloadFormView(*section, store.DownloadItem{}, true, message))
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	viewItem := store.DownloadItem{Name: name}
	if message := validateDownloadName(name); message != "" {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, viewItem, true, message))
		return
	}
	filename, originalName, size, status, message := h.saveUploadedDocument(r)
	if message != "" {
		h.renderDownloadForm(w, r, status, h.downloadFormView(*section, viewItem, true, message))
		return
	}
	item := &store.DownloadItem{
		SectionID:    section.ID,
		Name:         name,
		Filename:     filename,
		OriginalName: originalName,
		Size:         size,
		Position:     h.nextDownloadPosition(section.ID),
	}
	if err := h.downloadStore.CreateDownloadItem(item); err != nil {
		h.cleanupFiles([]string{filename})
		slog.Error("Downloaditem opslaan mislukt", slog.Any("err", err))
		h.renderDownloadForm(w, r, http.StatusInternalServerError, h.downloadFormView(*section, viewItem, true, "Het document kon niet worden opgeslagen."))
		return
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_created", item.ID, fmt.Sprintf("Download “%s” toegevoegd", downloadtemplates.DownloadDisplayName(item.Name, item.OriginalName)))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) loadDownloadContext(w http.ResponseWriter, r *http.Request) (*store.DownloadItem, *store.DownloadSection, bool) {
	id, err := parseDownloadPathID(r, "downloadId")
	if err != nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	item, err := h.downloadStore.GetDownloadItem(id)
	if err != nil {
		http.Error(w, "Error getting download", http.StatusInternalServerError)
		return nil, nil, false
	}
	if item == nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	section, err := h.downloadStore.GetDownloadSection(item.SectionID)
	if err != nil {
		http.Error(w, "Error getting download section", http.StatusInternalServerError)
		return nil, nil, false
	}
	if section == nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	return item, section, true
}

func (h *ManageHandler) EditDownload(w http.ResponseWriter, r *http.Request) {
	item, section, ok := h.loadDownloadContext(w, r)
	if !ok {
		return
	}
	h.renderDownloadForm(w, r, http.StatusOK, h.downloadFormView(*section, *item, false, ""))
}

func (h *ManageHandler) UpdateDownload(w http.ResponseWriter, r *http.Request) {
	existing, section, ok := h.loadDownloadContext(w, r)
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
		h.renderDownloadForm(w, r, status, h.downloadFormView(*section, *existing, false, message))
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	viewItem := *existing
	viewItem.Name = name
	if message := validateDownloadName(name); message != "" {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, viewItem, false, message))
		return
	}

	replaceFile := false
	file, header, err := r.FormFile("file")
	if err == nil {
		if header != nil && strings.TrimSpace(header.Filename) != "" {
			replaceFile = true
		}
		_ = file.Close()
	} else if !errors.Is(err, http.ErrMissingFile) {
		h.renderDownloadForm(w, r, http.StatusBadRequest, h.downloadFormView(*section, viewItem, false, "Het document kon niet worden gelezen."))
		return
	}

	var newFilename, newOriginalName string
	var newSize int64
	if replaceFile {
		filename, originalName, size, status, message := h.saveUploadedDocument(r)
		if message != "" {
			h.renderDownloadForm(w, r, status, h.downloadFormView(*section, viewItem, false, message))
			return
		}
		newFilename, newOriginalName, newSize = filename, originalName, size
	}

	updated := *existing
	updated.Name = name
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
		h.renderDownloadForm(w, r, http.StatusInternalServerError, h.downloadFormView(*section, viewItem, false, "Het document kon niet worden opgeslagen."))
		return
	}
	if replaceFile {
		h.cleanupFiles([]string{existing.Filename})
	}
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_updated", updated.ID, fmt.Sprintf("Download “%s” bijgewerkt", downloadtemplates.DownloadDisplayName(updated.Name, updated.OriginalName)))
	http.Redirect(w, r, "/admin/downloads?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) DeleteDownload(w http.ResponseWriter, r *http.Request) {
	item, _, ok := h.loadDownloadContext(w, r)
	if !ok {
		return
	}
	if err := h.downloadStore.DeleteDownloadItem(item.ID); err != nil {
		slog.Error("Downloaditem verwijderen mislukt", slog.Uint64("download_id", uint64(item.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting download", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles([]string{item.Filename})
	handlers.RecordActivity(h.activityStore, r, "downloads", "download_deleted", item.ID, fmt.Sprintf("Download “%s” verwijderd", downloadtemplates.DownloadDisplayName(item.Name, item.OriginalName)))
	http.Redirect(w, r, "/admin/downloads?deleted=1", http.StatusSeeOther)
}
