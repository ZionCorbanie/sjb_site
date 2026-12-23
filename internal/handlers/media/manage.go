package media

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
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
	maxAlbumNameLength      = 255
	maxMediaDirectoryLength = 512
)

type ManageHandler struct {
	albumStore    store.MediaAlbumStore
	files         *mediafiles.Service
	activityStore store.ActivityStore
	processor     mediafiles.AlbumEnqueuer
}

type ManageHandlerParams struct {
	AlbumStore    store.MediaAlbumStore
	Files         *mediafiles.Service
	ActivityStore store.ActivityStore
	Processor     mediafiles.AlbumEnqueuer
}

func NewManageHandler(params ManageHandlerParams) *ManageHandler {
	return &ManageHandler{
		albumStore:    params.AlbumStore,
		files:         params.Files,
		activityStore: params.ActivityStore,
		processor:     params.Processor,
	}
}

func (h *ManageHandler) enqueue(directory string) {
	if h.processor != nil {
		h.processor.Enqueue(directory)
	}
}

func formPublished(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "on", "true", "yes", "gepubliceerd":
		return true
	default:
		return false
	}
}

func (h *ManageHandler) availableDirectories() ([]string, string) {
	directories, err := h.files.ListDirectories()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
			return []string{}, "De mediacatalogus is niet gevonden of niet leesbaar. Controleer MEDIA_ROOT en de mediaopslag."
		}
		slog.Error("Mediacatalogus lezen mislukt", slog.Any("err", err))
		return []string{}, "De mediacatalogus kon niet worden gelezen."
	}
	return directories, ""
}

func imageNamesFromFiles(files []mediafiles.File) []string {
	names := make([]string, 0, len(files))
	for _, file := range files {
		if file.Kind == mediafiles.FileKindImage {
			names = append(names, file.Name)
		}
	}
	return names
}

func imageNamesFromManifest(manifest *mediafiles.Manifest) []string {
	if manifest == nil {
		return nil
	}
	names := make([]string, 0, len(manifest.Items))
	for _, item := range manifest.Items {
		if item.Kind == mediafiles.FileKindImage {
			names = append(names, item.Filename)
		}
	}
	return names
}

func (h *ManageHandler) imageNames(directory string) ([]string, error) {
	files, err := h.files.ListFiles(directory)
	if err != nil {
		return nil, err
	}
	return imageNamesFromFiles(files), nil
}

func withSelectedThumbnail(options []string, selected string) []string {
	if selected == "" {
		return options
	}
	for _, option := range options {
		if option == selected {
			return options
		}
	}
	result := append([]string(nil), options...)
	return append(result, selected)
}

func appendDirectory(directories []string, directory string) []string {
	if directory == "" {
		return directories
	}
	for _, existing := range directories {
		if existing == directory {
			return directories
		}
	}
	result := append([]string{directory}, directories...)
	return result
}

func (h *ManageHandler) List(w http.ResponseWriter, r *http.Request) {
	albums, err := h.albumStore.ListAlbums()
	if err != nil {
		http.Error(w, "Error getting media albums", http.StatusInternalServerError)
		return
	}

	items := make([]mediatemplates.AdminAlbumItemView, 0, len(*albums))
	for _, album := range *albums {
		manifest, manifestErr := h.files.LoadManifest(album.Directory)
		var files []mediafiles.File
		available := manifestErr == nil
		photos, videos, date := 0, 0, album.Date
		if manifestErr == nil {
			photos, videos = manifest.Counts()
			if latest := manifest.LatestModTime(); !latest.IsZero() {
				date = latest
			}
		} else {
			var listErr error
			files, listErr = h.files.ListFiles(album.Directory)
			available = listErr == nil
			if listErr != nil && !errors.Is(listErr, fs.ErrNotExist) && !errors.Is(listErr, mediafiles.ErrInvalidPath) {
				slog.Warn("Media-album map lezen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", listErr))
			}
			if listErr == nil {
				h.enqueue(album.Directory)
				photos, videos = countMedia(files)
				if latest := latestFileModTime(files); !latest.IsZero() {
					date = latest
				}
			}
		}
		items = append(items, mediatemplates.AdminAlbumItemView{
			Album:              album,
			ThumbnailURL:       albumThumbnailURL(album, manifest, files),
			DirectoryAvailable: available,
			DateLabel:          mediatemplates.DateLabel(date),
			MediaCount:         mediatemplates.MediaCountLabel(photos, videos),
		})
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Media-albums beheren", mediatemplates.AdminAlbums(mediatemplates.AdminAlbumsView{
		Albums:  items,
		Saved:   r.URL.Query().Get("saved") == "1",
		Deleted: r.URL.Query().Get("deleted") == "1",
		IsAdmin: middleware.IsAdmin(r.Context()),
	}))
}

func (h *ManageHandler) New(w http.ResponseWriter, r *http.Request) {
	directories, rootError := h.availableDirectories()
	view := mediatemplates.AdminAlbumFormView{
		IsNew:                true,
		AvailableDirectories: directories,
		RootError:            rootError,
		IsAdmin:              middleware.IsAdmin(r.Context()),
	}

	selected := strings.TrimSpace(r.URL.Query().Get("directory"))
	if selected != "" {
		clean, err := h.files.NormalizeDirectory(selected)
		if err != nil {
			view.ErrorMessage = "Kies een geldige map in de mediacatalogus."
		} else if images, err := h.imageNames(clean); err != nil {
			view.ErrorMessage = "De gekozen map kon niet worden gelezen."
		} else {
			view.Directory = clean
			view.Album.Directory = clean
			view.ThumbnailOptions = images
			view.AvailableDirectories = appendDirectory(view.AvailableDirectories, clean)
		}
	}

	if selected == "" && len(view.AvailableDirectories) > 0 {
		first := view.AvailableDirectories[0]
		if images, err := h.imageNames(first); err == nil {
			view.Directory = first
			view.Album.Directory = first
			view.ThumbnailOptions = images
		}
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Nieuw media-album", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) renderNewError(w http.ResponseWriter, r *http.Request, selectedRaw, name, thumbnail, message string) {
	directories, rootError := h.availableDirectories()
	view := mediatemplates.AdminAlbumFormView{
		IsNew:                true,
		AvailableDirectories: directories,
		ErrorMessage:         message,
		RootError:            rootError,
		IsAdmin:              middleware.IsAdmin(r.Context()),
	}
	view.Album.Name = name
	view.Thumbnail = thumbnail
	view.Album.Published = formPublished(r.FormValue("published"))

	clean, err := h.files.NormalizeDirectory(selectedRaw)
	if err == nil {
		if images, imageErr := h.imageNames(clean); imageErr == nil {
			view.Directory = clean
			view.Album.Directory = clean
			view.ThumbnailOptions = withSelectedThumbnail(images, thumbnail)
			view.AvailableDirectories = appendDirectory(view.AvailableDirectories, clean)
		}
	}

	handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Nieuw media-album", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) Create(w http.ResponseWriter, r *http.Request) {
	rawDirectory := strings.TrimSpace(r.FormValue("directory"))
	nameInput := strings.TrimSpace(r.FormValue("name"))
	thumbnailInput := strings.TrimSpace(r.FormValue("thumbnail"))

	directory, err := h.files.NormalizeDirectory(rawDirectory)
	if err != nil {
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "Kies een geldige map in de mediacatalogus.")
		return
	}
	if len([]rune(directory)) > maxMediaDirectoryLength {
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "Het mappad mag maximaal 512 tekens bevatten.")
		return
	}
	if _, err := h.files.ListFiles(directory); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidPath) {
			h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "De gekozen map bestaat niet of is niet leesbaar.")
			return
		}
		slog.Warn("Media-map controleren mislukt", slog.Any("err", err))
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "De gekozen map kon niet worden gelezen.")
		return
	}

	existing, err := h.albumStore.GetAlbumByDirectory(directory)
	if err != nil {
		http.Error(w, "Error checking media album", http.StatusInternalServerError)
		return
	}
	if existing != nil {
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "Voor deze map bestaat al een media-album.")
		return
	}

	name := nameInput
	if name == "" {
		name = path.Base(directory)
	}
	if len([]rune(name)) > maxAlbumNameLength {
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "De albumnaam mag maximaal 255 tekens bevatten.")
		return
	}

	thumbnail := thumbnailInput
	if thumbnail == "" {
		thumbnail, err = h.files.PickRandomThumbnail(directory)
		if err != nil {
			slog.Error("Willekeurige thumbnail kiezen mislukt", slog.Any("err", err))
			h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "De thumbnail kon niet worden gekozen.")
			return
		}
	} else if err := h.files.ValidateThumbnail(directory, thumbnail); err != nil {
		if errors.Is(err, mediafiles.ErrInvalidThumbnail) {
			h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "Kies een geldige foto uit de gekozen map als thumbnail.")
			return
		}
		slog.Warn("Thumbnail controleren mislukt", slog.Any("err", err))
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "De thumbnail kon niet worden gecontroleerd.")
		return
	}

	date, err := h.files.DirectoryDate(directory)
	if err != nil {
		date = time.Now()
	}
	album := &store.MediaAlbum{
		Name:      name,
		Directory: directory,
		Thumbnail: thumbnail,
		Date:      date,
		Published: formPublished(r.FormValue("published")),
	}
	if err := h.albumStore.CreateAlbum(album); err != nil {
		slog.Error("Media-album opslaan mislukt", slog.Any("err", err))
		h.renderNewError(w, r, rawDirectory, nameInput, thumbnailInput, "Het album kon niet worden opgeslagen. Bestaat dit album al?")
		return
	}
	h.enqueue(album.Directory)

	handlers.RecordActivity(h.activityStore, r, "media", "created", album.ID, fmt.Sprintf("Media-album “%s” aangemaakt", album.Name))
	http.Redirect(w, r, "/media/beheer?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) renderNotFound(w http.ResponseWriter, r *http.Request) {
	handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
}

func (h *ManageHandler) Edit(w http.ResponseWriter, r *http.Request) {
	albumID, err := parseAlbumID(r)
	if err != nil {
		h.renderNotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil {
		h.renderNotFound(w, r)
		return
	}

	view := mediatemplates.AdminAlbumFormView{
		IsNew:     false,
		Album:     *album,
		Directory: album.Directory,
		Thumbnail: album.Thumbnail,
		Saved:     r.URL.Query().Get("saved") == "1",
		IsAdmin:   middleware.IsAdmin(r.Context()),
	}
	manifest, manifestErr := h.files.LoadManifest(album.Directory)
	if manifestErr == nil {
		view.ThumbnailOptions = withSelectedThumbnail(imageNamesFromManifest(manifest), album.Thumbnail)
		view.ThumbnailURL = albumThumbnailURL(*album, manifest, nil)
	} else {
		files, listErr := h.files.ListFiles(album.Directory)
		if listErr != nil {
			if !errors.Is(listErr, fs.ErrNotExist) && !errors.Is(listErr, mediafiles.ErrInvalidPath) {
				slog.Warn("Media-album map lezen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", listErr))
			}
			view.RootError = "De map van dit album is momenteel niet beschikbaar."
		} else {
			h.enqueue(album.Directory)
			view.ThumbnailOptions = withSelectedThumbnail(imageNamesFromFiles(files), album.Thumbnail)
			view.ThumbnailURL = albumThumbnailURL(*album, nil, files)
		}
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Media-album bewerken", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) renderEditError(w http.ResponseWriter, r *http.Request, album store.MediaAlbum, name, thumbnail, message string) {
	view := mediatemplates.AdminAlbumFormView{
		IsNew:        false,
		Album:        album,
		Directory:    album.Directory,
		Thumbnail:    thumbnail,
		ErrorMessage: message,
		IsAdmin:      middleware.IsAdmin(r.Context()),
	}
	view.Album.Name = name
	view.Album.Published = formPublished(r.FormValue("published"))
	if manifest, err := h.files.LoadManifest(album.Directory); err == nil {
		view.ThumbnailOptions = withSelectedThumbnail(imageNamesFromManifest(manifest), thumbnail)
		view.ThumbnailURL = albumThumbnailURL(album, manifest, nil)
	} else if files, err := h.files.ListFiles(album.Directory); err == nil {
		view.ThumbnailOptions = withSelectedThumbnail(imageNamesFromFiles(files), thumbnail)
		view.ThumbnailURL = albumThumbnailURL(album, nil, files)
	}
	handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Media-album bewerken", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) Update(w http.ResponseWriter, r *http.Request) {
	albumID, err := parseAlbumID(r)
	if err != nil {
		h.renderNotFound(w, r)
		return
	}
	existing, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if existing == nil {
		h.renderNotFound(w, r)
		return
	}

	nameInput := strings.TrimSpace(r.FormValue("name"))
	thumbnailInput := strings.TrimSpace(r.FormValue("thumbnail"))
	directory := existing.Directory

	if _, err := h.files.ListFiles(directory); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidPath) {
			h.renderEditError(w, r, *existing, nameInput, thumbnailInput, "De map van dit album is niet beschikbaar.")
			return
		}
		slog.Warn("Media-map controleren mislukt", slog.Any("err", err))
		h.renderEditError(w, r, *existing, nameInput, thumbnailInput, "De map van dit album kon niet worden gelezen.")
		return
	}

	name := nameInput
	if name == "" {
		name = path.Base(directory)
	}
	if len([]rune(name)) > maxAlbumNameLength {
		h.renderEditError(w, r, *existing, nameInput, thumbnailInput, "De albumnaam mag maximaal 255 tekens bevatten.")
		return
	}

	thumbnail := thumbnailInput
	if thumbnail == "" {
		thumbnail, err = h.files.PickRandomThumbnail(directory)
		if err != nil {
			slog.Error("Willekeurige thumbnail kiezen mislukt", slog.Any("err", err))
			h.renderEditError(w, r, *existing, nameInput, thumbnailInput, "De thumbnail kon niet worden gekozen.")
			return
		}
	} else if err := h.files.ValidateThumbnail(directory, thumbnail); err != nil {
		if errors.Is(err, mediafiles.ErrInvalidThumbnail) {
			h.renderEditError(w, r, *existing, nameInput, thumbnailInput, "Kies een geldige foto uit de gekozen map als thumbnail.")
			return
		}
		slog.Warn("Thumbnail controleren mislukt", slog.Any("err", err))
		h.renderEditError(w, r, *existing, nameInput, thumbnailInput, "De thumbnail kon niet worden gecontroleerd.")
		return
	}

	date := existing.Date
	if directoryDate, err := h.files.DirectoryDate(directory); err == nil {
		date = directoryDate
	}
	updated := *existing
	updated.Name = name
	updated.Thumbnail = thumbnail
	updated.Date = date
	updated.Published = formPublished(r.FormValue("published"))
	if err := h.albumStore.UpdateAlbum(&updated); err != nil {
		http.Error(w, "Error saving media album", http.StatusInternalServerError)
		return
	}
	h.enqueue(updated.Directory)

	handlers.RecordActivity(h.activityStore, r, "media", "updated", updated.ID, fmt.Sprintf("Media-album “%s” aangepast", updated.Name))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?saved=1", updated.ID), http.StatusSeeOther)
}

func (h *ManageHandler) TogglePublication(w http.ResponseWriter, r *http.Request) {
	albumID, err := parseAlbumID(r)
	if err != nil {
		h.renderNotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil {
		h.renderNotFound(w, r)
		return
	}
	album.Published = formPublished(r.FormValue("published"))
	if err := h.albumStore.UpdateAlbum(album); err != nil {
		http.Error(w, "Error saving media album", http.StatusInternalServerError)
		return
	}
	h.enqueue(album.Directory)
	action := "published"
	summary := fmt.Sprintf("Media-album “%s” gepubliceerd", album.Name)
	if !album.Published {
		action = "unpublished"
		summary = fmt.Sprintf("Media-album “%s” op concept gezet", album.Name)
	}
	handlers.RecordActivity(h.activityStore, r, "media", action, album.ID, summary)
	if r.FormValue("return") == "edit" {
		http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?saved=1", album.ID), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/media/beheer?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) Delete(w http.ResponseWriter, r *http.Request) {
	albumID, err := parseAlbumID(r)
	if err != nil {
		h.renderNotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil {
		h.renderNotFound(w, r)
		return
	}
	if err := h.albumStore.DeleteAlbum(album.ID); err != nil {
		http.Error(w, "Error deleting media album", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "media", "deleted", album.ID, fmt.Sprintf("Media-album “%s” verwijderd", album.Name))
	http.Redirect(w, r, "/media/beheer?deleted=1", http.StatusSeeOther)
}

func zipAlbumDirectoryName(filename string) string {
	base := path.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
	ext := path.Ext(base)
	if strings.EqualFold(ext, ".zip") {
		base = strings.TrimSuffix(base, ext)
	}
	base = strings.TrimSpace(base)
	if base == "." || base == "/" {
		return ""
	}
	return base
}

func (h *ManageHandler) renderUploadForm(w http.ResponseWriter, r *http.Request, status int, directory, name, message string) {
	_, rootError := h.availableDirectories()
	view := mediatemplates.AdminAlbumUploadView{
		Directory:    directory,
		Name:         name,
		Published:    formPublished(r.FormValue("published")),
		ErrorMessage: message,
		RootError:    rootError,
		IsAdmin:      middleware.IsAdmin(r.Context()),
	}
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, "Sint Jansbrug - Media-album uploaden", mediatemplates.AdminAlbumUpload(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, "Sint Jansbrug - Media-album uploaden", mediatemplates.AdminAlbumUpload(view))
}

func uploadErrorMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, mediafiles.ErrInvalidPath):
		return "Kies een geldige naam voor de nieuwe map.", true
	case errors.Is(err, mediafiles.ErrDirectoryExists):
		return "De map bestaat al. Kies een nieuwe mapnaam.", true
	case errors.Is(err, mediafiles.ErrInvalidArchive):
		return "Het gekozen bestand is geen geldig zip-bestand.", true
	case errors.Is(err, mediafiles.ErrUnsafeArchive):
		return "De zip bevat onveilige bestandsnamen, dubbele bestanden of symlinks en is niet uitgepakt.", true
	case errors.Is(err, mediafiles.ErrArchiveTooLarge):
		return "De zip is te groot om uit te pakken.", true
	case errors.Is(err, mediafiles.ErrArchiveNoMedia):
		return "De zip bevat geen ondersteunde foto's of video's.", true
	case errors.Is(err, fs.ErrPermission):
		return "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT.", false
	case errors.Is(err, fs.ErrNotExist):
		return "De mediacatalogus is niet gevonden of niet leesbaar. Controleer MEDIA_ROOT en de mediaopslag.", false
	default:
		slog.Error("Media-album uploaden mislukt", slog.Any("err", err))
		return "Het album kon niet worden geüpload.", false
	}
}

func (h *ManageHandler) UploadForm(w http.ResponseWriter, r *http.Request) {
	h.renderUploadForm(w, r, http.StatusOK, "", "", "")
}

func (h *ManageHandler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, mediafiles.MaxZipUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			h.renderUploadForm(w, r, http.StatusBadRequest, "", "", "Het zip-bestand is te groot (maximaal 2 GB).")
			return
		}
		h.renderUploadForm(w, r, http.StatusBadRequest, "", "", "Het uploadformulier kon niet worden gelezen.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	directoryInput := strings.TrimSpace(r.FormValue("directory"))
	nameInput := strings.TrimSpace(r.FormValue("name"))

	file, header, err := r.FormFile("archive")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Kies een zip-bestand om te uploaden.")
			return
		}
		h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Het zip-bestand kon niet worden gelezen.")
		return
	}
	defer file.Close()

	if header.Size > mediafiles.MaxZipUploadBytes {
		h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Het zip-bestand is te groot (maximaal 2 GB).")
		return
	}
	uploadName := strings.ReplaceAll(strings.TrimSpace(header.Filename), "\\", "/")
	if !strings.EqualFold(path.Ext(uploadName), ".zip") {
		h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Upload een zip-bestand (.zip).")
		return
	}
	if directoryInput == "" {
		directoryInput = zipAlbumDirectoryName(uploadName)
	}
	if directoryInput == "" {
		h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Vul een mapnaam in.")
		return
	}

	directory, err := h.files.NormalizeDirectory(directoryInput)
	if err != nil {
		h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Kies een geldige naam voor de nieuwe map.")
		return
	}
	if len([]rune(directory)) > maxMediaDirectoryLength {
		h.renderUploadForm(w, r, http.StatusBadRequest, directoryInput, nameInput, "Het mappad mag maximaal 512 tekens bevatten.")
		return
	}
	if _, err := h.files.ValidateNewDirectory(directory); err != nil {
		message, userError := uploadErrorMessage(err)
		status := http.StatusInternalServerError
		if userError {
			status = http.StatusBadRequest
		}
		h.renderUploadForm(w, r, status, directory, nameInput, message)
		return
	}
	existing, err := h.albumStore.GetAlbumByDirectory(directory)
	if err != nil {
		http.Error(w, "Error checking media album", http.StatusInternalServerError)
		return
	}
	if existing != nil {
		h.renderUploadForm(w, r, http.StatusBadRequest, directory, nameInput, "Voor deze map bestaat al een media-album.")
		return
	}

	name := nameInput
	if name == "" {
		name = path.Base(directory)
	}
	if len([]rune(name)) > maxAlbumNameLength {
		h.renderUploadForm(w, r, http.StatusBadRequest, directory, nameInput, "De albumnaam mag maximaal 255 tekens bevatten.")
		return
	}

	extractedDirectory, mediaCount, err := h.files.ExtractZipAlbum(directory, file, header.Size)
	if err != nil {
		message, userError := uploadErrorMessage(err)
		status := http.StatusInternalServerError
		if userError {
			status = http.StatusBadRequest
		}
		h.renderUploadForm(w, r, status, directory, nameInput, message)
		return
	}
	directory = extractedDirectory

	thumbnail, err := h.files.PickRandomThumbnail(directory)
	if err != nil {
		slog.Warn("Willekeurige thumbnail kiezen na upload mislukt", slog.Any("err", err))
		thumbnail = ""
	}
	date, err := h.files.DirectoryDate(directory)
	if err != nil {
		date = time.Now()
	}
	album := &store.MediaAlbum{
		Name:      name,
		Directory: directory,
		Thumbnail: thumbnail,
		Date:      date,
		Published: formPublished(r.FormValue("published")),
	}
	if err := h.albumStore.CreateAlbum(album); err != nil {
		slog.Error("Media-album opslaan na upload mislukt", slog.Any("err", err))
		h.renderUploadForm(w, r, http.StatusInternalServerError, directory, nameInput,
			"Het album kon niet worden opgeslagen. De uitgepakte bestanden staan wel in de map.")
		return
	}
	h.enqueue(album.Directory)

	handlers.RecordActivity(h.activityStore, r, "media", "uploaded", album.ID,
		fmt.Sprintf("Media-album “%s” geüpload (%d mediabestanden)", album.Name, mediaCount))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?saved=1", album.ID), http.StatusSeeOther)
}
