package media

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	// MaxMusicFileBytes is the maximum accepted audio file size.
	MaxMusicFileBytes int64 = 512 << 20
)

var (
	ErrInvalidMusic  = errors.New("ongeldig audiobestand")
	ErrMusicTooLarge = errors.New("audiobestand is te groot")
)

var musicExtensions = map[string]bool{
	".mp3":  true,
	".m4a":  true,
	".aac":  true,
	".wav":  true,
	".ogg":  true,
	".oga":  true,
	".opus": true,
	".flac": true,
	".webm": true,
}

var musicMimeTypes = map[string]string{
	".mp3":  "audio/mpeg",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
	".wav":  "audio/wav",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".flac": "audio/flac",
	".webm": "audio/webm",
}

// MusicContentType returns the browser content type for a supported audio
// file name, or application/octet-stream when the extension is unknown.
func MusicContentType(filename string) string {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	if contentType, ok := musicMimeTypes[ext]; ok {
		return contentType
	}
	return "application/octet-stream"
}

func (s *Service) musicDirectory(create bool) (string, error) {
	realRoot, err := s.realRoot()
	if err != nil {
		return "", err
	}
	return ensureSubdirectory(realRoot, MusicDirectory, create, MusicDirectory)
}

func validateMusicFilename(filename string) (string, error) {
	return validateUploadFilename(filename, musicExtensions, ErrInvalidMusic)
}

// SaveMusicFile stores an uploaded audio file below the media root in muziek/
// without overwriting an existing file. Only supported audio extensions are
// accepted.
func (s *Service) SaveMusicFile(originalName string, src io.Reader, maxBytes int64) (string, int64, error) {
	if maxBytes <= 0 || maxBytes > MaxMusicFileBytes {
		maxBytes = MaxMusicFileBytes
	}
	dir, err := s.musicDirectory(true)
	if err != nil {
		return "", 0, err
	}
	return saveStoredFile(dir, originalName, musicExtensions, maxBytes, ErrInvalidMusic, ErrMusicTooLarge, "muziek", "audiobestand", src)
}

// OpenMusicFile opens a stored audio file safely below the media root in muziek/.
func (s *Service) OpenMusicFile(filename string) (*os.File, os.FileInfo, error) {
	if _, err := validateMusicFilename(filename); err != nil {
		return nil, nil, err
	}
	dir, err := s.musicDirectory(false)
	if err != nil {
		return nil, nil, err
	}
	return openStoredFile(dir, filename, ErrInvalidMusic)
}

// DeleteMusicFile removes a stored audio file. A missing file is treated as
// already deleted.
func (s *Service) DeleteMusicFile(filename string) error {
	if filename == "" {
		return nil
	}
	if _, err := validateMusicFilename(filename); err != nil {
		return err
	}
	dir, err := s.musicDirectory(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return deleteStoredFile(dir, filename, ErrInvalidMusic)
}
