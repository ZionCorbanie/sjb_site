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
	"sort"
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
	Preview   string `json:"preview,omitempty"`
	ModTime   int64  `json:"modified"`
	Size      int64  `json:"size"`
}

func sortManifestItems(items []ManifestItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ModTime != items[j].ModTime {
			return items[i].ModTime > items[j].ModTime
		}
		return strings.ToLower(items[i].Filename) < strings.ToLower(items[j].Filename)
	})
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

// PreviewName derives a stable filename for the downscaled JPEG used in the
// viewer. Keeping the browser rendition well below camera resolution avoids
// excessive decoded-image memory usage for 24MP+ photos.
func PreviewName(filename string) string {
	sum := sha256.Sum256([]byte(filename))
	return hex.EncodeToString(sum[:16]) + "-preview.jpg"
}

// Thumbnailer generates compressed JPEG thumbnails and viewer renditions for
// a photo or video.
type Thumbnailer interface {
	Thumbnail(ctx context.Context, sourcePath string, outputPath string, kind string) error
	Preview(ctx context.Context, sourcePath string, outputPath string, kind string) error
}

// FFmpegThumbnailer uses the ffmpeg binary to decode all supported photo
// formats and to extract a video frame. ffmpeg is installed in the Docker
// images.
type FFmpegThumbnailer struct {
	Binary         string
	MaxSize        int
	PreviewMaxSize int
	Timeout        time.Duration
}

func NewFFmpegThumbnailer() *FFmpegThumbnailer {
	return &FFmpegThumbnailer{
		Binary:         "ffmpeg",
		MaxSize:        640,
		PreviewMaxSize: 2560,
		Timeout:        2 * time.Minute,
	}
}

func (f *FFmpegThumbnailer) Thumbnail(ctx context.Context, sourcePath string, outputPath string, kind string) error {
	maxSize := f.MaxSize
	if maxSize <= 0 {
		maxSize = 640
	}
	return f.render(ctx, sourcePath, outputPath, kind, maxSize, 4)
}

func (f *FFmpegThumbnailer) Preview(ctx context.Context, sourcePath string, outputPath string, kind string) error {
	maxSize := f.PreviewMaxSize
	if maxSize <= 0 {
		maxSize = 2560
	}
	return f.render(ctx, sourcePath, outputPath, kind, maxSize, 3)
}

func (f *FFmpegThumbnailer) render(ctx context.Context, sourcePath string, outputPath string, kind string, maxSize int, quality int) error {
	binary := strings.TrimSpace(f.Binary)
	if binary == "" {
		binary = "ffmpeg"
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
			"-q:v", fmt.Sprintf("%d", quality),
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
		lastErr = fmt.Errorf("ffmpeg media: %w: %s", err, strings.TrimSpace(stderr.String()))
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
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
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

func generatedRenditionReady(path string, sourceModTime time.Time) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && !info.ModTime().Before(sourceModTime)
}

func generateRenditionAtomic(targetPath, tmpPath string, sourceModTime time.Time, force bool, render func(string) error) (bool, error) {
	if !force && generatedRenditionReady(targetPath, sourceModTime) {
		return true, nil
	}
	_ = os.Remove(tmpPath)
	err := render(tmpPath)
	if err == nil {
		info, statErr := os.Lstat(tmpPath)
		switch {
		case statErr != nil:
			err = statErr
		case !info.Mode().IsRegular() || info.Size() == 0:
			err = errors.New("gerenderd mediabestand is leeg")
		default:
			err = os.Rename(tmpPath, targetPath)
		}
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return false, err
	}
	return true, nil
}

func generatedEntryReady(info os.FileInfo, sourceModTime time.Time) bool {
	return info != nil && info.Mode().IsRegular() && info.Size() > 0 && !info.ModTime().Before(sourceModTime)
}

// ProcessAlbumIndex reconciles an album directory with the generated
// thumbnails, viewer previews and JSON manifest. Unchanged media with valid
// renditions are reused from the existing manifest and are not rendered again:
// only new, changed, renamed or incomplete items are processed. Orphaned
// renditions are removed and the manifest is written atomically. It does not
// require the album to have an existing database record, so it can safely run
// in the background after an album is created or uploaded.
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

	existingByName := map[string]ManifestItem{}
	if existingManifest, loadErr := loadManifestFromDir(thumbDir); loadErr == nil {
		for _, item := range existingManifest.Items {
			existingByName[item.Filename] = item
		}
	}
	entryInfos := map[string]os.FileInfo{}
	if entries, readErr := os.ReadDir(thumbDir); readErr == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if info, infoErr := entry.Info(); infoErr == nil {
				entryInfos[entry.Name()] = info
			}
		}
	}

	items := make([]ManifestItem, 0, len(files))
	expectedGenerated := make(map[string]bool, len(files)*2)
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
		sourcePath := filepath.Join(realDir, filepath.FromSlash(file.Name))
		oldItem, hasOld := existingByName[file.Name]
		reused := hasOld && oldItem.Kind == file.Kind && oldItem.ModTime == item.ModTime && oldItem.Size == item.Size
		if reused {
			item.Thumbnail = oldItem.Thumbnail
			item.Preview = oldItem.Preview
			thumbName := ThumbnailName(file.Name)
			if item.Thumbnail != thumbName || !generatedEntryReady(entryInfos[item.Thumbnail], file.ModTime) {
				item.Thumbnail = ""
			}
			if file.Kind == FileKindImage {
				previewName := PreviewName(file.Name)
				if item.Preview != previewName || !generatedEntryReady(entryInfos[item.Preview], file.ModTime) {
					item.Preview = ""
				}
			} else {
				item.Preview = ""
			}
		}

		thumbName := ThumbnailName(file.Name)
		if item.Thumbnail != "" {
			expectedGenerated[item.Thumbnail] = true
		} else {
			thumbPath := filepath.Join(thumbDir, thumbName)
			force := hasOld && !reused
			thumbReady, thumbErr := generateRenditionAtomic(thumbPath, filepath.Join(thumbDir, ".tmp-"+thumbName), file.ModTime, force, func(dst string) error {
				return thumbnailer.Thumbnail(ctx, sourcePath, dst, file.Kind)
			})
			if thumbErr != nil {
				processingErrors = append(processingErrors, fmt.Errorf("%s: thumbnail: %w", file.Name, thumbErr))
				// Keep an older thumbnail as a temporary fallback when regeneration fails.
				thumbReady = generatedRenditionReady(thumbPath, time.Time{})
			}
			if thumbReady {
				item.Thumbnail = thumbName
				expectedGenerated[thumbName] = true
			}
		}

		if file.Kind == FileKindImage {
			previewName := PreviewName(file.Name)
			if item.Preview != "" {
				expectedGenerated[item.Preview] = true
			} else {
				previewPath := filepath.Join(thumbDir, previewName)
				force := hasOld && !reused
				previewReady, previewErr := generateRenditionAtomic(previewPath, filepath.Join(thumbDir, ".tmp-"+previewName), file.ModTime, force, func(dst string) error {
					return thumbnailer.Preview(ctx, sourcePath, dst, file.Kind)
				})
				if previewErr != nil {
					processingErrors = append(processingErrors, fmt.Errorf("%s: weergave: %w", file.Name, previewErr))
					previewReady = generatedRenditionReady(previewPath, time.Time{})
				}
				if previewReady {
					item.Preview = previewName
					expectedGenerated[previewName] = true
				}
			}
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
			if strings.HasSuffix(strings.ToLower(name), ".jpg") && !expectedGenerated[name] {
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

// InvalidateManifest removes the generated manifest so handlers fall back to
// scanning the current directory until the background worker rewrites it.
func (s *Service) InvalidateManifest(directory string) error {
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return err
	}
	thumbDir, err := s.thumbnailDirectory(realDir, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(thumbDir, manifestFilename))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Service) loadManifestForUpdate(directory string) (string, *Manifest, error) {
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return "", nil, err
	}
	thumbDir, err := s.thumbnailDirectory(realDir, false)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	manifest, err := loadManifestFromDir(thumbDir)
	if errors.Is(err, os.ErrNotExist) {
		return thumbDir, nil, nil
	}
	if err != nil {
		return thumbDir, nil, err
	}
	return thumbDir, manifest, nil
}

func removeManifestRendition(thumbDir string, name string) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || !strings.HasSuffix(strings.ToLower(name), ".jpg") {
		return
	}
	_ = os.Remove(filepath.Join(thumbDir, name))
}

// AddManifestFiles appends newly uploaded files to an existing manifest as
// pending entries. Their thumbnails and previews are generated by the
// background worker; existing entries stay untouched.
func (s *Service) AddManifestFiles(directory string, filenames []string) error {
	thumbDir, manifest, err := s.loadManifestForUpdate(directory)
	if err != nil || manifest == nil {
		return err
	}
	existing := make(map[string]bool, len(manifest.Items))
	for _, item := range manifest.Items {
		existing[item.Filename] = true
	}
	changed := false
	for _, raw := range filenames {
		clean, err := normalizeRelativeFilename(raw)
		if err != nil {
			return ErrInvalidFile
		}
		if existing[clean] {
			continue
		}
		kind, ok := FileKind(clean)
		if !ok {
			return ErrInvalidFile
		}
		file, info, err := s.OpenFile(directory, clean)
		if err != nil {
			return err
		}
		file.Close()
		manifest.Items = append(manifest.Items, ManifestItem{
			Filename: clean,
			Kind:     kind,
			ModTime:  info.ModTime().Unix(),
			Size:     info.Size(),
		})
		existing[clean] = true
		changed = true
	}
	if !changed {
		return nil
	}
	sortManifestItems(manifest.Items)
	manifest.GeneratedAt = time.Now().Unix()
	return writeManifestAtomic(thumbDir, manifest)
}

// RemoveManifestFiles removes deleted files and their generated renditions
// from an existing manifest without touching the remaining entries.
func (s *Service) RemoveManifestFiles(directory string, filenames []string) error {
	thumbDir, manifest, err := s.loadManifestForUpdate(directory)
	if err != nil || manifest == nil {
		return err
	}
	removeSet := make(map[string]bool, len(filenames))
	for _, raw := range filenames {
		clean, err := normalizeRelativeFilename(raw)
		if err != nil {
			return ErrInvalidFile
		}
		removeSet[clean] = true
	}
	kept := make([]ManifestItem, 0, len(manifest.Items))
	changed := false
	for _, item := range manifest.Items {
		if removeSet[item.Filename] {
			removeManifestRendition(thumbDir, item.Thumbnail)
			removeManifestRendition(thumbDir, item.Preview)
			changed = true
			continue
		}
		kept = append(kept, item)
	}
	if !changed {
		return nil
	}
	manifest.Items = kept
	manifest.GeneratedAt = time.Now().Unix()
	return writeManifestAtomic(thumbDir, manifest)
}

func moveRenditionFile(thumbDir string, oldName string, newName string) bool {
	if oldName == "" || oldName != filepath.Base(oldName) || strings.ContainsAny(oldName, `/\`) || !strings.HasSuffix(strings.ToLower(oldName), ".jpg") {
		return false
	}
	if newName == "" || newName != filepath.Base(newName) || strings.ContainsAny(newName, `/\`) || !strings.HasSuffix(strings.ToLower(newName), ".jpg") {
		return false
	}
	if oldName == newName {
		return true
	}
	oldPath := filepath.Join(thumbDir, oldName)
	info, err := os.Lstat(oldPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false
	}
	_ = os.Remove(filepath.Join(thumbDir, newName))
	if err := os.Rename(oldPath, filepath.Join(thumbDir, newName)); err != nil {
		return false
	}
	return true
}

// RenameManifestEntry updates a filename in the manifest and moves its
// existing thumbnail/preview files to the hashed names for the new filename.
// It returns true when a rendition still needs to be generated in the
// background (for example when the manifest or a rendition was missing).
func (s *Service) RenameManifestEntry(directory string, oldFilename string, newFilename string) (bool, error) {
	oldClean, err := normalizeRelativeFilename(oldFilename)
	if err != nil {
		return true, ErrInvalidFile
	}
	newClean, err := normalizeRelativeFilename(newFilename)
	if err != nil {
		return true, ErrInvalidFile
	}
	if _, ok := FileKind(oldClean); !ok {
		return true, ErrInvalidFile
	}
	if _, ok := FileKind(newClean); !ok {
		return true, ErrInvalidFile
	}
	thumbDir, manifest, err := s.loadManifestForUpdate(directory)
	if err != nil {
		return true, err
	}
	if manifest == nil {
		return true, nil
	}
	needsProcessing := false
	found := false
	for index := range manifest.Items {
		item := &manifest.Items[index]
		if item.Filename != oldClean {
			continue
		}
		found = true
		item.Filename = newClean
		newThumbName := ThumbnailName(newClean)
		if item.Thumbnail != "" && moveRenditionFile(thumbDir, item.Thumbnail, newThumbName) {
			item.Thumbnail = newThumbName
		} else {
			item.Thumbnail = ""
			needsProcessing = true
		}
		if item.Kind == FileKindImage {
			newPreviewName := PreviewName(newClean)
			if item.Preview != "" && moveRenditionFile(thumbDir, item.Preview, newPreviewName) {
				item.Preview = newPreviewName
			} else {
				item.Preview = ""
				needsProcessing = true
			}
		} else {
			item.Preview = ""
		}
		break
	}
	if !found {
		return true, nil
	}
	sortManifestItems(manifest.Items)
	manifest.GeneratedAt = time.Now().Unix()
	if err := writeManifestAtomic(thumbDir, manifest); err != nil {
		return true, err
	}
	return needsProcessing, nil
}

func loadManifestFromDir(thumbDir string) (*Manifest, error) {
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
	return loadManifestFromDir(thumbDir)
}

// HasRendition reports whether a generated thumbnail or viewer preview exists
// in the album's reserved thumbnails directory.
func (s *Service) HasRendition(directory string, filename string) bool {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) || !strings.HasSuffix(strings.ToLower(filename), ".jpg") {
		return false
	}
	realDir, _, err := s.safeDirectory(directory)
	if err != nil {
		return false
	}
	thumbDir, err := s.thumbnailDirectory(realDir, false)
	if err != nil {
		return false
	}
	info, err := os.Lstat(filepath.Join(thumbDir, filename))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// OpenThumbnail opens a generated JPEG thumbnail or preview from the album's
// reserved thumbnails directory.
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
