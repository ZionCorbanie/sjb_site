package media

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	mediatemplates "sjb_site/internal/templates/media"

	"github.com/go-chi/chi/v5"
)

const defaultMediaBanner = "/static/img/soosieteit.jpg"

type Handler struct {
	albumStore store.MediaAlbumStore
	files      *mediafiles.Service
}

type HandlerParams struct {
	AlbumStore store.MediaAlbumStore
	Files      *mediafiles.Service
}

func NewHandler(params HandlerParams) *Handler {
	return &Handler{
		albumStore: params.AlbumStore,
		files:      params.Files,
	}
}

func parseAlbumID(r *http.Request) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, "albumId"), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("ongeldig album")
	}
	return uint(value), nil
}

func mediaFileURL(albumID uint, filename string) string {
	segments := strings.Split(filename, "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	return fmt.Sprintf("/media/bestand/%d/%s", albumID, strings.Join(segments, "/"))
}

func countMedia(files []mediafiles.File) (photos int, videos int) {
	for _, file := range files {
		switch file.Kind {
		case mediafiles.FileKindImage:
			photos++
		case mediafiles.FileKindVideo:
			videos++
		}
	}
	return photos, videos
}

func imageFileExists(files []mediafiles.File, filename string) bool {
	for _, file := range files {
		if file.Name == filename && file.Kind == mediafiles.FileKindImage {
			return true
		}
	}
	return false
}

func firstImageFilename(files []mediafiles.File) string {
	for _, file := range files {
		if file.Kind == mediafiles.FileKindImage {
			return file.Name
		}
	}
	return ""
}

func albumThumbnailURL(album store.MediaAlbum, files []mediafiles.File) string {
	thumbnail := strings.TrimSpace(album.Thumbnail)
	if thumbnail == "" || !imageFileExists(files, thumbnail) {
		thumbnail = firstImageFilename(files)
	}
	if thumbnail == "" {
		return ""
	}
	return mediaFileURL(album.ID, thumbnail)
}

func canManageAlbums(r *http.Request) bool {
	return middleware.IsAdmin(r.Context()) || middleware.HasPermission(r.Context(), store.PermissionMediaAlbumsManage)
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	handlers.RenderTemplate(w, r, mediatemplates.IndexPage())
}

func (h *Handler) Music(w http.ResponseWriter, r *http.Request) {
	handlers.RenderTemplate(w, r, mediatemplates.MusicPage())
}

func (h *Handler) Photos(w http.ResponseWriter, r *http.Request) {
	albums, err := h.albumStore.ListAlbums()
	if err != nil {
		http.Error(w, "Error getting media albums", http.StatusInternalServerError)
		return
	}

	cards := make([]mediatemplates.AlbumCardView, 0, len(*albums))
	for _, album := range *albums {
		files, err := h.files.ListFiles(album.Directory)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, mediafiles.ErrInvalidPath) {
				slog.Warn("Media-album map lezen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
			}
			continue
		}
		photos, videos := countMedia(files)
		date := album.Date
		if directoryDate, err := h.files.DirectoryDate(album.Directory); err == nil {
			date = directoryDate
		}
		cards = append(cards, mediatemplates.AlbumCardView{
			ID:           album.ID,
			Name:         album.Name,
			ThumbnailURL: mediatemplates.ThumbnailOrDefault(albumThumbnailURL(album, files)),
			Date:         date,
			DateLabel:    mediatemplates.DateLabel(date),
			MediaCount:   mediatemplates.MediaCountLabel(photos, videos),
		})
	}
	sort.SliceStable(cards, func(i, j int) bool {
		if !cards[i].Date.Equal(cards[j].Date) {
			return cards[i].Date.After(cards[j].Date)
		}
		return cards[i].ID > cards[j].ID
	})

	handlers.RenderTemplate(w, r, mediatemplates.PhotosPage(mediatemplates.PhotosView{
		Albums:    cards,
		CanManage: canManageAlbums(r),
	}))
}

func (h *Handler) Album(w http.ResponseWriter, r *http.Request) {
	albumID, err := parseAlbumID(r)
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
		return
	}

	files, err := h.files.ListFiles(album.Directory)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidPath) {
			handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
			return
		}
		http.Error(w, "Error reading media album", http.StatusInternalServerError)
		return
	}

	items := make([]mediatemplates.AlbumItemView, 0, len(files))
	for _, file := range files {
		items = append(items, mediatemplates.AlbumItemView{
			Name:    file.Name,
			URL:     mediaFileURL(album.ID, file.Name),
			IsVideo: file.Kind == mediafiles.FileKindVideo,
		})
	}
	photos, videos := countMedia(files)
	date := album.Date
	if directoryDate, err := h.files.DirectoryDate(album.Directory); err == nil {
		date = directoryDate
	}
	thumbnailURL := albumThumbnailURL(*album, files)
	banner := thumbnailURL
	if banner == "" {
		banner = defaultMediaBanner
	}
	subtitle := mediatemplates.MediaCountLabel(photos, videos)
	if dateLabel := mediatemplates.DateLabel(date); dateLabel != "" {
		subtitle = dateLabel + " · " + subtitle
	}

	handlers.RenderTemplate(w, r, mediatemplates.AlbumPage(mediatemplates.AlbumView{
		ID:           album.ID,
		Name:         album.Name,
		Subtitle:     subtitle,
		Banner:       banner,
		ThumbnailURL: thumbnailURL,
		Items:        items,
	}))
}

func (h *Handler) File(w http.ResponseWriter, r *http.Request) {
	albumID, err := parseAlbumID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil {
		http.NotFound(w, r)
		return
	}

	filename := chi.URLParam(r, "*")
	if filename == "" {
		filename = chi.URLParam(r, "filename")
	}
	file, info, err := h.files.OpenFile(album.Directory, filename)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) || errors.Is(err, mediafiles.ErrInvalidFile) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Media-bestand openen mislukt", slog.Uint64("album_id", uint64(albumID)), slog.Any("err", err))
		http.Error(w, "Media-bestand niet beschikbaar", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
