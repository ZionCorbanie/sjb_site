package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// BromtolsDirectory is the reserved top-level directory below MEDIA_ROOT
	// containing the published Bromtol PDFs and their generated thumbnails.
	BromtolsDirectory = "bromtols"

	// MaxBromtolPDFBytes is the maximum accepted Bromtol PDF upload size.
	MaxBromtolPDFBytes int64 = 512 << 20
)

var (
	ErrInvalidPDF  = errors.New("ongeldig pdf-bestand")
	ErrPDFTooLarge = errors.New("pdf-bestand is te groot")
)

// BromtolThumbnailName derives a stable, filesystem-safe JPEG filename for a
// Bromtol PDF's first-page thumbnail.
func BromtolThumbnailName(pdfFilename string) string {
	sum := sha256.Sum256([]byte("bromtol:" + pdfFilename))
	return hex.EncodeToString(sum[:16]) + ".jpg"
}

func (s *Service) bromtolsDirectory(create bool) (string, error) {
	realRoot, err := s.realRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(realRoot, BromtolsDirectory)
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
		return "", fmt.Errorf("%w: %s is geen veilige map", ErrInvalidPath, BromtolsDirectory)
	}
	return dir, nil
}

func (s *Service) bromtolThumbnailsDirectory(bromtolsDir string, create bool) (string, error) {
	dir := filepath.Join(bromtolsDir, ThumbnailsDirectory)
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
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%w: %s/%s is geen veilige map", ErrInvalidPath, BromtolsDirectory, ThumbnailsDirectory)
	}
	return dir, nil
}

func validateBromtolPDFName(filename string) error {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) ||
		strings.HasPrefix(filename, ".") || strings.ContainsRune(filename, '\x00') ||
		!strings.EqualFold(filepath.Ext(filename), ".pdf") {
		return ErrInvalidPDF
	}
	return nil
}

func validateBromtolThumbnailName(filename string) error {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) ||
		strings.HasPrefix(filename, ".") || strings.ContainsRune(filename, '\x00') ||
		!strings.EqualFold(filepath.Ext(filename), ".jpg") {
		return ErrInvalidPDF
	}
	return nil
}

func bromtolSlug(originalName string) string {
	name := path.Base(strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/"))
	name = strings.TrimSuffix(name, path.Ext(name))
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
		return "bromtol"
	}
	return slug
}

func randomBromtolSuffix() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// SaveBromtolPDF validates and stores a PDF below MEDIA_ROOT/bromtols/. Only
// files starting with the %PDF- signature are accepted. Existing files are
// never overwritten.
func (s *Service) SaveBromtolPDF(originalName string, src io.Reader, maxBytes int64) (string, error) {
	if src == nil {
		return "", ErrInvalidPDF
	}
	cleanOriginal := strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/")
	if !strings.EqualFold(path.Ext(cleanOriginal), ".pdf") {
		return "", ErrInvalidPDF
	}
	if maxBytes <= 0 || maxBytes > MaxBromtolPDFBytes {
		maxBytes = MaxBromtolPDFBytes
	}
	dir, err := s.bromtolsDirectory(true)
	if err != nil {
		return "", err
	}
	slug := bromtolSlug(cleanOriginal)

	var destination *os.File
	var filename string
	for attempt := 0; attempt < 5; attempt++ {
		suffix, err := randomBromtolSuffix()
		if err != nil {
			return "", err
		}
		filename = slug + "-" + suffix + ".pdf"
		file, openErr := os.OpenFile(filepath.Join(dir, filename), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(openErr, os.ErrExist) {
			continue
		}
		if openErr != nil {
			return "", openErr
		}
		destination = file
		break
	}
	if destination == nil {
		return "", errors.New("kon geen unieke bestandsnaam voor de pdf maken")
	}

	pathOnDisk := filepath.Join(dir, filename)
	success := false
	defer func() {
		if !success {
			_ = destination.Close()
			_ = os.Remove(pathOnDisk)
		}
	}()

	header := make([]byte, 5)
	n, readErr := io.ReadFull(src, header)
	if readErr != nil || string(header[:n]) != "%PDF-" {
		return "", ErrInvalidPDF
	}
	if _, err := destination.Write(header[:n]); err != nil {
		return "", err
	}
	copied, copyErr := io.Copy(destination, io.LimitReader(src, maxBytes-int64(n)+1))
	if copyErr != nil {
		return "", copyErr
	}
	if int64(n)+copied > maxBytes {
		return "", ErrPDFTooLarge
	}
	if err := destination.Close(); err != nil {
		return "", err
	}
	success = true
	return filename, nil
}

func (s *Service) bromtolPDFPath(filename string) (string, string, error) {
	if err := validateBromtolPDFName(filename); err != nil {
		return "", "", err
	}
	dir, err := s.bromtolsDirectory(false)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(dir, filename), dir, nil
}

// OpenBromtolPDF opens a stored Bromtol PDF safely below the reserved
// bromtols directory.
func (s *Service) OpenBromtolPDF(filename string) (*os.File, os.FileInfo, error) {
	pathOnDisk, _, err := s.bromtolPDFPath(filename)
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Lstat(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, ErrInvalidPDF
	}
	realFile, err := filepath.EvalSymlinks(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if realFile != pathOnDisk {
		return nil, nil, ErrInvalidPDF
	}
	file, err := os.Open(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

// DeleteBromtolPDF removes a stored Bromtol PDF. A missing file is treated as
// already deleted.
func (s *Service) DeleteBromtolPDF(filename string) error {
	pathOnDisk, _, err := s.bromtolPDFPath(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	info, err := os.Lstat(pathOnDisk)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidPDF
	}
	return os.Remove(pathOnDisk)
}

// PDFThumbnailer renders the first page of a PDF to a JPEG file.
type PDFThumbnailer interface {
	Thumbnail(ctx context.Context, pdfPath string, outputPath string) error
}

// PDPopplerThumbnailer uses pdftoppm from poppler-utils to render a vertical
// JPEG thumbnail of the first PDF page.
type PDPopplerThumbnailer struct {
	Binary  string
	MaxSize int
	Timeout time.Duration
}

func NewPDPopplerThumbnailer() *PDPopplerThumbnailer {
	return &PDPopplerThumbnailer{
		Binary:  "pdftoppm",
		MaxSize: 1600,
		Timeout: 2 * time.Minute,
	}
}

func (p *PDPopplerThumbnailer) Thumbnail(ctx context.Context, pdfPath string, outputPath string) error {
	if !strings.EqualFold(filepath.Ext(outputPath), ".jpg") {
		return errors.New("pdf-thumbnail moet een .jpg-bestand zijn")
	}
	binary := strings.TrimSpace(p.Binary)
	if binary == "" {
		binary = "pdftoppm"
	}
	maxSize := p.MaxSize
	if maxSize <= 0 {
		maxSize = 1600
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	prefix := strings.TrimSuffix(outputPath, filepath.Ext(outputPath))
	_ = os.Remove(outputPath)
	args := []string{
		"-f", "1",
		"-l", "1",
		"-singlefile",
		"-jpeg",
		"-jpegopt", "quality=88",
		"-scale-to", fmt.Sprintf("%d", maxSize),
		pdfPath,
		prefix,
	}
	cmd := exec.CommandContext(runCtx, binary, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(outputPath)
		return fmt.Errorf("pdftoppm: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		_ = os.Remove(outputPath)
		return fmt.Errorf("pdf-thumbnail: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		_ = os.Remove(outputPath)
		return errors.New("pdf-thumbnail is leeg")
	}
	return nil
}

// GenerateBromtolThumbnail renders and stores the first-page thumbnail for a
// stored Bromtol PDF.
func (s *Service) GenerateBromtolThumbnail(ctx context.Context, pdfFilename string, thumbnailer PDFThumbnailer) (string, error) {
	if thumbnailer == nil {
		return "", errors.New("pdf-thumbnailer ontbreekt")
	}
	pdfPath, bromtolsDir, err := s.bromtolPDFPath(pdfFilename)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(pdfPath)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", ErrInvalidPDF
	}
	thumbDir, err := s.bromtolThumbnailsDirectory(bromtolsDir, true)
	if err != nil {
		return "", err
	}
	thumbnail := BromtolThumbnailName(pdfFilename)
	target := filepath.Join(thumbDir, thumbnail)
	tmpPath := filepath.Join(thumbDir, ".tmp-"+thumbnail)
	_ = os.Remove(tmpPath)
	if err := thumbnailer.Thumbnail(ctx, pdfPath, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	tmpInfo, err := os.Lstat(tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("pdf-thumbnail: %w", err)
	}
	if !tmpInfo.Mode().IsRegular() || tmpInfo.Size() == 0 {
		_ = os.Remove(tmpPath)
		return "", errors.New("pdf-thumbnail is leeg")
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return thumbnail, nil
}

// OpenBromtolThumbnail opens a generated Bromtol thumbnail JPEG safely.
func (s *Service) OpenBromtolThumbnail(filename string) (*os.File, os.FileInfo, error) {
	if err := validateBromtolThumbnailName(filename); err != nil {
		return nil, nil, err
	}
	bromtolsDir, err := s.bromtolsDirectory(false)
	if err != nil {
		return nil, nil, err
	}
	thumbDir, err := s.bromtolThumbnailsDirectory(bromtolsDir, false)
	if err != nil {
		return nil, nil, err
	}
	pathOnDisk := filepath.Join(thumbDir, filename)
	info, err := os.Lstat(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, ErrInvalidPDF
	}
	file, err := os.Open(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

// DeleteBromtolThumbnail removes a generated Bromtol thumbnail. A missing file
// is treated as already deleted.
func (s *Service) DeleteBromtolThumbnail(filename string) error {
	if filename == "" {
		return nil
	}
	if err := validateBromtolThumbnailName(filename); err != nil {
		return err
	}
	bromtolsDir, err := s.bromtolsDirectory(false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	thumbDir, err := s.bromtolThumbnailsDirectory(bromtolsDir, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	pathOnDisk := filepath.Join(thumbDir, filename)
	info, err := os.Lstat(pathOnDisk)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidPDF
	}
	return os.Remove(pathOnDisk)
}
