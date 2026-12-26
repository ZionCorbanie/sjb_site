package music

import (
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"sjb_site/internal/handlers"
	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	musictemplates "sjb_site/internal/templates/music"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	musicStore store.MusicStore
	files      *mediafiles.Service
}

type HandlerParams struct {
	MusicStore store.MusicStore
	Files      *mediafiles.Service
}

func NewHandler(params HandlerParams) *Handler {
	return &Handler{
		musicStore: params.MusicStore,
		files:      params.Files,
	}
}

func parseTrackID(r *http.Request, param string) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, param), 10, 64)
	if err != nil || value == 0 {
		return 0, errors.New("ongeldig muzieknummer")
	}
	return uint(value), nil
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	sections, err := h.musicStore.ListMusicSections()
	if err != nil {
		http.Error(w, "Error getting music sections", http.StatusInternalServerError)
		return
	}
	tracks, err := h.musicStore.ListMusicTracks()
	if err != nil {
		http.Error(w, "Error getting music", http.StatusInternalServerError)
		return
	}

	tracksBySection := map[uint][]store.MusicTrack{}
	for _, track := range *tracks {
		tracksBySection[track.SectionID] = append(tracksBySection[track.SectionID], track)
	}

	sectionViews := make([]musictemplates.PublicSectionView, 0, len(*sections))
	for _, section := range *sections {
		trackViews := make([]musictemplates.PublicTrackView, 0, len(tracksBySection[section.ID]))
		for _, track := range tracksBySection[section.ID] {
			trackViews = append(trackViews, musictemplates.PublicTrackView{
				ID:           track.ID,
				Name:         musictemplates.TrackDisplayName(track.Name, track.OriginalName),
				KindLabel:    musictemplates.TrackKindLabel(track.OriginalName),
				SizeLabel:    musictemplates.FileSizeLabel(track.Size),
				UpdatedLabel: musictemplates.TrackUpdatedLabel(track.UpdatedAt),
				FileURL:      musictemplates.TrackURL(track.ID),
				DownloadURL:  musictemplates.TrackDownloadURL(track.ID),
				MimeType:     mediafiles.MusicContentType(track.OriginalName),
			})
		}
		sectionViews = append(sectionViews, musictemplates.PublicSectionView{
			Title:       section.Title,
			Description: section.Description,
			Tracks:      trackViews,
		})
	}

	handlers.RenderTemplate(w, r, musictemplates.PublicPage(musictemplates.PublicPageView{
		Sections:  sectionViews,
		CanManage: middleware.IsAdmin(r.Context()),
	}))
}

func (h *Handler) File(w http.ResponseWriter, r *http.Request) {
	h.serveTrack(w, r, false)
}

func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	h.serveTrack(w, r, true)
}

func (h *Handler) serveTrack(w http.ResponseWriter, r *http.Request, attachment bool) {
	id, err := parseTrackID(r, "trackId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	track, err := h.musicStore.GetMusicTrack(id)
	if err != nil {
		http.Error(w, "Error getting music track", http.StatusInternalServerError)
		return
	}
	if track == nil {
		http.NotFound(w, r)
		return
	}
	file, info, err := h.files.OpenMusicFile(track.Filename)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, mediafiles.ErrInvalidMusic) || errors.Is(err, mediafiles.ErrInvalidPath) {
			http.NotFound(w, r)
			return
		}
		slog.Error("Muziekbestand openen mislukt", slog.Uint64("track_id", uint64(track.ID)), slog.Any("err", err))
		http.Error(w, "Muziek niet beschikbaar", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	contentType := mediafiles.MusicContentType(track.OriginalName)
	if contentType == "application/octet-stream" {
		contentType = mediafiles.MusicContentType(track.Filename)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if attachment {
		name := strings.TrimSpace(track.OriginalName)
		if name == "" {
			name = track.Filename
		}
		disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
		if disposition == "" {
			disposition = "attachment"
		}
		w.Header().Set("Content-Disposition", disposition)
	}
	http.ServeContent(w, r, strings.TrimSpace(info.Name()), info.ModTime(), file)
}
