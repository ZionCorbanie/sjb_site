package media

import (
	"archive/zip"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	FileKindImage = "image"
	FileKindVideo = "video"

	// ThumbnailsDirectory is the reserved generated-media directory inside each
	// album directory. It contains thumbnails and the album JSON manifest.
	ThumbnailsDirectory = "thumbnails"

	// MaxZipUploadBytes is the maximum accepted album zip upload size.
	MaxZipUploadBytes int64 = 2 << 30

	// MaxFileUploadBytes is the maximum accepted request size for uploading
	// extra media files into an existing album.
	MaxFileUploadBytes int64 = 2 << 30

	maxArchiveEntries          = 20000
	maxArchiveFileBytes  int64 = 4 << 30
	maxArchiveTotalBytes int64 = 8 << 30
)

var (
	ErrInvalidPath      = errors.New("ongeldige mediamap")
	ErrInvalidFile      = errors.New("ongeldig mediabestand")
	ErrInvalidThumbnail = errors.New("ongeldige thumbnail")
	ErrInvalidArchive   = errors.New("ongeldig zip-bestand")
	ErrUnsafeArchive    = errors.New("onveilig zip-bestand")
	ErrArchiveTooLarge  = errors.New("zip-bestand is te groot")
	ErrArchiveNoMedia   = errors.New("zip bevat geen ondersteunde media")
	ErrDirectoryExists  = errors.New("mediamap bestaat al")
	ErrFileExists       = errors.New("mediabestand bestaat al")
	ErrFileTooLarge     = errors.New("mediabestand is te groot")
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
	Size    int64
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

// UploadFilename validates a filename supplied by a browser upload. Only a
// plain supported media filename is accepted; paths and hidden files are
// rejected.
func UploadFilename(raw string) (string, error) {
	name := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") ||
		strings.Contains(name, "/") || strings.ContainsAny(name, `\`) || strings.ContainsRune(name, '\x00') {
		return "", ErrInvalidFile
	}
	if _, ok := FileKind(name); !ok {
		return "", ErrInvalidFile
	}
	return name, nil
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

// NormalizeDirectory converts a relative (or legacy absolute) path to a clean
// slash-separated directory path relative to the albums directory below
// MEDIA_ROOT.
func (s *Service) NormalizeDirectory(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrInvalidPath
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	if filepath.IsAbs(raw) {
		abs := filepath.Clean(raw)
		albumsBase := filepath.Join(s.root, AlbumsDirectory)
		if rel, err := filepath.Rel(albumsBase, abs); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			raw = filepath.ToSlash(rel)
		} else if rel, err := filepath.Rel(s.root, abs); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			raw = filepath.ToSlash(rel)
			if isReservedLayoutName(strings.SplitN(raw, "/", 2)[0]) {
				return "", ErrInvalidPath
			}
		} else {
			return "", ErrInvalidPath
		}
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
	albumsDir, err := s.albumsBaseDirectory(false)
	if err != nil {
		return "", "", err
	}
	abs := filepath.Join(albumsDir, filepath.FromSlash(rel))
	realDir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", fmt.Errorf("mediamap %q: %w", rel, err)
	}
	if !withinRoot(albumsDir, realDir) {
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
		if strings.HasPrefix(name, ".") || entry.IsDir() || strings.Contains(name, "\\") {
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
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sortFiles(files)
	return files, nil
}

func sortFiles(files []File) {
	sort.SliceStable(files, func(i, j int) bool {
		if !files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].ModTime.After(files[j].ModTime)
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
}

func listFilesRecursive(realDir string) ([]File, error) {
	files := []File{}
	err := filepath.WalkDir(realDir, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if current == realDir {
				return walkErr
			}
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if current == realDir {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ThumbnailsDirectory || strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.Contains(name, "\\") {
			return nil
		}
		kind, ok := FileKind(name)
		if !ok {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(realDir, current)
		if err != nil {
			return nil
		}
		files = append(files, File{
			Name:    filepath.ToSlash(rel),
			Kind:    kind,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sortFiles(files)
	return files, nil
}

// ListFiles returns supported photos and videos inside the album directory
// (including subdirectories), newest first.
func (s *Service) ListFiles(directory string) ([]File, error) {
	realDir, rel, err := s.safeDirectory(directory)
	if err != nil {
		return nil, err
	}
	files, err := listFilesRecursive(realDir)
	if err != nil {
		return nil, fmt.Errorf("mediamap %q: %w", rel, err)
	}
	return files, nil
}

// ListDirectories recursively finds non-hidden directories under the albums
// directory that contain at least one supported photo or video.
func (s *Service) ListDirectories() ([]string, error) {
	albumsDir, err := s.albumsBaseDirectory(false)
	if err != nil {
		return nil, err
	}
	directories := []string{}
	err = filepath.WalkDir(albumsDir, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if current == albumsDir {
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
		if current == albumsDir {
			return nil
		}
		if entry.Name() == ThumbnailsDirectory || strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		files, err := listFilesInDir(current)
		if err != nil {
			return nil
		}
		if len(files) == 0 {
			return nil
		}
		rel, err := filepath.Rel(albumsDir, current)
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
	files, err := listFilesRecursive(realDir)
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

func normalizeRelativeFilename(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, '\x00') {
		return "", ErrInvalidFile
	}
	normalized := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return "", ErrInvalidFile
	}
	for _, segment := range strings.Split(normalized, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", ErrInvalidFile
		}
	}
	clean := path.Clean(normalized)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", ErrInvalidFile
	}
	return clean, nil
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

// ValidateThumbnail checks that filename is an image inside the album
// directory.
func (s *Service) ValidateThumbnail(directory string, filename string) error {
	clean, err := normalizeRelativeFilename(filename)
	if err != nil {
		return ErrInvalidThumbnail
	}
	if _, ok := FileKind(clean); !ok {
		return ErrInvalidThumbnail
	}
	files, err := s.ListFiles(directory)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Name == clean && file.Kind == FileKindImage {
			return nil
		}
	}
	return ErrInvalidThumbnail
}

// OpenFile opens one supported media file inside the album directory.
// Paths outside the media root, symlinks and unsupported files are rejected.
func (s *Service) OpenFile(directory string, filename string) (*os.File, os.FileInfo, error) {
	clean, err := normalizeRelativeFilename(filename)
	if err != nil {
		return nil, nil, ErrInvalidFile
	}
	if _, ok := FileKind(clean); !ok {
		return nil, nil, ErrInvalidFile
	}
	if clean == ThumbnailsDirectory || strings.HasPrefix(clean, ThumbnailsDirectory+"/") {
		return nil, nil, ErrInvalidFile
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return nil, nil, err
	}
	expected := filepath.Join(realDir, filepath.FromSlash(clean))
	if !withinRoot(realDir, expected) || expected == realDir {
		return nil, nil, ErrInvalidFile
	}
	realFile, err := filepath.EvalSymlinks(expected)
	if err != nil {
		return nil, nil, fmt.Errorf("mediabestand: %w", err)
	}
	if realFile != expected {
		return nil, nil, ErrInvalidFile
	}
	info, err := os.Lstat(expected)
	if err != nil {
		return nil, nil, fmt.Errorf("mediabestand: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, ErrInvalidFile
	}
	file, err := os.Open(expected)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

// FileExists reports whether a supported media file exists inside the album
// directory.
func (s *Service) FileExists(directory string, filename string) (bool, error) {
	_, _, err := s.OpenFile(directory, filename)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// SaveUploadedFile stores an uploaded photo or video directly in the album
// directory without overwriting an existing file.
func (s *Service) SaveUploadedFile(directory string, filename string, src io.Reader, maxBytes int64) (int64, error) {
	name, err := UploadFilename(filename)
	if err != nil {
		return 0, err
	}
	if maxBytes <= 0 || maxBytes > MaxFileUploadBytes {
		maxBytes = MaxFileUploadBytes
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return 0, err
	}
	destination := filepath.Join(realDir, name)
	if !withinRoot(realDir, destination) || destination == realDir {
		return 0, ErrInvalidFile
	}
	if _, err := os.Lstat(destination); err == nil {
		return 0, ErrFileExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	dst, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return 0, ErrFileExists
	}
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(dst, io.LimitReader(src, maxBytes+1))
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(destination)
		return 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return 0, closeErr
	}
	if written == 0 {
		_ = os.Remove(destination)
		return 0, ErrInvalidFile
	}
	if written > maxBytes {
		_ = os.Remove(destination)
		return 0, ErrFileTooLarge
	}
	return written, nil
}

// NormalizeMediaFilename cleans and validates a relative media filename
// inside an album directory.
func NormalizeMediaFilename(raw string) (string, error) {
	return normalizeRelativeFilename(raw)
}

// RenameMediaFile renames a supported media file inside an album directory
// without overwriting another file. Nested files keep their subdirectory and
// the file extension must remain the same.
func (s *Service) RenameMediaFile(directory string, filename string, newFilename string) (string, error) {
	oldClean, err := normalizeRelativeFilename(filename)
	if err != nil {
		return "", ErrInvalidFile
	}
	if _, ok := FileKind(oldClean); !ok {
		return "", ErrInvalidFile
	}
	if oldClean == ThumbnailsDirectory || strings.HasPrefix(oldClean, ThumbnailsDirectory+"/") {
		return "", ErrInvalidFile
	}
	newName, err := UploadFilename(newFilename)
	if err != nil {
		return "", ErrInvalidFile
	}
	if !strings.EqualFold(path.Ext(oldClean), path.Ext(newName)) {
		return "", ErrInvalidFile
	}
	if newName == path.Base(oldClean) {
		return oldClean, nil
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return "", err
	}
	oldPath := filepath.Join(realDir, filepath.FromSlash(oldClean))
	if !withinRoot(realDir, oldPath) || oldPath == realDir {
		return "", ErrInvalidFile
	}
	realFile, err := filepath.EvalSymlinks(oldPath)
	if err != nil {
		return "", err
	}
	if realFile != oldPath {
		return "", ErrInvalidFile
	}
	info, err := os.Lstat(oldPath)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", ErrInvalidFile
	}
	destination := filepath.Join(filepath.Dir(oldPath), newName)
	if !withinRoot(realDir, destination) || destination == realDir {
		return "", ErrInvalidFile
	}
	placeholder, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return "", ErrFileExists
	}
	if err != nil {
		return "", err
	}
	if err := placeholder.Close(); err != nil {
		_ = os.Remove(destination)
		return "", err
	}
	if err := os.Rename(oldPath, destination); err != nil {
		_ = os.Remove(destination)
		return "", err
	}
	newClean := newName
	if dir := path.Dir(oldClean); dir != "." {
		newClean = path.Join(dir, newName)
	}
	return newClean, nil
}

// DeleteMediaFile removes one supported media file (including files in nested
// album subdirectories) from the media storage. Symlinks, generated files and
// paths outside the album directory are rejected.
func (s *Service) DeleteMediaFile(directory string, filename string) (string, error) {
	clean, err := normalizeRelativeFilename(filename)
	if err != nil {
		return "", ErrInvalidFile
	}
	if _, ok := FileKind(clean); !ok {
		return "", ErrInvalidFile
	}
	if clean == ThumbnailsDirectory || strings.HasPrefix(clean, ThumbnailsDirectory+"/") {
		return "", ErrInvalidFile
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return "", err
	}
	expected := filepath.Join(realDir, filepath.FromSlash(clean))
	if !withinRoot(realDir, expected) || expected == realDir {
		return "", ErrInvalidFile
	}
	realFile, err := filepath.EvalSymlinks(expected)
	if err != nil {
		return "", err
	}
	if realFile != expected {
		return "", ErrInvalidFile
	}
	info, err := os.Lstat(expected)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", ErrInvalidFile
	}
	if err := os.Remove(expected); err != nil {
		return "", err
	}
	return clean, nil
}

var ErrAlbumDirectoryExists = ErrDirectoryExists

// AlbumDirectorySlug turns an album name into a safe single path segment.
// Only lowercase ASCII letters, digits and single dashes are kept.
func AlbumDirectorySlug(name string) string {
	name = strings.TrimSpace(strings.ToLower(name))
	var builder strings.Builder
	lastDash := false
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			builder.WriteRune(r)
			lastDash = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			lastDash = false
		default:
			if builder.Len() > 0 && !lastDash {
				builder.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		slug = "album"
	}
	if isReservedLayoutName(slug) || slug == ThumbnailsDirectory {
		slug = "album-" + slug
	}
	const maxSlugLength = 80
	if len(slug) > maxSlugLength {
		slug = strings.Trim(slug[:maxSlugLength], "-")
		if slug == "" {
			slug = "album"
		}
	}
	return slug
}

// NextAlbumDirectory returns the first unused top-level directory name below
// albums/ for the given album name, adding a numeric suffix when needed.
func (s *Service) NextAlbumDirectory(name string) (string, error) {
	albumsDir, err := s.albumsBaseDirectory(true)
	if err != nil {
		return "", err
	}
	slug := AlbumDirectorySlug(name)
	for index := 0; index < 10000; index++ {
		candidate := slug
		if index > 0 {
			candidate = fmt.Sprintf("%s-%d", slug, index+1)
		}
		_, err := os.Lstat(filepath.Join(albumsDir, candidate))
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", ErrDirectoryExists
}

// CreateAlbumDirectory creates a new empty top-level album directory below
// albums/ and returns its relative name.
func (s *Service) CreateAlbumDirectory(name string) (string, error) {
	rel, err := s.NextAlbumDirectory(name)
	if err != nil {
		return "", err
	}
	albumsDir, err := s.albumsBaseDirectory(true)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(filepath.Join(albumsDir, filepath.FromSlash(rel)), 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", ErrDirectoryExists
		}
		return "", err
	}
	return rel, nil
}

// DeleteAlbumDirectory permanently removes an album directory (including its
// files and generated thumbnails). Missing directories are ignored.
func (s *Service) DeleteAlbumDirectory(directory string) error {
	rel, err := s.NormalizeDirectory(directory)
	if err != nil {
		return err
	}
	albumsDir, err := s.albumsBaseDirectory(false)
	if err != nil {
		return err
	}
	current := albumsDir
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return ErrInvalidPath
		}
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
		if statErr != nil {
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrInvalidPath
		}
	}
	info, err := os.Lstat(current)
	if err != nil {
		return err
	}
	if !info.IsDir() || !withinRoot(albumsDir, current) || current == albumsDir {
		return ErrInvalidPath
	}
	return os.RemoveAll(current)
}

func (s *Service) checkNewDirectoryTarget(realRoot string, rel string) error {
	parts := strings.Split(rel, "/")
	current := realRoot
	for index, part := range parts {
		next := filepath.Join(current, part)
		info, err := os.Lstat(next)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrInvalidPath
		}
		if index == len(parts)-1 {
			return ErrDirectoryExists
		}
		if !info.IsDir() {
			return ErrInvalidPath
		}
		current = next
	}
	return nil
}

// ValidateNewDirectory checks that the directory is a valid relative path
// under the albums directory and does not exist yet.
func (s *Service) ValidateNewDirectory(raw string) (string, error) {
	rel, err := s.NormalizeDirectory(raw)
	if err != nil {
		return "", err
	}
	if isReservedLayoutName(strings.SplitN(rel, "/", 2)[0]) {
		return "", ErrInvalidPath
	}
	albumsDir, err := s.albumsBaseDirectory(true)
	if err != nil {
		return "", err
	}
	if err := s.checkNewDirectoryTarget(albumsDir, rel); err != nil {
		return "", err
	}
	return rel, nil
}

func (s *Service) createSafeParentDirs(realRoot string, rel string) error {
	parts := strings.Split(rel, "/")
	current := realRoot
	for _, part := range parts[:len(parts)-1] {
		next := filepath.Join(current, part)
		info, err := os.Lstat(next)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(next, 0o755); err != nil {
				return err
			}
			current = next
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return ErrInvalidPath
		}
		current = next
	}
	return nil
}

func cleanArchiveEntryPath(name string) (string, bool, error) {
	if strings.ContainsRune(name, '\x00') {
		return "", false, ErrUnsafeArchive
	}
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return "", false, ErrUnsafeArchive
	}
	clean := path.Clean(normalized)
	if clean == "." {
		return "", true, nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", false, ErrUnsafeArchive
	}
	segments := strings.Split(clean, "/")
	for index, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", false, ErrUnsafeArchive
		}
		if strings.HasPrefix(segment, ".") || (index == 0 && segment == "__MACOSX") {
			return "", true, nil
		}
	}
	return clean, false, nil
}

func extractZipFile(zf *zip.File, destination string, limit int64) (int64, error) {
	src, err := zf.Open()
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidArchive, err)
	}
	defer src.Close()

	dst, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(dst, io.LimitReader(src, limit+1))
	closeErr := dst.Close()
	if copyErr != nil {
		os.Remove(destination)
		return 0, fmt.Errorf("%w: %w", ErrInvalidArchive, copyErr)
	}
	if closeErr != nil {
		os.Remove(destination)
		return 0, closeErr
	}
	if written > limit {
		os.Remove(destination)
		return 0, ErrArchiveTooLarge
	}
	if !zf.Modified.IsZero() {
		if err := os.Chtimes(destination, zf.Modified, zf.Modified); err != nil {
			return 0, err
		}
	}
	return written, nil
}

// ExtractZipAlbum creates a new directory under the media root and extracts a
// zip archive into it. Existing directories are never overwritten; unsafe
// paths, symlinks, duplicates and oversized archives are rejected.
func (s *Service) ExtractZipAlbum(rawDirectory string, archive io.ReaderAt, archiveSize int64) (string, int, error) {
	rel, err := s.ValidateNewDirectory(rawDirectory)
	if err != nil {
		return "", 0, err
	}
	if archive == nil || archiveSize <= 0 || archiveSize > MaxZipUploadBytes {
		if archiveSize > MaxZipUploadBytes {
			return "", 0, ErrArchiveTooLarge
		}
		return "", 0, ErrInvalidArchive
	}
	albumsDir, err := s.albumsBaseDirectory(true)
	if err != nil {
		return "", 0, err
	}
	zipReader, err := zip.NewReader(archive, archiveSize)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %w", ErrInvalidArchive, err)
	}
	if len(zipReader.File) > maxArchiveEntries {
		return "", 0, ErrArchiveTooLarge
	}

	tempDir, err := os.MkdirTemp(albumsDir, ".upload-*")
	if err != nil {
		return "", 0, err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(tempDir)
		}
	}()

	seenFiles := map[string]bool{}
	totalBytes := int64(0)
	mediaCount := 0
	for _, entry := range zipReader.File {
		clean, skip, err := cleanArchiveEntryPath(entry.Name)
		if err != nil {
			return "", 0, err
		}
		if skip {
			continue
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return "", 0, ErrUnsafeArchive
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		if !entry.Mode().IsRegular() {
			return "", 0, ErrUnsafeArchive
		}
		flatName := path.Base(clean)
		if _, ok := FileKind(flatName); !ok {
			continue
		}
		if seenFiles[flatName] {
			return "", 0, fmt.Errorf("%w: dubbele bestandsnaam %q", ErrUnsafeArchive, flatName)
		}
		if entry.UncompressedSize64 > uint64(maxArchiveFileBytes) {
			return "", 0, ErrArchiveTooLarge
		}
		remaining := maxArchiveTotalBytes - totalBytes
		limit := maxArchiveFileBytes
		if remaining < limit {
			limit = remaining
		}
		if limit <= 0 || int64(entry.UncompressedSize64) > limit {
			return "", 0, ErrArchiveTooLarge
		}
		destination := filepath.Join(tempDir, flatName)
		if !withinRoot(tempDir, destination) || destination == tempDir {
			return "", 0, ErrUnsafeArchive
		}
		written, err := extractZipFile(entry, destination, limit)
		if err != nil {
			return "", 0, err
		}
		totalBytes += written
		seenFiles[flatName] = true
		mediaCount++
	}
	if mediaCount == 0 {
		return "", 0, ErrArchiveNoMedia
	}

	if err := s.createSafeParentDirs(albumsDir, rel); err != nil {
		return "", 0, err
	}
	target := filepath.Join(albumsDir, filepath.FromSlash(rel))
	if _, err := os.Lstat(target); err == nil {
		return "", 0, ErrDirectoryExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", 0, err
	}
	if err := os.Rename(tempDir, target); err != nil {
		return "", 0, err
	}
	success = true
	return rel, mediaCount, nil
}
