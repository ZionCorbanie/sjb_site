package media

import (
	"errors"
	"io"
	"os"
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
	return ensureSubdirectory(realRoot, DownloadsDirectory, create, DownloadsDirectory)
}

func validateDownloadFilename(filename string) (string, error) {
	return validateUploadFilename(filename, downloadExtensions, ErrInvalidDownload)
}

// SaveDownloadFile stores an uploaded document below the media root in downloads/
// without overwriting an existing file. Only supported document extensions
// are accepted.
func (s *Service) SaveDownloadFile(originalName string, src io.Reader, maxBytes int64) (string, int64, error) {
	if maxBytes <= 0 || maxBytes > MaxDownloadFileBytes {
		maxBytes = MaxDownloadFileBytes
	}
	dir, err := s.downloadsDirectory(true)
	if err != nil {
		return "", 0, err
	}
	return saveStoredFile(dir, originalName, downloadExtensions, maxBytes, ErrInvalidDownload, ErrDownloadTooLarge, "document", "document", src)
}

// OpenDownloadFile opens a stored downloadable document safely below
// the media root in downloads/.
func (s *Service) OpenDownloadFile(filename string) (*os.File, os.FileInfo, error) {
	if _, err := validateDownloadFilename(filename); err != nil {
		return nil, nil, err
	}
	dir, err := s.downloadsDirectory(false)
	if err != nil {
		return nil, nil, err
	}
	return openStoredFile(dir, filename, ErrInvalidDownload)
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
	return deleteStoredFile(dir, filename, ErrInvalidDownload)
}
