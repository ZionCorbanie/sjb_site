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
	// MaxDownloadFileBytes is the maximum accepted downloadable document size.
	MaxDownloadFileBytes int64 = 512 << 20
)

var (
	ErrInvalidDownload  = errors.New("ongeldig downloadbestand")
	ErrDownloadTooLarge = errors.New("downloadbestand is te groot")
)

var downloadExtensions = map[string]bool{
	".pdf":  true,
	".doc":  true,
	".docx": true,
	".xls":  true,
	".xlsx": true,
	".ppt":  true,
	".pptx": true,
	".odt":  true,
	".ods":  true,
	".odp":  true,
	".rtf":  true,
	".txt":  true,
	".csv":  true,
}

func (s *Service) downloadsDirectory(create bool) (string, error) {
	realRoot, err := s.realRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(realRoot, DownloadsDirectory)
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
		return "", fmt.Errorf("%w: %s is geen veilige map", ErrInvalidPath, DownloadsDirectory)
	}
	return dir, nil
}

func validateDownloadFilename(filename string) (string, error) {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) ||
		strings.HasPrefix(filename, ".") || strings.ContainsRune(filename, '\x00') {
		return "", ErrInvalidDownload
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if !downloadExtensions[ext] {
		return "", ErrInvalidDownload
	}
	return ext, nil
}

func randomDownloadSuffix() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func downloadFileSlug(originalName string) string {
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
		return "document"
	}
	return slug
}

// SaveDownloadFile stores an uploaded document below MEDIA_ROOT/downloads/
// without overwriting an existing file. Only supported document extensions
// are accepted.
func (s *Service) SaveDownloadFile(originalName string, src io.Reader, maxBytes int64) (string, int64, error) {
	if src == nil {
		return "", 0, ErrInvalidDownload
	}
	cleanOriginal := strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/")
	baseName := filepath.Base(cleanOriginal)
	ext, err := validateDownloadFilename(baseName)
	if err != nil {
		return "", 0, err
	}
	if maxBytes <= 0 || maxBytes > MaxDownloadFileBytes {
		maxBytes = MaxDownloadFileBytes
	}
	dir, err := s.downloadsDirectory(true)
	if err != nil {
		return "", 0, err
	}
	slug := downloadFileSlug(baseName)

	var destination *os.File
	var filename string
	for attempt := 0; attempt < 5; attempt++ {
		suffix, err := randomDownloadSuffix()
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
		return "", 0, errors.New("kon geen unieke bestandsnaam voor het document maken")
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
		return "", 0, ErrInvalidDownload
	}
	if written > maxBytes {
		return "", 0, ErrDownloadTooLarge
	}
	if err := destination.Close(); err != nil {
		return "", 0, err
	}
	success = true
	return filename, written, nil
}

// OpenDownloadFile opens a stored downloadable document safely below
// MEDIA_ROOT/downloads/.
func (s *Service) OpenDownloadFile(filename string) (*os.File, os.FileInfo, error) {
	if _, err := validateDownloadFilename(filename); err != nil {
		return nil, nil, err
	}
	dir, err := s.downloadsDirectory(false)
	if err != nil {
		return nil, nil, err
	}
	pathOnDisk := filepath.Join(dir, filename)
	info, err := os.Lstat(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, ErrInvalidDownload
	}
	realFile, err := filepath.EvalSymlinks(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if realFile != pathOnDisk {
		return nil, nil, ErrInvalidDownload
	}
	file, err := os.Open(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

// DeleteDownloadFile removes a stored downloadable document. A missing file is
// treated as already deleted.
func (s *Service) DeleteDownloadFile(filename string) error {
	if filename == "" {
		return nil
	}
	if _, err := validateDownloadFilename(filename); err != nil {
		return err
	}
	dir, err := s.downloadsDirectory(false)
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
		return ErrInvalidDownload
	}
	return os.Remove(pathOnDisk)
}
