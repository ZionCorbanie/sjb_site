package media

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"
	mediatemplates "sjb_site/internal/templates/media"

	"github.com/go-chi/chi/v5"
)

const (
	defaultMediaBanner = "/static/img/soosieteit.jpg"

	// photoWidgetYearWindow limits the home photo widget to albums from the
	// most recent five years.
	photoWidgetYearWindow = 5
)

var mediaContentTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".webm": "video/webm",
	".mov":  "video/quicktime",
	".ogv":  "video/ogg",
}

func mediaContentType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if contentType, ok := mediaContentTypes[ext]; ok {
		return contentType
	}
	if contentType := mime.TypeByExtension(ext); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}

type Handler struct {
	albumStore    store.MediaAlbumStore
	reactionStore store.MediaReactionStore
	files         *mediafiles.Service
	processor     mediafiles.AlbumEnqueuer
	now           func() time.Time
}

type HandlerParams struct {
	AlbumStore    store.MediaAlbumStore
	ReactionStore store.MediaReactionStore
	Files         *mediafiles.Service
	Processor     mediafiles.AlbumEnqueuer
	Now           func() time.Time
}

func NewHandler(params HandlerParams) *Handler {
	now := params.Now
	if now == nil {
		now = time.Now
	}
	return &Handler{
		albumStore:    params.AlbumStore,
		reactionStore: params.ReactionStore,
		files:         params.Files,
		processor:     params.Processor,
		now:           now,
	}
}

func (h *Handler) currentTime() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h *Handler) enqueue(directory string) {
	if h.processor != nil {
		h.processor.Enqueue(directory)
	}
}

func escapeMediaPath(filename string) string {
	segments := strings.Split(filename, "/")
	for index, segment := range segments {
		segments[index] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

func mediaFileURL(albumID uint, filename string) string {
	return fmt.Sprintf("/media/bestand/%d/%s", albumID, escapeMediaPath(filename))
}

func mediaThumbnailURL(albumID uint, thumbnail string) string {
	return fmt.Sprintf("/media/thumbnail/%d/%s", albumID, url.PathEscape(thumbnail))
}

func mediaViewerURL(albumID uint, filename string) string {
	return fmt.Sprintf("/media/foto/%d/%s", albumID, escapeMediaPath(filename))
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

func latestFileModTime(files []mediafiles.File) time.Time {
	var latest time.Time
	for _, file := range files {
		if latest.IsZero() || file.ModTime.After(latest) {
			latest = file.ModTime
		}
	}
	return latest
}

// albumThumbnailURL resolves the album cover to a generated thumbnail when the
// manifest is available, falling back to the original source for albums that
// have not been indexed yet.
func albumThumbnailURL(album store.MediaAlbum, manifest *mediafiles.Manifest, files []mediafiles.File) string {
	if manifest != nil {
		selected := strings.TrimSpace(album.Thumbnail)
		if selected != "" {
			if item, ok := manifest.Item(selected); ok && item.Thumbnail != "" {
				return mediaThumbnailURL(album.ID, item.Thumbnail)
			}
		}
		for _, item := range manifest.Items {
			if item.Kind == mediafiles.FileKindImage && item.Thumbnail != "" {
				return mediaThumbnailURL(album.ID, item.Thumbnail)
			}
		}
		for _, item := range manifest.Items {
			if item.Thumbnail != "" {
				return mediaThumbnailURL(album.ID, item.Thumbnail)
			}
		}
		return ""
	}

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

func canViewAlbum(r *http.Request, album *store.MediaAlbum) bool {
	return album != nil && (album.Published || canManageAlbums(r))
}

// loadAlbumIndex prefers the generated JSON manifest. Only when no manifest is
// available yet does it scan the directory directly and schedule background
// processing.
func (h *Handler) loadAlbumIndex(directory string) (*mediafiles.Manifest, []mediafiles.File, error) {
	manifest, err := h.files.LoadManifest(directory)
	if err == nil {
		return manifest, nil, nil
	}
	files, listErr := h.files.ListFiles(directory)
	if listErr != nil {
		return nil, nil, listErr
	}
	h.enqueue(directory)
	return nil, files, nil
}

func albumStats(manifest *mediafiles.Manifest, files []mediafiles.File, fallbackDate time.Time) (photos int, videos int, date time.Time) {
	if manifest != nil {
		photos, videos = manifest.Counts()
		date = manifest.LatestModTime()
	} else {
		photos, videos = countMedia(files)
		date = latestFileModTime(files)
	}
	if date.IsZero() {
		date = fallbackDate
	}
	return photos, videos, date
}

func albumItems(album *store.MediaAlbum, manifest *mediafiles.Manifest, files []mediafiles.File) []mediatemplates.AlbumItemView {
	if manifest != nil {
		items := make([]mediatemplates.AlbumItemView, 0, len(manifest.Items))
		for _, item := range manifest.Items {
			fullURL := mediaFileURL(album.ID, item.Filename)
			thumbnailURL := fullURL
			if item.Thumbnail != "" {
				thumbnailURL = mediaThumbnailURL(album.ID, item.Thumbnail)
			} else if item.Kind == mediafiles.FileKindVideo {
				thumbnailURL = mediatemplates.ThumbnailOrDefault("")
			}
			items = append(items, mediatemplates.AlbumItemView{
				Name:         item.Filename,
				URL:          fullURL,
				ThumbnailURL: thumbnailURL,
				ViewerURL:    mediaViewerURL(album.ID, item.Filename),
				IsVideo:      item.Kind == mediafiles.FileKindVideo,
			})
		}
		return items
	}

	items := make([]mediatemplates.AlbumItemView, 0, len(files))
	for _, file := range files {
		fullURL := mediaFileURL(album.ID, file.Name)
		thumbnailURL := fullURL
		if file.Kind == mediafiles.FileKindVideo {
			thumbnailURL = mediatemplates.ThumbnailOrDefault("")
		}
		items = append(items, mediatemplates.AlbumItemView{
			Name:         file.Name,
			URL:          fullURL,
			ThumbnailURL: thumbnailURL,
			ViewerURL:    mediaViewerURL(album.ID, file.Name),
			IsVideo:      file.Kind == mediafiles.FileKindVideo,
		})
	}
	return items
}

func reactionActionURL(albumID uint) string {
	return fmt.Sprintf("/media/reactie/%d", albumID)
}

func (h *Handler) albumItemsWithReactions(album *store.MediaAlbum, manifest *mediafiles.Manifest, files []mediafiles.File, userID uint) ([]mediatemplates.AlbumItemView, error) {
	items := albumItems(album, manifest, files)
	if h.reactionStore == nil {
		return items, nil
	}
	summaries, err := h.reactionStore.GetReactionSummaries(album.ID, userID)
	if err != nil {
		return nil, err
	}
	for index := range items {
		summary := summaries[items[index].Name]
		items[index].ReactionSummary = summary
		items[index].ReactionTotal = summary.Total
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].ReactionTotal > items[j].ReactionTotal
	})
	return items, nil
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	handlers.RenderTemplate(w, r, mediatemplates.IndexPage())
}

func (h *Handler) Photos(w http.ResponseWriter, r *http.Request) {
	albums, err := h.albumStore.ListAlbums()
	if err != nil {
		http.Error(w, "Error getting media albums", http.StatusInternalServerError)
		return
	}
	canManage := canManageAlbums(r)
	albumIDs := make([]uint, 0, len(*albums))
	for _, album := range *albums {
		albumIDs = append(albumIDs, album.ID)
	}
	reactionCounts := map[uint]int{}
	if h.reactionStore != nil {
		loaded, err := h.reactionStore.GetAlbumReactionCounts(albumIDs)
		if err != nil {
			http.Error(w, "Error getting media reactions", http.StatusInternalServerError)
			return
		}
		reactionCounts = loaded
	}
	cards := make([]mediatemplates.AlbumCardView, 0, len(*albums))
	for _, album := range *albums {
		if !album.Published && !canManage {
			continue
		}
		manifest, files, err := h.loadAlbumIndex(album.Directory)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, mediafiles.ErrInvalidPath) {
				slog.Warn("Media-album map lezen mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
			}
			continue
		}
		photos, videos, date := albumStats(manifest, files, album.Date)
		cards = append(cards, mediatemplates.AlbumCardView{
			ID:            album.ID,
			Name:          album.Name,
			ThumbnailURL:  mediatemplates.ThumbnailOrDefault(albumThumbnailURL(album, manifest, files)),
			Date:          date,
			DateLabel:     mediatemplates.DateLabel(date),
			MediaCount:    mediatemplates.MediaCountLabel(photos, videos),
			ReactionCount: reactionCounts[album.ID],
			IsDraft:       !album.Published,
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
		CanManage: canManage,
	}))
}

type photoWidgetCandidate struct {
	album        store.MediaAlbum
	filename     string
	thumbnailURL string
}

func (h *Handler) photoWidgetCandidates(cutoff time.Time) ([]photoWidgetCandidate, error) {
	albums, err := h.albumStore.ListAlbums()
	if err != nil {
		return nil, err
	}
	candidates := make([]photoWidgetCandidate, 0)
	for _, album := range *albums {
		if !album.Published || album.Date.Before(cutoff) {
			continue
		}
		manifest, files, err := h.loadAlbumIndex(album.Directory)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, mediafiles.ErrInvalidPath) {
				slog.Warn("Media-album map lezen voor fotowidget mislukt", slog.Uint64("album_id", uint64(album.ID)), slog.Any("err", err))
			}
			continue
		}
		if manifest != nil {
			for _, item := range manifest.Items {
				if item.Kind != mediafiles.FileKindImage {
					continue
				}
				thumbnailURL := mediaFileURL(album.ID, item.Filename)
				if item.Thumbnail != "" {
					thumbnailURL = mediaThumbnailURL(album.ID, item.Thumbnail)
				} else if item.Preview != "" {
					thumbnailURL = mediaThumbnailURL(album.ID, item.Preview)
				}
				candidates = append(candidates, photoWidgetCandidate{
					album:        album,
					filename:     item.Filename,
					thumbnailURL: thumbnailURL,
				})
			}
			continue
		}
		for _, file := range files {
			if file.Kind != mediafiles.FileKindImage {
				continue
			}
			candidates = append(candidates, photoWidgetCandidate{
				album:        album,
				filename:     file.Name,
				thumbnailURL: mediaFileURL(album.ID, file.Name),
			})
		}
	}
	// Keep the candidate order stable so the date-seeded daily photo is the
	// same for every member, regardless of map or database iteration order.
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].album.ID != candidates[j].album.ID {
			return candidates[i].album.ID < candidates[j].album.ID
		}
		return candidates[i].filename < candidates[j].filename
	})
	return candidates, nil
}

func photoWidgetExclude(r *http.Request) (uint, string) {
	query := r.URL.Query()
	rawAlbumID := strings.TrimSpace(query.Get("exclude_album"))
	filename := strings.TrimSpace(query.Get("exclude_file"))
	if rawAlbumID == "" || filename == "" {
		return 0, ""
	}
	albumID, err := strconv.ParseUint(rawAlbumID, 10, 64)
	if err != nil || albumID == 0 {
		return 0, ""
	}
	return uint(albumID), filename
}

const photoWidgetDailySeedSalt uint64 = 0x9e3779b97f4a7c15

func photoWidgetDailySeed(date time.Time) uint64 {
	return uint64(date.Year()*10000 + int(date.Month())*100 + date.Day())
}

func choosePhotoWidgetCandidate(candidates []photoWidgetCandidate, excludeAlbum uint, excludeFile string) photoWidgetCandidate {
	pool := candidates
	if excludeAlbum != 0 && excludeFile != "" {
		filtered := make([]photoWidgetCandidate, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.album.ID == excludeAlbum && candidate.filename == excludeFile {
				continue
			}
			filtered = append(filtered, candidate)
		}
		if len(filtered) > 0 {
			pool = filtered
		}
	}
	return pool[rand.IntN(len(pool))]
}

func dailyPhotoWidgetCandidate(candidates []photoWidgetCandidate, date time.Time) photoWidgetCandidate {
	rng := rand.New(rand.NewPCG(photoWidgetDailySeed(date), photoWidgetDailySeedSalt))
	return candidates[rng.IntN(len(candidates))]
}

func (h *Handler) PhotoWidget(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	now := h.currentTime()
	cutoff := now.AddDate(-photoWidgetYearWindow, 0, 0)
	candidates, err := h.photoWidgetCandidates(cutoff)
	if err != nil {
		slog.Error("Media-albums laden voor fotowidget mislukt", slog.Any("err", err))
		handlers.RenderStatusTemplate(w, r, http.StatusInternalServerError, mediatemplates.PhotoWidgetError())
		return
	}

	view := mediatemplates.PhotoWidgetView{}
	if len(candidates) > 0 {
		excludeAlbum, excludeFile := photoWidgetExclude(r)
		var candidate photoWidgetCandidate
		if excludeAlbum != 0 && excludeFile != "" {
			// A "Verras me" refresh asks for a random different photo. Initial
			// loads use the date seed so everyone gets the same photo that day.
			candidate = choosePhotoWidgetCandidate(candidates, excludeAlbum, excludeFile)
		} else {
			candidate = dailyPhotoWidgetCandidate(candidates, now)
		}
		refresh := url.Values{}
		refresh.Set("exclude_album", strconv.FormatUint(uint64(candidate.album.ID), 10))
		refresh.Set("exclude_file", candidate.filename)
		view = mediatemplates.PhotoWidgetView{
			AlbumID:      candidate.album.ID,
			AlbumName:    candidate.album.Name,
			AlbumURL:     fmt.Sprintf("/media/fotos/%d", candidate.album.ID),
			Filename:     candidate.filename,
			ThumbnailURL: candidate.thumbnailURL,
			ViewerURL:    mediaViewerURL(candidate.album.ID, candidate.filename),
			DateLabel:    mediatemplates.DateLabel(candidate.album.Date),
			RefreshURL:   "/fotowidget?" + refresh.Encode(),
		}
	}
	handlers.RenderTemplate(w, r, mediatemplates.PhotoWidget(view))
}

func (h *Handler) Album(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
	if err != nil {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil || !canViewAlbum(r, album) {
		handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
		return
	}

	manifest, files, err := h.loadAlbumIndex(album.Directory)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidPath) {
			handlers.RenderStatusCardPage(w, r, http.StatusNotFound, "Niet gevonden", templates.NotFound())
			return
		}
		http.Error(w, "Error reading media album", http.StatusInternalServerError)
		return
	}

	userID := uint(0)
	if user := middleware.GetUser(r.Context()); user != nil {
		userID = user.ID
	}
	items, err := h.albumItemsWithReactions(album, manifest, files, userID)
	if err != nil {
		http.Error(w, "Error getting media reactions", http.StatusInternalServerError)
		return
	}
	photos, videos, date := albumStats(manifest, files, album.Date)
	thumbnailURL := albumThumbnailURL(*album, manifest, files)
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
		IsDraft:      !album.Published,
		CanManage:    canManageAlbums(r),
	}))
}

func (h *Handler) Viewer(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
	if err != nil {
		http.Error(w, "Media niet gevonden", http.StatusNotFound)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil || !canViewAlbum(r, album) {
		http.NotFound(w, r)
		return
	}
	filename := chi.URLParam(r, "*")
	if filename == "" {
		filename = chi.URLParam(r, "filename")
	}
	file, _, err := h.files.OpenFile(album.Directory, filename)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) || errors.Is(err, mediafiles.ErrInvalidFile) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Media-bestand controleren mislukt", slog.Uint64("album_id", uint64(albumID)), slog.Any("err", err))
		http.Error(w, "Media niet beschikbaar", http.StatusInternalServerError)
		return
	}
	file.Close()

	manifest, files, indexErr := h.loadAlbumIndex(album.Directory)
	if indexErr != nil {
		slog.Warn("Media-album index lezen voor viewer mislukt", slog.Uint64("album_id", uint64(albumID)), slog.Any("err", indexErr))
	}
	kind, _ := mediafiles.FileKind(filename)
	fullURL := mediaFileURL(album.ID, filename)
	displayURL := fullURL
	thumbnailURL := fullURL
	if kind == mediafiles.FileKindVideo {
		thumbnailURL = mediatemplates.ThumbnailOrDefault("")
	}
	if manifest != nil {
		if item, ok := manifest.Item(filename); ok {
			if item.Thumbnail != "" {
				thumbnailURL = mediaThumbnailURL(album.ID, item.Thumbnail)
			}
			if item.Preview != "" {
				displayURL = mediaThumbnailURL(album.ID, item.Preview)
			}
		}
	}
	thumbRendition := mediafiles.ThumbnailName(filename)
	if h.files.HasRendition(album.Directory, thumbRendition) && (kind == mediafiles.FileKindVideo || thumbnailURL == fullURL) {
		thumbnailURL = mediaThumbnailURL(album.ID, thumbRendition)
	}
	if kind != mediafiles.FileKindVideo {
		previewRendition := mediafiles.PreviewName(filename)
		if h.files.HasRendition(album.Directory, previewRendition) {
			displayURL = mediaThumbnailURL(album.ID, previewRendition)
		} else if displayURL == fullURL && thumbnailURL != fullURL {
			displayURL = thumbnailURL
		}
	}

	userID := uint(0)
	if user := middleware.GetUser(r.Context()); user != nil {
		userID = user.ID
	}
	var prevURL, nextURL, positionLabel string
	var viewerSummary store.MediaReactionSummary
	if indexErr == nil {
		items, err := h.albumItemsWithReactions(album, manifest, files, userID)
		if err != nil {
			slog.Warn("Media-reacties laden voor viewer mislukt", slog.Uint64("album_id", uint64(albumID)), slog.Any("err", err))
			items = albumItems(album, manifest, files)
		}
		for index, item := range items {
			if item.Name != filename {
				continue
			}
			viewerSummary = item.ReactionSummary
			positionLabel = fmt.Sprintf("%d / %d", index+1, len(items))
			if len(items) > 1 {
				prevURL = items[(index-1+len(items))%len(items)].ViewerURL
				nextURL = items[(index+1)%len(items)].ViewerURL
			}
			break
		}
	}

	handlers.RenderTemplate(w, r, mediatemplates.MediaViewer(mediatemplates.MediaViewerView{
		Name:            filename,
		Filename:        filename,
		FullURL:         fullURL,
		DisplayURL:      displayURL,
		ThumbnailURL:    thumbnailURL,
		AlbumURL:        fmt.Sprintf("/media/fotos/%d", album.ID),
		IsVideo:         kind == mediafiles.FileKindVideo,
		PrevURL:         prevURL,
		NextURL:         nextURL,
		PositionLabel:   positionLabel,
		ReactionAction:  reactionActionURL(album.ID),
		ReactionTotal:   viewerSummary.Total,
		ReactionOptions: mediatemplates.BuildReactionOptions(viewerSummary),
	}))
}

func (h *Handler) React(w http.ResponseWriter, r *http.Request) {
	if h.reactionStore == nil {
		http.Error(w, "Reacties zijn niet beschikbaar", http.StatusInternalServerError)
		return
	}
	albumID, err := handlers.ParsePathID(r, "albumId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil || !canViewAlbum(r, album) {
		http.NotFound(w, r)
		return
	}
	user := middleware.GetUser(r.Context())
	if user == nil {
		http.Error(w, "Not authorized", http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ongeldig formulier", http.StatusBadRequest)
		return
	}
	filename, err := mediafiles.NormalizeMediaFilename(strings.TrimSpace(r.FormValue("filename")))
	if err != nil {
		http.Error(w, "Ongeldig mediabestand", http.StatusBadRequest)
		return
	}
	emoji := strings.TrimSpace(r.FormValue("emoji"))
	if !store.ValidMediaReactionEmoji(emoji) {
		http.Error(w, "Ongeldige reactie", http.StatusBadRequest)
		return
	}
	file, _, err := h.files.OpenFile(album.Directory, filename)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	file.Close()

	summaries, err := h.reactionStore.GetReactionSummaries(album.ID, user.ID)
	if err != nil {
		http.Error(w, "Error getting media reactions", http.StatusInternalServerError)
		return
	}
	summary := summaries[filename]
	if summary.UserReaction == emoji {
		err = h.reactionStore.RemoveReaction(album.ID, filename, user.ID)
	} else {
		err = h.reactionStore.SetReaction(album.ID, filename, user.ID, emoji)
	}
	if err != nil {
		http.Error(w, "Error saving media reaction", http.StatusInternalServerError)
		return
	}
	summaries, err = h.reactionStore.GetReactionSummaries(album.ID, user.ID)
	if err != nil {
		http.Error(w, "Error getting media reactions", http.StatusInternalServerError)
		return
	}
	summary = summaries[filename]
	handlers.RenderTemplate(w, r, mediatemplates.MediaReactions(
		reactionActionURL(album.ID),
		filename,
		mediatemplates.BuildReactionOptions(summary),
		summary.Total,
	))
}

func (h *Handler) Thumbnail(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil || !canViewAlbum(r, album) {
		http.NotFound(w, r)
		return
	}
	file, info, err := h.files.OpenThumbnail(album.Directory, chi.URLParam(r, "thumbnail"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) || errors.Is(err, mediafiles.ErrInvalidFile) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Media-thumbnail openen mislukt", slog.Uint64("album_id", uint64(albumID)), slog.Any("err", err))
		http.Error(w, "Thumbnail niet beschikbaar", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (h *Handler) File(w http.ResponseWriter, r *http.Request) {
	albumID, err := handlers.ParsePathID(r, "albumId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	album, err := h.albumStore.GetAlbum(albumID)
	if err != nil {
		http.Error(w, "Error getting media album", http.StatusInternalServerError)
		return
	}
	if album == nil || !canViewAlbum(r, album) {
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

	w.Header().Set("Content-Type", mediaContentType(filename))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
