package media

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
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
	maxAlbumFileUploads     = 100
)

type ManageHandler struct {
	albumStore    store.MediaAlbumStore
	reactionStore store.MediaReactionStore
	files         *mediafiles.Service
	activityStore store.ActivityStore
	processor     mediafiles.AlbumEnqueuer
}

type ManageHandlerParams struct {
	AlbumStore    store.MediaAlbumStore
	ReactionStore store.MediaReactionStore
	Files         *mediafiles.Service
	ActivityStore store.ActivityStore
	Processor     mediafiles.AlbumEnqueuer
}

func NewManageHandler(params ManageHandlerParams) *ManageHandler {
	return &ManageHandler{
		albumStore:    params.AlbumStore,
		reactionStore: params.ReactionStore,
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

func fileSizeLabel(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for index, unit := range units {
		value /= 1024
		if value < 1024 || index == len(units)-1 {
			if value >= 10 {
				return fmt.Sprintf("%.0f %s", value, unit)
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", size)
}

func mediaKindLabel(kind string) string {
	if kind == mediafiles.FileKindVideo {
		return "Video"
	}
	return "Foto"
}

func moveThumbnailFirst(views []mediatemplates.AdminAlbumFileView) []mediatemplates.AdminAlbumFileView {
	for index, view := range views {
		if !view.IsThumbnail {
			continue
		}
		if index == 0 {
			return views
		}
		selected := views[index]
		copy(views[1:index+1], views[0:index])
		views[0] = selected
		break
	}
	return views
}

func (h *ManageHandler) adminFileViews(album store.MediaAlbum, manifest *mediafiles.Manifest, files []mediafiles.File) []mediatemplates.AdminAlbumFileView {
	if manifest != nil {
		views := make([]mediatemplates.AdminAlbumFileView, 0, len(manifest.Items))
		for _, item := range manifest.Items {
			thumbnailURL := ""
			if item.Thumbnail != "" {
				thumbnailURL = mediaThumbnailURL(album.ID, item.Thumbnail)
			}
			views = append(views, mediatemplates.AdminAlbumFileView{
				Name:         item.Filename,
				KindLabel:    mediaKindLabel(item.Kind),
				SizeLabel:    fileSizeLabel(item.Size),
				ThumbnailURL: thumbnailURL,
				ViewerURL:    mediaViewerURL(album.ID, item.Filename),
				IsThumbnail:  item.Filename == album.Thumbnail,
				IsVideo:      item.Kind == mediafiles.FileKindVideo,
			})
		}
		return moveThumbnailFirst(views)
	}
	views := make([]mediatemplates.AdminAlbumFileView, 0, len(files))
	for _, file := range files {
		views = append(views, mediatemplates.AdminAlbumFileView{
			Name:        file.Name,
			KindLabel:   mediaKindLabel(file.Kind),
			SizeLabel:   fileSizeLabel(file.Size),
			ViewerURL:   mediaViewerURL(album.ID, file.Name),
			IsThumbnail: file.Name == album.Thumbnail,
			IsVideo:     file.Kind == mediafiles.FileKindVideo,
		})
	}
	return moveThumbnailFirst(views)
}

func (h *ManageHandler) buildEditView(r *http.Request, album store.MediaAlbum, thumbnail string) mediatemplates.AdminAlbumFormView {
	view := mediatemplates.AdminAlbumFormView{
		IsNew:     false,
		Album:     album,
		Directory: album.Directory,
		Thumbnail: thumbnail,
		IsAdmin:   middleware.IsAdmin(r.Context()),
	}
	manifest, manifestErr := h.files.LoadManifest(album.Directory)
	if manifestErr == nil {
		view.ThumbnailOptions = withSelectedThumbnail(imageNamesFromManifest(manifest), thumbnail)
		view.ThumbnailURL = albumThumbnailURL(album, manifest, nil)
		view.Files = h.adminFileViews(album, manifest, nil)
		return view
	}
	files, listErr := h.files.ListFiles(album.Directory)
	if listErr != nil {
		if !errors.Is(listErr, fs.ErrNotExist) && !errors.Is(listErr, mediafiles.ErrInvalidPath) {
			slog.Warn("Media-album map lezen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", listErr))
		}
		view.RootError = "De map van dit album is momenteel niet beschikbaar."
		return view
	}
	h.enqueue(album.Directory)
	view.ThumbnailOptions = withSelectedThumbnail(imageNamesFromFiles(files), thumbnail)
	view.ThumbnailURL = albumThumbnailURL(album, nil, files)
	view.Files = h.adminFileViews(album, nil, files)
	return view
}

func (h *ManageHandler) refreshAlbumFileMetadata(album *store.MediaAlbum) {
	if album.Thumbnail == "" {
		if thumbnail, err := h.files.PickRandomThumbnail(album.Directory); err == nil {
			album.Thumbnail = thumbnail
		} else {
			slog.Warn("Willekeurige thumbnail kiezen na bestandswijziging mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
		}
	}
	if date, err := h.files.DirectoryDate(album.Directory); err == nil {
		album.Date = date
	}
	if err := h.albumStore.UpdateAlbum(album); err != nil {
		slog.Error("Media-album bijwerken na bestandswijziging mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
	}
}

func fileUploadErrorMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, mediafiles.ErrInvalidFile):
		return "Kies alleen ondersteunde foto's of video's zonder mappad.", true
	case errors.Is(err, mediafiles.ErrFileExists):
		return "Er bestaat al een bestand met deze naam in het album.", true
	case errors.Is(err, mediafiles.ErrFileTooLarge):
		return "Het bestand is te groot (maximaal 2 GB per upload).", true
	case errors.Is(err, fs.ErrPermission):
		return "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT.", false
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, mediafiles.ErrInvalidPath):
		return "De map van dit album is niet beschikbaar.", true
	default:
		slog.Error("Mediabestand verwerken mislukt", slog.Any("err", err))
		return "Het mediabestand kon niet worden verwerkt.", false
	}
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
	albumID, err := handlers.ParsePathID(r, "albumId")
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

	view := h.buildEditView(r, *album, album.Thumbnail)
	view.Saved = r.URL.Query().Get("saved") == "1"
	view.FileDeleted = r.URL.Query().Get("file_deleted") == "1"
	view.FileRenamed = r.URL.Query().Get("renamed") == "1"
	view.ThumbnailUpdated = r.URL.Query().Get("thumbnail") == "1"
	if uploadedRaw := r.URL.Query().Get("uploaded"); uploadedRaw != "" {
		if uploaded, err := strconv.Atoi(uploadedRaw); err == nil && uploaded > 0 {
			view.Uploaded = uploaded
		}
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Media-album bewerken", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) renderEditError(w http.ResponseWriter, r *http.Request, album store.MediaAlbum, name, thumbnail, message string) {
	view := h.buildEditView(r, album, thumbnail)
	view.Album.Name = name
	view.Album.Published = formPublished(r.FormValue("published"))
	view.ErrorMessage = message
	handlers.RenderStatusCardPage(w, r, http.StatusBadRequest, "Sint Jansbrug - Media-album bewerken", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) renderEditMessage(w http.ResponseWriter, r *http.Request, album store.MediaAlbum, status int, message string) {
	view := h.buildEditView(r, album, album.Thumbnail)
	view.ErrorMessage = message
	handlers.RenderStatusCardPage(w, r, status, "Sint Jansbrug - Media-album bewerken", mediatemplates.AdminAlbumForm(view))
}

func (h *ManageHandler) Update(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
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

	handlers.RecordActivity(h.activityStore, r, "media", "updated", updated.ID, fmt.Sprintf("Media-album “%s” aangepast", updated.Name))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?saved=1", updated.ID), http.StatusSeeOther)
}

func (h *ManageHandler) TogglePublication(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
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
	albumID, err := handlers.ParsePathID(r, "albumId")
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
	if h.reactionStore != nil {
		if err := h.reactionStore.DeleteReactionsForAlbum(album.ID); err != nil {
			slog.Warn("Media-reacties opruimen na verwijderen album mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
		}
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

// UploadFiles adds one or more extra photos/videos to an existing album
// directory without overwriting existing files.
func (h *ManageHandler) UploadFiles(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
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
	if _, err := h.files.ListFiles(album.Directory); err != nil {
		msg, userError := fileUploadErrorMessage(err)
		status := http.StatusInternalServerError
		if userError {
			status = http.StatusBadRequest
		}
		h.renderEditMessage(w, r, *album, status, msg)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, mediafiles.MaxFileUploadBytes)
	parseErr := r.ParseMultipartForm(32 << 20)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(parseErr, &maxErr) {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest, "De upload is te groot (maximaal 2 GB per keer).")
			return
		}
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Het uploadformulier kon niet worden gelezen.")
		return
	}

	if r.MultipartForm == nil {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Het uploadformulier kon niet worden gelezen.")
		return
	}
	headers := r.MultipartForm.File["files"]
	if len(headers) == 0 {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies minimaal één bestand om te uploaden.")
		return
	}
	if len(headers) > maxAlbumFileUploads {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, fmt.Sprintf("Upload maximaal %d bestanden per keer.", maxAlbumFileUploads))
		return
	}

	names := make([]string, 0, len(headers))
	seen := make(map[string]bool, len(headers))
	for _, header := range headers {
		name, err := mediafiles.UploadFilename(header.Filename)
		if err != nil {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q is geen geldige ondersteunde foto of video.", header.Filename))
			return
		}
		if seen[name] {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q komt meerdere keren voor in deze upload.", name))
			return
		}
		if header.Size > mediafiles.MaxFileUploadBytes {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q is te groot (maximaal 2 GB per bestand).", name))
			return
		}
		if header.Size <= 0 {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q is leeg.", name))
			return
		}
		exists, err := h.files.FileExists(album.Directory, name)
		if err != nil {
			msg, userError := fileUploadErrorMessage(err)
			status := http.StatusInternalServerError
			if userError {
				status = http.StatusBadRequest
			}
			h.renderEditMessage(w, r, *album, status, msg)
			return
		}
		if exists {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q bestaat al in dit album.", name))
			return
		}
		seen[name] = true
		names = append(names, name)
	}

	written := make([]string, 0, len(headers))
	cleanup := func() {
		for _, name := range written {
			if _, removeErr := h.files.DeleteMediaFile(album.Directory, name); removeErr != nil {
				slog.Warn("Mediabestand na mislukte upload opruimen mislukt", slog.String("filename", name), slog.Any("err", removeErr))
			}
		}
	}

	for index, header := range headers {
		src, err := header.Open()
		if err != nil {
			cleanup()
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q kon niet worden geopend.", names[index]))
			return
		}
		_, saveErr := h.files.SaveUploadedFile(album.Directory, names[index], src, header.Size)
		_ = src.Close()
		if saveErr != nil {
			cleanup()
			msg, userError := fileUploadErrorMessage(saveErr)
			status := http.StatusInternalServerError
			if userError {
				status = http.StatusBadRequest
				if errors.Is(saveErr, mediafiles.ErrFileExists) {
					msg = fmt.Sprintf("Bestand %q bestaat al in dit album.", names[index])
				}
			}
			h.renderEditMessage(w, r, *album, status, msg)
			return
		}
		written = append(written, names[index])
	}

	h.refreshAlbumFileMetadata(album)
	if err := h.files.AddManifestFiles(album.Directory, written); err != nil {
		slog.Warn("Manifest bijwerken na upload mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
	}
	h.enqueue(album.Directory)

	word := "bestand"
	if len(written) != 1 {
		word = "bestanden"
	}
	handlers.RecordActivity(h.activityStore, r, "media", "files_uploaded", album.ID,
		fmt.Sprintf("%d %s toegevoegd aan Media-album “%s”", len(written), word, album.Name))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?uploaded=%d", album.ID, len(written)), http.StatusSeeOther)
}

// DeleteFile removes one media file from an album directory and updates the
// album cover/date if needed.
func (h *ManageHandler) DeleteFile(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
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

	clean, err := h.files.DeleteMediaFile(album.Directory, r.FormValue("filename"))
	if err != nil {
		switch {
		case errors.Is(err, mediafiles.ErrInvalidFile):
			h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een geldig mediabestand uit dit album.")
		case errors.Is(err, fs.ErrNotExist):
			h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Het gekozen bestand bestaat niet (meer) in dit album.")
		case errors.Is(err, fs.ErrPermission), errors.Is(err, mediafiles.ErrInvalidPath):
			h.renderEditMessage(w, r, *album, http.StatusInternalServerError, "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT.")
		default:
			slog.Error("Mediabestand verwijderen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
			h.renderEditMessage(w, r, *album, http.StatusInternalServerError, "Het mediabestand kon niet worden verwijderd.")
		}
		return
	}

	if album.Thumbnail == clean || (album.Thumbnail != "" && h.files.ValidateThumbnail(album.Directory, album.Thumbnail) != nil) {
		album.Thumbnail = ""
	}
	h.refreshAlbumFileMetadata(album)
	if err := h.files.RemoveManifestFiles(album.Directory, []string{clean}); err != nil {
		slog.Warn("Manifest bijwerken na verwijderen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
		h.enqueue(album.Directory)
	}
	if h.reactionStore != nil {
		if err := h.reactionStore.DeleteReactionsForFile(album.ID, clean); err != nil {
			slog.Warn("Media-reacties opruimen na verwijderen bestand mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
		}
	}

	handlers.RecordActivity(h.activityStore, r, "media", "file_deleted", album.ID,
		fmt.Sprintf("Bestand “%s” verwijderd uit Media-album “%s”", clean, album.Name))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?file_deleted=1", album.ID), http.StatusSeeOther)
}

// SetThumbnail selects an existing photo in the album as its thumbnail.
func (h *ManageHandler) SetThumbnail(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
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
	clean, err := mediafiles.NormalizeMediaFilename(r.FormValue("filename"))
	if err != nil {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een geldige foto uit dit album als thumbnail.")
		return
	}
	if err := h.files.ValidateThumbnail(album.Directory, clean); err != nil {
		if errors.Is(err, mediafiles.ErrInvalidThumbnail) {
			h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een geldige foto uit dit album als thumbnail.")
			return
		}
		slog.Warn("Thumbnail controleren mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
		h.renderEditMessage(w, r, *album, http.StatusInternalServerError, "De thumbnail kon niet worden ingesteld.")
		return
	}
	if album.Thumbnail == clean {
		http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?thumbnail=1", album.ID), http.StatusSeeOther)
		return
	}
	album.Thumbnail = clean
	if err := h.albumStore.UpdateAlbum(album); err != nil {
		http.Error(w, "Error saving media album", http.StatusInternalServerError)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "media", "thumbnail_updated", album.ID,
		fmt.Sprintf("Thumbnail van Media-album “%s” ingesteld op “%s”", album.Name, clean))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?thumbnail=1", album.ID), http.StatusSeeOther)
}

// RenameFile renames a media file inside the album directory.
func (h *ManageHandler) RenameFile(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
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
	oldClean, err := mediafiles.NormalizeMediaFilename(strings.TrimSpace(r.FormValue("filename")))
	if err != nil {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een geldig mediabestand uit dit album.")
		return
	}
	newInput := strings.TrimSpace(r.FormValue("new_name"))
	if newInput == "" {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Vul een nieuwe bestandsnaam in.")
		return
	}
	newName, err := mediafiles.UploadFilename(newInput)
	if err != nil {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een geldige nieuwe bestandsnaam zonder mappad.")
		return
	}
	oldExt := path.Ext(oldClean)
	if !strings.EqualFold(path.Ext(newName), oldExt) {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest,
			fmt.Sprintf("Behoud dezelfde bestandsextensie (%s).", oldExt))
		return
	}
	if newName == path.Base(oldClean) {
		h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een andere bestandsnaam.")
		return
	}

	newClean, err := h.files.RenameMediaFile(album.Directory, oldClean, newName)
	if err != nil {
		switch {
		case errors.Is(err, mediafiles.ErrFileExists):
			h.renderEditMessage(w, r, *album, http.StatusBadRequest,
				fmt.Sprintf("Bestand %q bestaat al in dit album.", newName))
		case errors.Is(err, mediafiles.ErrInvalidFile):
			h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Kies een geldige nieuwe bestandsnaam zonder mappad.")
		case errors.Is(err, fs.ErrNotExist):
			h.renderEditMessage(w, r, *album, http.StatusBadRequest, "Het gekozen bestand bestaat niet (meer) in dit album.")
		case errors.Is(err, fs.ErrPermission), errors.Is(err, mediafiles.ErrInvalidPath):
			h.renderEditMessage(w, r, *album, http.StatusInternalServerError, "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT.")
		default:
			slog.Error("Mediabestand hernoemen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
			h.renderEditMessage(w, r, *album, http.StatusInternalServerError, "Het mediabestand kon niet worden hernoemd.")
		}
		return
	}
	if album.Thumbnail == oldClean {
		album.Thumbnail = newClean
	}
	h.refreshAlbumFileMetadata(album)
	needsProcessing, indexErr := h.files.RenameManifestEntry(album.Directory, oldClean, newClean)
	if indexErr != nil {
		slog.Warn("Manifest bijwerken na hernoemen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", indexErr))
		needsProcessing = true
	}
	if needsProcessing {
		h.enqueue(album.Directory)
	}
	if h.reactionStore != nil {
		if err := h.reactionStore.RenameReactionsForFile(album.ID, oldClean, newClean); err != nil {
			slog.Warn("Media-reacties bijwerken na hernoemen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
		}
	}

	handlers.RecordActivity(h.activityStore, r, "media", "file_renamed", album.ID,
		fmt.Sprintf("Bestand “%s” hernoemd naar “%s” in Media-album “%s”", oldClean, newClean, album.Name))
	http.Redirect(w, r, fmt.Sprintf("/media/beheer/%d?renamed=1", album.ID), http.StatusSeeOther)
}
