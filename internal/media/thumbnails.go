package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	manifestFilename = "manifest.json"
	manifestVersion  = 1
)

// Manifest is the compact JSON index stored in the album's thumbnails
// directory. It lets the site render albums without walking the media
// directory tree on every request.
type Manifest struct {
	Version     int            `json:"version"`
	GeneratedAt int64          `json:"generated_at"`
	Items       []ManifestItem `json:"items"`
}

type ManifestItem struct {
	Filename  string `json:"filename"`
	Kind      string `json:"kind"`
	Thumbnail string `json:"thumbnail,omitempty"`
	ModTime   int64  `json:"modified"`
	Size      int64  `json:"size"`
}

func (m *Manifest) Item(filename string) (ManifestItem, bool) {
	if m == nil {
		return ManifestItem{}, false
	}
	for _, item := range m.Items {
		if item.Filename == filename {
			return item, true
		}
	}
	return ManifestItem{}, false
}

func (m *Manifest) Counts() (photos int, videos int) {
	if m == nil {
		return 0, 0
	}
	for _, item := range m.Items {
		switch item.Kind {
		case FileKindImage:
			photos++
		case FileKindVideo:
			videos++
		}
	}
	return photos, videos
}

func (m *Manifest) LatestModTime() time.Time {
	if m == nil {
		return time.Time{}
	}
	var latest int64
	for _, item := range m.Items {
		if item.ModTime > latest {
			latest = item.ModTime
		}
	}
	if latest == 0 {
		return time.Time{}
	}
	return time.Unix(latest, 0)
}

// ThumbnailName derives a stable, filesystem-safe thumbnail filename from a
// media file's relative path.
func ThumbnailName(filename string) string {
	sum := sha256.Sum256([]byte(filename))
	return hex.EncodeToString(sum[:16]) + ".jpg"
}

// Thumbnailer generates a compressed JPEG preview for a photo or video.
type Thumbnailer interface {
	Thumbnail(ctx context.Context, sourcePath string, outputPath string, kind string) error
}

// FFmpegThumbnailer uses the ffmpeg binary to decode all supported photo
// formats and to extract a video frame. ffmpeg is installed in the Docker
// images.
type FFmpegThumbnailer struct {
	Binary  string
	MaxSize int
	Timeout time.Duration
}

func NewFFmpegThumbnailer() *FFmpegThumbnailer {
	return &FFmpegThumbnailer{
		Binary:  "ffmpeg",
		MaxSize: 640,
		Timeout: 2 * time.Minute,
	}
}

func (f *FFmpegThumbnailer) Thumbnail(ctx context.Context, sourcePath string, outputPath string, kind string) error {
	binary := strings.TrimSpace(f.Binary)
	if binary == "" {
		binary = "ffmpeg"
	}
	maxSize := f.MaxSize
	if maxSize <= 0 {
		maxSize = 640
	}
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	scale := fmt.Sprintf("scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease", maxSize, maxSize)
	attempts := [][]string{{}}
	if kind == FileKindVideo {
		attempts = [][]string{
			{"-ss", "1"},
			{"-ss", "0"},
		}
	}

	var lastErr error
	for _, prefix := range attempts {
		if err := runCtx.Err(); err != nil {
			return err
		}
		_ = os.Remove(outputPath)
		args := []string{"-hide_banner", "-loglevel", "error", "-y"}
		args = append(args, prefix...)
		args = append(args,
			"-i", sourcePath,
			"-frames:v", "1",
			"-vf", scale,
			"-pix_fmt", "yuvj420p",
			"-q:v", "4",
			"-an",
			outputPath,
		)
		cmd := exec.CommandContext(runCtx, binary, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		if err == nil {
			info, statErr := os.Stat(outputPath)
			if statErr == nil && info.Size() > 0 {
				return nil
			}
			if statErr != nil {
				err = statErr
			} else {
				err = errors.New("lege thumbnail")
			}
		}
		lastErr = fmt.Errorf("ffmpeg thumbnail: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return lastErr
}

func (s *Service) thumbnailDirectory(realDir string, create bool) (string, error) {
	dir := filepath.Join(realDir, ThumbnailsDirectory)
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
		return "", fmt.Errorf("%w: %s is geen veilige map", ErrInvalidPath, ThumbnailsDirectory)
	}
	return dir, nil
}

func writeManifestAtomic(thumbDir string, manifest *Manifest) error {
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(thumbDir, ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(thumbDir, manifestFilename)); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// ProcessAlbumIndex checks every photo and video in an album directory,
// generates missing or outdated thumbnails in the reserved thumbnails
// directory, removes orphaned thumbnails and writes the compact JSON manifest.
// It does not require the album to have an existing database record, so it can
// safely run in the background right after an album is saved.
func (s *Service) ProcessAlbumIndex(ctx context.Context, directory string, thumbnailer Thumbnailer) error {
	if thumbnailer == nil {
		return errors.New("thumbnailer ontbreekt")
	}
	realDir, rel, err := s.safeDirectory(directory)
	if err != nil {
		return err
	}
	files, err := listFilesRecursive(realDir)
	if err != nil {
		return fmt.Errorf("mediamap %q: %w", rel, err)
	}
	thumbDir, err := s.thumbnailDirectory(realDir, true)
	if err != nil {
		return err
	}

	items := make([]ManifestItem, 0, len(files))
	expectedThumbnails := make(map[string]bool, len(files))
	var processingErrors []error
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		item := ManifestItem{
			Filename: file.Name,
			Kind:     file.Kind,
			ModTime:  file.ModTime.Unix(),
			Size:     file.Size,
		}
		thumbName := ThumbnailName(file.Name)
		thumbPath := filepath.Join(thumbDir, thumbName)
		sourcePath := filepath.Join(realDir, filepath.FromSlash(file.Name))

		needsThumbnail := true
		if info, statErr := os.Lstat(thumbPath); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			if !info.ModTime().Before(file.ModTime) {
				needsThumbnail = false
			}
		}
		if needsThumbnail {
			tmpPath := filepath.Join(thumbDir, ".tmp-"+thumbName)
			_ = os.Remove(tmpPath)
			thumbErr := thumbnailer.Thumbnail(ctx, sourcePath, tmpPath, file.Kind)
			if thumbErr == nil {
				info, statErr := os.Lstat(tmpPath)
				if statErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
					if statErr != nil {
						thumbErr = statErr
					} else {
						thumbErr = errors.New("thumbnail is leeg")
					}
				} else if renameErr := os.Rename(tmpPath, thumbPath); renameErr != nil {
					thumbErr = renameErr
				}
			}
			if thumbErr != nil {
				_ = os.Remove(tmpPath)
				processingErrors = append(processingErrors, fmt.Errorf("%s: %w", file.Name, thumbErr))
			}
		}
		if info, statErr := os.Lstat(thumbPath); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			item.Thumbnail = thumbName
			expectedThumbnails[thumbName] = true
		}
		items = append(items, item)
	}

	if entries, err := os.ReadDir(thumbDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if name == manifestFilename {
				continue
			}
			if strings.HasPrefix(name, ".tmp-") || strings.HasPrefix(name, ".manifest-") {
				_ = os.Remove(filepath.Join(thumbDir, name))
				continue
			}
			if strings.HasSuffix(strings.ToLower(name), ".jpg") && !expectedThumbnails[name] {
				_ = os.Remove(filepath.Join(thumbDir, name))
			}
		}
	}

	manifest := &Manifest{
		Version:     manifestVersion,
		GeneratedAt: time.Now().Unix(),
		Items:       items,
	}
	if err := writeManifestAtomic(thumbDir, manifest); err != nil {
		processingErrors = append(processingErrors, err)
	}
	return errors.Join(processingErrors...)
}

// LoadManifest reads the generated album manifest without walking the media
// directory tree.
func (s *Service) LoadManifest(directory string) (*Manifest, error) {
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return nil, err
	}
	thumbDir, err := s.thumbnailDirectory(realDir, false)
	if err != nil {
		return nil, err
	}
	manifestPath := filepath.Join(thumbDir, manifestFilename)
	info, err := os.Lstat(manifestPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: manifest is geen bestand", ErrInvalidFile)
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidFile, err)
	}
	if manifest.Version != manifestVersion {
		return nil, fmt.Errorf("%w: onbekende manifestversie", ErrInvalidFile)
	}
	return &manifest, nil
}

// OpenThumbnail opens a generated JPEG thumbnail from the album's reserved
// thumbnails directory.
func (s *Service) OpenThumbnail(directory string, filename string) (*os.File, os.FileInfo, error) {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) || !strings.HasSuffix(strings.ToLower(filename), ".jpg") {
		return nil, nil, ErrInvalidFile
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return nil, nil, err
	}
	thumbDir, err := s.thumbnailDirectory(realDir, false)
	if err != nil {
		return nil, nil, err
	}
	path := filepath.Join(thumbDir, filename)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, fmt.Errorf("thumbnail: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, ErrInvalidFile
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}
