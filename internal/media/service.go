package media

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	FileKindImage = "image"
	FileKindVideo = "video"
)

var (
	ErrInvalidPath      = errors.New("ongeldige mediamap")
	ErrInvalidFile      = errors.New("ongeldig mediabestand")
	ErrInvalidThumbnail = errors.New("ongeldige thumbnail")
)

var imageExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
	".webp": true,
	".avif": true,
}

var videoExtensions = map[string]bool{
	".mp4":  true,
	".webm": true,
	".mov":  true,
	".m4v":  true,
	".ogv":  true,
}

// File describes one supported photo or video directly inside an album
// directory.
type File struct {
	Name    string
	Kind    string
	ModTime time.Time
}

// Service gives safe, read-only access to the configured media root, which is
// normally a mounted NAS directory. Album directories and file names are
// always resolved relative to that root and cannot escape it.
type Service struct {
	root string
}

func NewService(root string) (*Service, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("MEDIA_ROOT ontbreekt")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Service{root: filepath.Clean(abs)}, nil
}

func (s *Service) Root() string {
	return s.root
}

// FileKind returns "image" or "video" for supported media extensions.
func FileKind(filename string) (string, bool) {
	ext := strings.ToLower(filepath.Ext(filename))
	if imageExtensions[ext] {
		return FileKindImage, true
	}
	if videoExtensions[ext] {
		return FileKindVideo, true
	}
	return "", false
}

// NormalizeDirectory converts a relative or absolute path under the media
// root to a clean slash-separated path relative to that root.
func (s *Service) NormalizeDirectory(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrInvalidPath
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	if filepath.IsAbs(raw) {
		rel, err := filepath.Rel(s.root, filepath.Clean(raw))
		if err != nil {
			return "", ErrInvalidPath
		}
		raw = filepath.ToSlash(rel)
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", ErrInvalidPath
	}
	return clean, nil
}

func (s *Service) realRoot() (string, error) {
	realRoot, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		return "", fmt.Errorf("mediacatalogus: %w", err)
	}
	info, err := os.Stat(realRoot)
	if err != nil {
		return "", fmt.Errorf("mediacatalogus: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("mediacatalogus: %w", fs.ErrInvalid)
	}
	return realRoot, nil
}

func withinRoot(root string, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *Service) safeDirectory(raw string) (string, string, error) {
	rel, err := s.NormalizeDirectory(raw)
	if err != nil {
		return "", "", err
	}
	realRoot, err := s.realRoot()
	if err != nil {
		return "", "", err
	}
	abs := filepath.Join(s.root, filepath.FromSlash(rel))
	realDir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", fmt.Errorf("mediamap %q: %w", rel, err)
	}
	if !withinRoot(realRoot, realDir) {
		return "", "", ErrInvalidPath
	}
	info, err := os.Stat(realDir)
	if err != nil {
		return "", "", fmt.Errorf("mediamap %q: %w", rel, err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("%w: %q is geen map", ErrInvalidPath, rel)
	}
	return realDir, rel, nil
}

func listFilesInDir(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := make([]File, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.IsDir() {
			continue
		}
		kind, ok := FileKind(name)
		if !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, File{
			Name:    name,
			Kind:    kind,
			ModTime: info.ModTime(),
		})
	}
	sort.SliceStable(files, func(i, j int) bool {
		if !files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].ModTime.After(files[j].ModTime)
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	return files, nil
}

// ListFiles returns supported photos and videos directly inside the album
// directory, newest first.
func (s *Service) ListFiles(directory string) ([]File, error) {
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return nil, err
	}
	files, err := listFilesInDir(realDir)
	if err != nil {
		return nil, fmt.Errorf("mediamap %q: %w", directory, err)
	}
	return files, nil
}

// ListDirectories recursively finds non-hidden directories under the media
// root that contain at least one supported photo or video.
func (s *Service) ListDirectories() ([]string, error) {
	realRoot, err := s.realRoot()
	if err != nil {
		return nil, err
	}
	directories := []string{}
	err = filepath.WalkDir(realRoot, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if current == realRoot {
				return walkErr
			}
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		if current == realRoot {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		files, err := listFilesInDir(current)
		if err != nil {
			return nil
		}
		if len(files) == 0 {
			return nil
		}
		rel, err := filepath.Rel(realRoot, current)
		if err != nil {
			return nil
		}
		directories = append(directories, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("mediacatalogus: %w", err)
	}
	sort.Strings(directories)
	return directories, nil
}

// DirectoryDate returns the modification time of the newest media file in the
// directory, or the directory modification time when it contains no media.
func (s *Service) DirectoryDate(directory string) (time.Time, error) {
	realDir, rel, err := s.safeDirectory(directory)
	if err != nil {
		return time.Time{}, err
	}
	files, err := listFilesInDir(realDir)
	if err != nil {
		return time.Time{}, fmt.Errorf("mediamap %q: %w", rel, err)
	}
	var latest time.Time
	for _, file := range files {
		if latest.IsZero() || file.ModTime.After(latest) {
			latest = file.ModTime
		}
	}
	if !latest.IsZero() {
		return latest, nil
	}
	info, err := os.Stat(realDir)
	if err != nil {
		return time.Time{}, fmt.Errorf("mediamap %q: %w", rel, err)
	}
	return info.ModTime(), nil
}

// PickRandomThumbnail returns a random photo filename from the album
// directory. An empty string is returned when the directory has no photos.
func (s *Service) PickRandomThumbnail(directory string) (string, error) {
	files, err := s.ListFiles(directory)
	if err != nil {
		return "", err
	}
	images := make([]string, 0, len(files))
	for _, file := range files {
		if file.Kind == FileKindImage {
			images = append(images, file.Name)
		}
	}
	if len(images) == 0 {
		return "", nil
	}
	index, err := rand.Int(rand.Reader, big.NewInt(int64(len(images))))
	if err != nil {
		return "", err
	}
	return images[index.Int64()], nil
}

func validFilename(filename string) bool {
	return filename != "" &&
		filename != "." &&
		filename != ".." &&
		!strings.ContainsAny(filename, `/\`)
}

// ValidateThumbnail checks that filename is an image directly inside the album
// directory.
func (s *Service) ValidateThumbnail(directory string, filename string) error {
	if !validFilename(filename) {
		return ErrInvalidThumbnail
	}
	if _, ok := FileKind(filename); !ok {
		return ErrInvalidThumbnail
	}
	files, err := s.ListFiles(directory)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Name == filename && file.Kind == FileKindImage {
			return nil
		}
	}
	return ErrInvalidThumbnail
}

// OpenFile opens one supported media file directly inside the album
// directory. Paths outside the media root, symlinks and unsupported files are
// rejected.
func (s *Service) OpenFile(directory string, filename string) (*os.File, os.FileInfo, error) {
	if !validFilename(filename) {
		return nil, nil, ErrInvalidFile
	}
	if _, ok := FileKind(filename); !ok {
		return nil, nil, ErrInvalidFile
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return nil, nil, err
	}
	realFile := filepath.Join(realDir, filename)
	info, err := os.Lstat(realFile)
	if err != nil {
		return nil, nil, fmt.Errorf("mediabestand: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, ErrInvalidFile
	}
	file, err := os.Open(realFile)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}
