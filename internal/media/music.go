package media

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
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
	dir := filepath.Join(realRoot, MusicDirectory)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return "", err
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			return "", err
		}
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() || !withinRoot(realRoot, dir) {
		return "", fmt.Errorf("%w: %s is geen veilige map", ErrInvalidPath, MusicDirectory)
	}
	return dir, nil
}

func validateMusicFilename(filename string) (string, error) {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) ||
		strings.HasPrefix(filename, ".") || strings.ContainsRune(filename, '\x00') {
		return "", ErrInvalidMusic
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if !musicExtensions[ext] {
		return "", ErrInvalidMusic
	}
	return ext, nil
}

func randomMusicSuffix() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func musicFileSlug(originalName string) string {
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/"))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var builder strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
			lastDash = false
		} else if !lastDash && builder.Len() > 0 {
			builder.WriteByte('-')
			lastDash = true
		}
		if builder.Len() >= 80 {
			break
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		return "muziek"
	}
	return slug
}

// SaveMusicFile stores an uploaded audio file below MEDIA_ROOT/muziek/
// without overwriting an existing file. Only supported audio extensions are
// accepted.
func (s *Service) SaveMusicFile(originalName string, src io.Reader, maxBytes int64) (string, int64, error) {
	if src == nil {
		return "", 0, ErrInvalidMusic
	}
	cleanOriginal := strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/")
	baseName := filepath.Base(cleanOriginal)
	ext, err := validateMusicFilename(baseName)
	if err != nil {
		return "", 0, err
	}
	if maxBytes <= 0 || maxBytes > MaxMusicFileBytes {
		maxBytes = MaxMusicFileBytes
	}
	dir, err := s.musicDirectory(true)
	if err != nil {
		return "", 0, err
	}
	slug := musicFileSlug(baseName)

	var destination *os.File
	var filename string
	for attempt := 0; attempt < 5; attempt++ {
		suffix, err := randomMusicSuffix()
		if err != nil {
			return "", 0, err
		}
		filename = slug + "-" + suffix + ext
		file, openErr := os.OpenFile(filepath.Join(dir, filename), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(openErr, os.ErrExist) {
			continue
		}
		if openErr != nil {
			return "", 0, openErr
		}
		destination = file
		break
	}
	if destination == nil {
		return "", 0, errors.New("kon geen unieke bestandsnaam voor het audiobestand maken")
	}

	pathOnDisk := filepath.Join(dir, filename)
	success := false
	defer func() {
		if !success {
			_ = destination.Close()
			_ = os.Remove(pathOnDisk)
		}
	}()
	written, copyErr := io.Copy(destination, io.LimitReader(src, maxBytes+1))
	if copyErr != nil {
		return "", 0, copyErr
	}
	if written == 0 {
		return "", 0, ErrInvalidMusic
	}
	if written > maxBytes {
		return "", 0, ErrMusicTooLarge
	}
	if err := destination.Close(); err != nil {
		return "", 0, err
	}
	success = true
	return filename, written, nil
}

// OpenMusicFile opens a stored audio file safely below MEDIA_ROOT/muziek/.
func (s *Service) OpenMusicFile(filename string) (*os.File, os.FileInfo, error) {
	if _, err := validateMusicFilename(filename); err != nil {
		return nil, nil, err
	}
	dir, err := s.musicDirectory(false)
	if err != nil {
		return nil, nil, err
	}
	pathOnDisk := filepath.Join(dir, filename)
	info, err := os.Lstat(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, ErrInvalidMusic
	}
	realFile, err := filepath.EvalSymlinks(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if realFile != pathOnDisk {
		return nil, nil, ErrInvalidMusic
	}
	file, err := os.Open(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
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
	pathOnDisk := filepath.Join(dir, filename)
	info, err := os.Lstat(pathOnDisk)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidMusic
	}
	return os.Remove(pathOnDisk)
}
