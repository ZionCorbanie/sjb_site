package music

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
	musictemplates "sjb_site/internal/templates/music"
)

const (
	maxMusicTitleLength       = 255
	maxMusicDescriptionLength = 512
	maxMusicNameLength        = 255
	maxMusicRequestBytes      = mediafiles.MaxMusicFileBytes + (2 << 20)
	musicFormParseMemory      = 32 << 20
)

type ManageHandler struct {
	musicStore    store.MusicStore
	files         *mediafiles.Service
	activityStore store.ActivityStore
}

type ManageHandlerParams struct {
	MusicStore    store.MusicStore
	Files         *mediafiles.Service
	ActivityStore store.ActivityStore
}

func NewManageHandler(params ManageHandlerParams) *ManageHandler {
	return &ManageHandler{
		musicStore:    params.MusicStore,
		files:         params.Files,
		activityStore: params.ActivityStore,
	}
}

func validateMusicSectionText(title, description string) string {
	if title == "" {
		return "Vul een titel in."
	}
	if len([]rune(title)) > maxMusicTitleLength {
		return "De titel mag maximaal 255 tekens bevatten."
	}
	if len([]rune(description)) > maxMusicDescriptionLength {
		return "De omschrijving mag maximaal 512 tekens bevatten."
	}
	return ""
}

func validateMusicName(name string) string {
	if len([]rune(name)) > maxMusicNameLength {
		return "De naam mag maximaal 255 tekens bevatten."
	}
	return ""
}

func parseMusicPathID(r *http.Request, param string) (uint, error) {
	return parseTrackID(r, param)
}

func (h *ManageHandler) renderSectionForm(w http.ResponseWriter, r *http.Request, status int, view musictemplates.AdminSectionFormView) {
	title := "Sint Jansbrug - Muziekkop bewerken"
	if view.IsNew {
		title = "Sint Jansbrug - Nieuwe muziekkop"
	}
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, title, musictemplates.AdminSectionForm(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, title, musictemplates.AdminSectionForm(view))
}

func (h *ManageHandler) renderTrackForm(w http.ResponseWriter, r *http.Request, status int, view musictemplates.AdminTrackFormView) {
	title := "Sint Jansbrug - Muziek bewerken"
	if view.IsNew {
		title = "Sint Jansbrug - Muziek toevoegen"
	}
	if status == http.StatusOK {
		handlers.RenderCardPage(w, r, title, musictemplates.AdminTrackForm(view))
		return
	}
	handlers.RenderStatusCardPage(w, r, status, title, musictemplates.AdminTrackForm(view))
}

func (h *ManageHandler) Index(w http.ResponseWriter, r *http.Request) {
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

	sectionViews := make([]musictemplates.AdminSectionView, 0, len(*sections))
	for sectionIndex, section := range *sections {
		sectionTracks := tracksBySection[section.ID]
		trackViews := make([]musictemplates.AdminTrackView, 0, len(sectionTracks))
		for trackIndex, track := range sectionTracks {
			trackViews = append(trackViews, musictemplates.AdminTrackView{
				Track:        track,
				DisplayName:  musictemplates.TrackDisplayName(track.Name, track.OriginalName),
				FileURL:      musictemplates.TrackURL(track.ID),
				KindLabel:    musictemplates.TrackKindLabel(track.OriginalName),
				SizeLabel:    musictemplates.FileSizeLabel(track.Size),
				UpdatedLabel: musictemplates.TrackUpdatedLabel(track.UpdatedAt),
				CanMoveUp:    trackIndex > 0,
				CanMoveDown:  trackIndex < len(sectionTracks)-1,
			})
		}
		sectionViews = append(sectionViews, musictemplates.AdminSectionView{
			Section:     section,
			Tracks:      trackViews,
			CanMoveUp:   sectionIndex > 0,
			CanMoveDown: sectionIndex < len(*sections)-1,
		})
	}

	handlers.RenderCardPage(w, r, "Sint Jansbrug - Muziek beheren", musictemplates.AdminIndex(musictemplates.AdminIndexView{
		Sections: sectionViews,
		Saved:    r.URL.Query().Get("saved") == "1",
		Deleted:  r.URL.Query().Get("deleted") == "1",
	}))
}

func (h *ManageHandler) nextSectionPosition() int {
	sections, err := h.musicStore.ListMusicSections()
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

func (h *ManageHandler) nextTrackPosition(sectionID uint) int {
	tracks, err := h.musicStore.ListMusicTracks()
	if err != nil {
		return 1
	}
	highest := 0
	for _, track := range *tracks {
		if track.SectionID == sectionID && track.Position > highest {
			highest = track.Position
		}
	}
	return highest + 1
}

func (h *ManageHandler) NewSection(w http.ResponseWriter, r *http.Request) {
	h.renderSectionForm(w, r, http.StatusOK, musictemplates.AdminSectionFormView{IsNew: true})
}

func (h *ManageHandler) CreateSection(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderSectionForm(w, r, http.StatusBadRequest, musictemplates.AdminSectionFormView{
			IsNew:        true,
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	view := musictemplates.AdminSectionFormView{
		IsNew:   true,
		Section: store.MusicSection{Title: title, Description: description},
	}
	if message := validateMusicSectionText(title, description); message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	section := &store.MusicSection{Title: title, Description: description, Position: h.nextSectionPosition()}
	if err := h.musicStore.CreateMusicSection(section); err != nil {
		slog.Error("Muziekkop opslaan mislukt", slog.Any("err", err))
		view.ErrorMessage = "De kop kon niet worden opgeslagen."
		h.renderSectionForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "music", "section_created", section.ID, fmt.Sprintf("Muziekkop “%s” aangemaakt", section.Title))
	http.Redirect(w, r, "/admin/muziek?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) EditSection(w http.ResponseWriter, r *http.Request) {
	id, err := parseMusicPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	section, err := h.musicStore.GetMusicSection(id)
	if err != nil {
		http.Error(w, "Error getting music section", http.StatusInternalServerError)
		return
	}
	if section == nil {
		http.NotFound(w, r)
		return
	}
	h.renderSectionForm(w, r, http.StatusOK, musictemplates.AdminSectionFormView{Section: *section})
}

func (h *ManageHandler) UpdateSection(w http.ResponseWriter, r *http.Request) {
	id, err := parseMusicPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	existing, err := h.musicStore.GetMusicSection(id)
	if err != nil {
		http.Error(w, "Error getting music section", http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderSectionForm(w, r, http.StatusBadRequest, musictemplates.AdminSectionFormView{
			Section:      *existing,
			ErrorMessage: "Het formulier kon niet worden gelezen.",
		})
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	description := strings.TrimSpace(r.FormValue("description"))
	view := musictemplates.AdminSectionFormView{
		Section: store.MusicSection{ID: existing.ID, Title: title, Description: description},
	}
	if message := validateMusicSectionText(title, description); message != "" {
		view.ErrorMessage = message
		h.renderSectionForm(w, r, http.StatusBadRequest, view)
		return
	}
	updated := *existing
	updated.Title = title
	updated.Description = description
	if err := h.musicStore.UpdateMusicSection(&updated); err != nil {
		slog.Error("Muziekkop bijwerken mislukt", slog.Uint64("section_id", uint64(updated.ID)), slog.Any("err", err))
		view.ErrorMessage = "De kop kon niet worden opgeslagen."
		h.renderSectionForm(w, r, http.StatusInternalServerError, view)
		return
	}
	handlers.RecordActivity(h.activityStore, r, "music", "section_updated", updated.ID, fmt.Sprintf("Muziekkop “%s” aangepast", updated.Title))
	http.Redirect(w, r, "/admin/muziek?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) DeleteSection(w http.ResponseWriter, r *http.Request) {
	id, err := parseMusicPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	section, err := h.musicStore.GetMusicSection(id)
	if err != nil {
		http.Error(w, "Error getting music section", http.StatusInternalServerError)
		return
	}
	if section == nil {
		http.NotFound(w, r)
		return
	}
	tracks, err := h.musicStore.ListMusicTracks()
	if err != nil {
		http.Error(w, "Error getting music", http.StatusInternalServerError)
		return
	}
	var files []string
	for _, track := range *tracks {
		if track.SectionID == section.ID {
			files = append(files, track.Filename)
		}
	}
	if err := h.musicStore.DeleteMusicSection(section.ID); err != nil {
		slog.Error("Muziekkop verwijderen mislukt", slog.Uint64("section_id", uint64(section.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting music section", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles(files)
	handlers.RecordActivity(h.activityStore, r, "music", "section_deleted", section.ID, fmt.Sprintf("Muziekkop “%s” verwijderd", section.Title))
	http.Redirect(w, r, "/admin/muziek?deleted=1", http.StatusSeeOther)
}

func (h *ManageHandler) moveSection(w http.ResponseWriter, r *http.Request, direction int) {
	id, err := parseMusicPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sections, err := h.musicStore.ListMusicSections()
	if err != nil {
		http.Error(w, "Error getting music sections", http.StatusInternalServerError)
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
		http.Redirect(w, r, "/admin/muziek", http.StatusSeeOther)
		return
	}
	list[index], list[target] = list[target], list[index]
	for i := range list {
		position := i + 1
		if list[i].Position == position {
			continue
		}
		list[i].Position = position
		if err := h.musicStore.UpdateMusicSection(&list[i]); err != nil {
			slog.Error("Volgorde muziekkop opslaan mislukt", slog.Uint64("section_id", uint64(list[i].ID)), slog.Any("err", err))
			http.Error(w, "Error reordering music sections", http.StatusInternalServerError)
			return
		}
	}
	handlers.RecordActivity(h.activityStore, r, "music", "section_reordered", id, "Volgorde van muziekkop aangepast")
	http.Redirect(w, r, "/admin/muziek?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) MoveSectionUp(w http.ResponseWriter, r *http.Request) {
	h.moveSection(w, r, -1)
}

func (h *ManageHandler) MoveSectionDown(w http.ResponseWriter, r *http.Request) {
	h.moveSection(w, r, 1)
}

func (h *ManageHandler) moveTrack(w http.ResponseWriter, r *http.Request, direction int) {
	id, err := parseMusicPathID(r, "trackId")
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
	tracks, err := h.musicStore.ListMusicTracks()
	if err != nil {
		http.Error(w, "Error getting music", http.StatusInternalServerError)
		return
	}
	var sectionTracks []store.MusicTrack
	index := -1
	for _, candidate := range *tracks {
		if candidate.SectionID != track.SectionID {
			continue
		}
		if candidate.ID == track.ID {
			index = len(sectionTracks)
		}
		sectionTracks = append(sectionTracks, candidate)
	}
	if index == -1 {
		http.NotFound(w, r)
		return
	}
	target := index + direction
	if target < 0 || target >= len(sectionTracks) {
		http.Redirect(w, r, "/admin/muziek", http.StatusSeeOther)
		return
	}
	sectionTracks[index], sectionTracks[target] = sectionTracks[target], sectionTracks[index]
	for i := range sectionTracks {
		position := i + 1
		if sectionTracks[i].Position == position {
			continue
		}
		sectionTracks[i].Position = position
		if err := h.musicStore.UpdateMusicTrack(&sectionTracks[i]); err != nil {
			slog.Error("Volgorde muzieknummer opslaan mislukt", slog.Uint64("track_id", uint64(sectionTracks[i].ID)), slog.Any("err", err))
			http.Error(w, "Error reordering music", http.StatusInternalServerError)
			return
		}
	}
	handlers.RecordActivity(h.activityStore, r, "music", "track_reordered", id, "Volgorde van muziek aangepast")
	http.Redirect(w, r, "/admin/muziek?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) MoveTrackUp(w http.ResponseWriter, r *http.Request) {
	h.moveTrack(w, r, -1)
}

func (h *ManageHandler) MoveTrackDown(w http.ResponseWriter, r *http.Request) {
	h.moveTrack(w, r, 1)
}

func (h *ManageHandler) cleanupFiles(filenames []string) {
	for _, filename := range filenames {
		if err := h.files.DeleteMusicFile(filename); err != nil {
			slog.Warn("Muziekbestand opruimen mislukt", slog.String("filename", filename), slog.Any("err", err))
		}
	}
}

func musicSaveError(err error) (int, string) {
	switch {
	case errors.Is(err, mediafiles.ErrInvalidMusic):
		return http.StatusBadRequest, "Kies een ondersteund audiobestand (MP3, M4A, AAC, WAV, OGG, OPUS, FLAC of WebM)."
	case errors.Is(err, mediafiles.ErrMusicTooLarge):
		return http.StatusBadRequest, "Het bestand is te groot (maximaal 512 MB)."
	case errors.Is(err, fs.ErrPermission):
		return http.StatusInternalServerError, "De mediaopslag is niet schrijfbaar. Controleer de rechten van MEDIA_ROOT."
	case errors.Is(err, fs.ErrNotExist):
		return http.StatusInternalServerError, "De mediacatalogus is niet gevonden of niet leesbaar. Controleer MEDIA_ROOT en de mediaopslag."
	default:
		slog.Error("Muziekbestand verwerken mislukt", slog.Any("err", err))
		return http.StatusInternalServerError, "Het audiobestand kon niet worden verwerkt."
	}
}

func (h *ManageHandler) saveUploadedAudio(src *http.Request) (string, string, int64, int, string) {
	file, header, err := src.FormFile("file")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return "", "", 0, http.StatusBadRequest, "Kies een audiobestand om te uploaden."
		}
		return "", "", 0, http.StatusBadRequest, "Het audiobestand kon niet worden gelezen."
	}
	defer file.Close()
	if header == nil || strings.TrimSpace(header.Filename) == "" {
		return "", "", 0, http.StatusBadRequest, "Kies een audiobestand om te uploaden."
	}
	if header.Size <= 0 {
		return "", "", 0, http.StatusBadRequest, "Het gekozen audiobestand is leeg."
	}
	if header.Size > mediafiles.MaxMusicFileBytes {
		return "", "", 0, http.StatusBadRequest, "Het bestand is te groot (maximaal 512 MB)."
	}
	originalName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(header.Filename), "\\", "/"))
	filename, size, err := h.files.SaveMusicFile(originalName, file, mediafiles.MaxMusicFileBytes)
	if err != nil {
		status, message := musicSaveError(err)
		return "", "", 0, status, message
	}
	return filename, originalName, size, 0, ""
}

func (h *ManageHandler) trackFormView(section store.MusicSection, track store.MusicTrack, isNew bool, message string) musictemplates.AdminTrackFormView {
	view := musictemplates.AdminTrackFormView{
		IsNew:        isNew,
		Section:      section,
		Track:        track,
		ErrorMessage: message,
	}
	if !isNew {
		view.CurrentFileURL = musictemplates.TrackURL(track.ID)
		view.CurrentKindLabel = musictemplates.TrackKindLabel(track.OriginalName)
		view.CurrentSizeLabel = musictemplates.FileSizeLabel(track.Size)
		view.CurrentUpdatedLabel = musictemplates.TrackUpdatedLabel(track.UpdatedAt)
	}
	return view
}

func requestMusicUploadError(err error) (int, string) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return http.StatusBadRequest, "De upload is te groot (maximaal 512 MB)."
	}
	return http.StatusBadRequest, "Het uploadformulier kon niet worden gelezen."
}

func (h *ManageHandler) loadSection(w http.ResponseWriter, r *http.Request) (*store.MusicSection, bool) {
	sectionID, err := parseMusicPathID(r, "sectionId")
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	section, err := h.musicStore.GetMusicSection(sectionID)
	if err != nil {
		http.Error(w, "Error getting music section", http.StatusInternalServerError)
		return nil, false
	}
	if section == nil {
		http.NotFound(w, r)
		return nil, false
	}
	return section, true
}

func (h *ManageHandler) NewTrack(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadSection(w, r)
	if !ok {
		return
	}
	h.renderTrackForm(w, r, http.StatusOK, h.trackFormView(*section, store.MusicTrack{}, true, ""))
}

func (h *ManageHandler) CreateTrack(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadSection(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMusicRequestBytes)
	parseErr := r.ParseMultipartForm(musicFormParseMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		status, message := requestMusicUploadError(parseErr)
		h.renderTrackForm(w, r, status, h.trackFormView(*section, store.MusicTrack{}, true, message))
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	viewTrack := store.MusicTrack{Name: name}
	if message := validateMusicName(name); message != "" {
		h.renderTrackForm(w, r, http.StatusBadRequest, h.trackFormView(*section, viewTrack, true, message))
		return
	}
	filename, originalName, size, status, message := h.saveUploadedAudio(r)
	if message != "" {
		h.renderTrackForm(w, r, status, h.trackFormView(*section, viewTrack, true, message))
		return
	}
	track := &store.MusicTrack{
		SectionID:    section.ID,
		Name:         name,
		Filename:     filename,
		OriginalName: originalName,
		Size:         size,
		Position:     h.nextTrackPosition(section.ID),
	}
	if err := h.musicStore.CreateMusicTrack(track); err != nil {
		h.cleanupFiles([]string{filename})
		slog.Error("Muzieknummer opslaan mislukt", slog.Any("err", err))
		h.renderTrackForm(w, r, http.StatusInternalServerError, h.trackFormView(*section, viewTrack, true, "Het muzieknummer kon niet worden opgeslagen."))
		return
	}
	handlers.RecordActivity(h.activityStore, r, "music", "track_created", track.ID, fmt.Sprintf("Muziek “%s” toegevoegd", musictemplates.TrackDisplayName(track.Name, track.OriginalName)))
	http.Redirect(w, r, "/admin/muziek?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) loadTrackContext(w http.ResponseWriter, r *http.Request) (*store.MusicTrack, *store.MusicSection, bool) {
	id, err := parseMusicPathID(r, "trackId")
	if err != nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	track, err := h.musicStore.GetMusicTrack(id)
	if err != nil {
		http.Error(w, "Error getting music track", http.StatusInternalServerError)
		return nil, nil, false
	}
	if track == nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	section, err := h.musicStore.GetMusicSection(track.SectionID)
	if err != nil {
		http.Error(w, "Error getting music section", http.StatusInternalServerError)
		return nil, nil, false
	}
	if section == nil {
		http.NotFound(w, r)
		return nil, nil, false
	}
	return track, section, true
}

func (h *ManageHandler) EditTrack(w http.ResponseWriter, r *http.Request) {
	track, section, ok := h.loadTrackContext(w, r)
	if !ok {
		return
	}
	h.renderTrackForm(w, r, http.StatusOK, h.trackFormView(*section, *track, false, ""))
}

func (h *ManageHandler) UpdateTrack(w http.ResponseWriter, r *http.Request) {
	existing, section, ok := h.loadTrackContext(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMusicRequestBytes)
	parseErr := r.ParseMultipartForm(musicFormParseMemory)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if parseErr != nil {
		status, message := requestMusicUploadError(parseErr)
		h.renderTrackForm(w, r, status, h.trackFormView(*section, *existing, false, message))
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	viewTrack := *existing
	viewTrack.Name = name
	if message := validateMusicName(name); message != "" {
		h.renderTrackForm(w, r, http.StatusBadRequest, h.trackFormView(*section, viewTrack, false, message))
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
		h.renderTrackForm(w, r, http.StatusBadRequest, h.trackFormView(*section, viewTrack, false, "Het audiobestand kon niet worden gelezen."))
		return
	}

	var newFilename, newOriginalName string
	var newSize int64
	if replaceFile {
		filename, originalName, size, status, message := h.saveUploadedAudio(r)
		if message != "" {
			h.renderTrackForm(w, r, status, h.trackFormView(*section, viewTrack, false, message))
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
	if err := h.musicStore.UpdateMusicTrack(&updated); err != nil {
		if replaceFile {
			h.cleanupFiles([]string{newFilename})
		}
		slog.Error("Muzieknummer bijwerken mislukt", slog.Uint64("track_id", uint64(updated.ID)), slog.Any("err", err))
		h.renderTrackForm(w, r, http.StatusInternalServerError, h.trackFormView(*section, viewTrack, false, "Het muzieknummer kon niet worden opgeslagen."))
		return
	}
	if replaceFile {
		h.cleanupFiles([]string{existing.Filename})
	}
	handlers.RecordActivity(h.activityStore, r, "music", "track_updated", updated.ID, fmt.Sprintf("Muziek “%s” bijgewerkt", musictemplates.TrackDisplayName(updated.Name, updated.OriginalName)))
	http.Redirect(w, r, "/admin/muziek?saved=1", http.StatusSeeOther)
}

func (h *ManageHandler) DeleteTrack(w http.ResponseWriter, r *http.Request) {
	track, _, ok := h.loadTrackContext(w, r)
	if !ok {
		return
	}
	if err := h.musicStore.DeleteMusicTrack(track.ID); err != nil {
		slog.Error("Muzieknummer verwijderen mislukt", slog.Uint64("track_id", uint64(track.ID)), slog.Any("err", err))
		http.Error(w, "Error deleting music track", http.StatusInternalServerError)
		return
	}
	h.cleanupFiles([]string{track.Filename})
	handlers.RecordActivity(h.activityStore, r, "music", "track_deleted", track.ID, fmt.Sprintf("Muziek “%s” verwijderd", musictemplates.TrackDisplayName(track.Name, track.OriginalName)))
	http.Redirect(w, r, "/admin/muziek?deleted=1", http.StatusSeeOther)
}
