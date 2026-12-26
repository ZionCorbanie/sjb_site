package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	stddraw "image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"sjb_site/internal/store"

	"github.com/google/uuid"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	profileImageSize         = 512
	profileImageJPEGQuality  = 85
	maxProfileImageBytes     = 20 << 20
	maxProfileImagePixels    = 50_000_000
	profileImagePublicPrefix = "/static/uploads/user/"
)

var (
	// ErrInvalidProfileImage is returned when an uploaded profile picture
	// cannot be decoded as a supported image format.
	ErrInvalidProfileImage = errors.New("Kies een geldige afbeelding (JPG, PNG, GIF of WebP).")
	// ErrProfileImageTooLarge is returned when an uploaded profile picture
	// exceeds the size or pixel limit.
	ErrProfileImageTooLarge = errors.New("De profielfoto is te groot.")
)

var (
	uploadsRootMu     sync.RWMutex
	uploadsRoot       = "static/uploads"
	legacyUploadsRoot = "static/uploads"
)

// ConfigureUploadsRoot sets the persistent directory for user-uploaded images.
// It is normally MEDIA_ROOT/uploads; the public URL remains /static/uploads/.
func ConfigureUploadsRoot(root string) error {
	root = strings.TrimSpace(root)
	if root == "" {
		return errors.New("uploadmap ontbreekt")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return err
	}
	uploadsRootMu.Lock()
	uploadsRoot = filepath.Clean(abs)
	uploadsRootMu.Unlock()
	return nil
}

// ConfigureLegacyUploadsRoot sets the old upload directory used as read-only
// fallback for files that have not been migrated yet.
func ConfigureLegacyUploadsRoot(root string) error {
	root = strings.TrimSpace(root)
	if root == "" {
		return errors.New("legacy uploadmap ontbreekt")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	uploadsRootMu.Lock()
	legacyUploadsRoot = filepath.Clean(abs)
	uploadsRootMu.Unlock()
	return nil
}

func configuredUploadsRoot() string {
	uploadsRootMu.RLock()
	defer uploadsRootMu.RUnlock()
	return uploadsRoot
}

func legacyUploadsRootDir() string {
	uploadsRootMu.RLock()
	defer uploadsRootMu.RUnlock()
	return legacyUploadsRoot
}

func normalizeUploadCategory(raw string) (string, error) {
	category := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	category = strings.Trim(category, "/")
	category = strings.TrimPrefix(category, "static/uploads/")
	category = strings.TrimPrefix(category, "static/uploads")
	if category == "" {
		return "", nil
	}
	clean := path.Clean(category)
	if clean == "." {
		return "", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || strings.ContainsRune(clean, '\x00') {
		return "", errors.New("ongeldige uploadmap")
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, ".") {
			return "", errors.New("ongeldige uploadmap")
		}
	}
	return clean, nil
}

func withinUploadRoot(root string, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func uploadRootCandidates() []string {
	roots := []string{configuredUploadsRoot(), legacyUploadsRootDir()}
	result := make([]string, 0, len(roots))
	seen := map[string]bool{}
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		abs = filepath.Clean(abs)
		if seen[abs] {
			continue
		}
		seen[abs] = true
		result = append(result, abs)
	}
	return result
}

// SaveUploadedImage stores an uploaded file below the configured uploads root
// and removes the previous image when it lives in the same category. It returns
// the public path (/static/uploads/...) and whether a new file was saved.
// Uploads in the "user" category are processed into square JPEG profile
// pictures; other categories keep their original format.
func SaveUploadedImage(r *http.Request, field string, uploadDir string, oldImage string) (string, bool, error) {
	file, header, err := r.FormFile(field)
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return "", false, nil
		}
		return "", false, err
	}
	defer file.Close()

	if header.Filename == "" {
		return "", false, nil
	}
	category, err := normalizeUploadCategory(uploadDir)
	if err != nil {
		return "", false, err
	}
	dir := configuredUploadsRoot()
	if category != "" {
		dir = filepath.Join(dir, filepath.FromSlash(category))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false, err
	}

	if category == "user" {
		return saveProfileImage(file, header, dir, oldImage, uploadDir)
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if strings.ContainsAny(ext, `/\`) || strings.ContainsRune(ext, '\x00') {
		ext = ""
	}
	fileName := fmt.Sprintf("%d%s", uuid.New().ID(), ext)
	filePath := filepath.Join(dir, fileName)

	dst, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", false, err
	}

	if _, err := io.Copy(dst, file); err != nil {
		dst.Close()
		os.Remove(filePath)
		return "", false, err
	}
	if err := dst.Close(); err != nil {
		os.Remove(filePath)
		return "", false, err
	}

	RemoveUploadedImage(oldImage, uploadDir)
	publicPath := "/static/uploads/" + fileName
	if category != "" {
		publicPath = "/static/uploads/" + path.Join(category, fileName)
	}
	return publicPath, true, nil
}

func saveProfileImage(file io.Reader, header *multipart.FileHeader, dir string, oldImage string, uploadDir string) (string, bool, error) {
	if header.Size > maxProfileImageBytes {
		return "", false, ErrProfileImageTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(file, maxProfileImageBytes+1))
	if err != nil {
		return "", false, err
	}
	if int64(len(data)) > maxProfileImageBytes {
		return "", false, ErrProfileImageTooLarge
	}
	encoded, err := encodeProfileJPEG(data)
	if err != nil {
		return "", false, err
	}
	fileName, err := writeProfileJPEG(dir, encoded)
	if err != nil {
		return "", false, err
	}

	RemoveUploadedImage(oldImage, uploadDir)
	return profileImagePublicPrefix + fileName, true, nil
}

func encodeProfileJPEG(data []byte) ([]byte, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, ErrInvalidProfileImage
	}
	if int64(config.Width)*int64(config.Height) > maxProfileImagePixels {
		return nil, ErrProfileImageTooLarge
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalidProfileImage
	}

	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	side := width
	if height < side {
		side = height
	}
	if side <= 0 {
		return nil, ErrInvalidProfileImage
	}
	offsetX := bounds.Min.X + (width-side)/2
	offsetY := bounds.Min.Y + (height-side)/2
	crop := image.Rect(offsetX, offsetY, offsetX+side, offsetY+side)

	processed := image.NewRGBA(image.Rect(0, 0, profileImageSize, profileImageSize))
	stddraw.Draw(processed, processed.Bounds(), image.White, image.Point{}, stddraw.Src)
	xdraw.CatmullRom.Scale(processed, processed.Bounds(), source, crop, xdraw.Over, nil)

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, processed, &jpeg.Options{Quality: profileImageJPEGQuality}); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

func writeProfileJPEG(dir string, encoded []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	fileName := uuid.NewString() + ".jpg"
	temp, err := os.CreateTemp(dir, ".profile-*.tmp")
	if err != nil {
		return "", err
	}
	tempPath := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := temp.Write(encoded); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tempPath, filepath.Join(dir, fileName)); err != nil {
		return "", err
	}
	cleanup = false
	return fileName, nil
}

// ProfileImageStore is implemented by the user store for the one-time
// migration of existing profile pictures to processed JPEG files.
type ProfileImageStore interface {
	ListUsersWithUploadedProfileImage() ([]store.User, error)
	UpdateUserImage(userID uint, imagePath string) error
}

// MigrateProfileImages converts existing uploaded user profile pictures to
// processed JPEG files below the configured uploads directory and updates
// their stored public paths. Already processed files are left untouched.
func MigrateProfileImages(imageStore ProfileImageStore) error {
	if imageStore == nil {
		return nil
	}
	users, err := imageStore.ListUsersWithUploadedProfileImage()
	if err != nil {
		return err
	}
	var migrationErrors []error
	for _, user := range users {
		newPath, changed, err := migrateProfileImage(user.Image)
		if err != nil {
			migrationErrors = append(migrationErrors, fmt.Errorf("lid %d: %w", user.ID, err))
			continue
		}
		if !changed {
			continue
		}
		if err := imageStore.UpdateUserImage(user.ID, newPath); err != nil {
			RemoveUploadedImage(newPath, "user")
			migrationErrors = append(migrationErrors, fmt.Errorf("lid %d: %w", user.ID, err))
			continue
		}
		RemoveUploadedImage(user.Image, "user")
	}
	return errors.Join(migrationErrors...)
}

func migrateProfileImage(imagePath string) (string, bool, error) {
	const prefix = "static/uploads/"
	clean := strings.TrimPrefix(filepath.ToSlash(imagePath), "/")
	if !strings.HasPrefix(clean, prefix+"user/") {
		return imagePath, false, nil
	}
	relative := path.Clean(strings.TrimPrefix(clean, prefix))
	if !strings.HasPrefix(relative, "user/") || strings.Contains(relative, "..") {
		return imagePath, false, nil
	}
	if isProcessedProfileImagePath(imagePath) {
		if _, found := findUploadedFile(relative); found {
			return imagePath, false, nil
		}
	}
	source, found := findUploadedFile(relative)
	if !found {
		return imagePath, false, nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", false, err
	}
	if len(data) > maxProfileImageBytes {
		return "", false, ErrProfileImageTooLarge
	}
	encoded, err := encodeProfileJPEG(data)
	if err != nil {
		return "", false, err
	}
	fileName, err := writeProfileJPEG(filepath.Join(configuredUploadsRoot(), "user"), encoded)
	if err != nil {
		return "", false, err
	}
	return profileImagePublicPrefix + fileName, true, nil
}

func isProcessedProfileImagePath(imagePath string) bool {
	base := filepath.Base(filepath.ToSlash(imagePath))
	if !strings.HasSuffix(base, ".jpg") {
		return false
	}
	_, err := uuid.Parse(strings.TrimSuffix(base, ".jpg"))
	return err == nil
}

func findUploadedFile(relative string) (string, bool) {
	for _, root := range uploadRootCandidates() {
		target := filepath.Join(root, filepath.FromSlash(relative))
		if !withinUploadRoot(root, target) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil || !withinUploadRoot(root, resolved) {
			continue
		}
		info, err := os.Stat(resolved)
		if err == nil && info.Mode().IsRegular() {
			return resolved, true
		}
	}
	return "", false
}

func RemoveUploadedImage(imagePath string, uploadDir string) {
	if imagePath == "" {
		return
	}
	category, err := normalizeUploadCategory(uploadDir)
	if err != nil {
		return
	}
	clean := strings.TrimPrefix(filepath.ToSlash(imagePath), "/")
	const publicPrefix = "static/uploads/"
	if !strings.HasPrefix(clean, publicPrefix) {
		return
	}
	relative := strings.TrimPrefix(clean, publicPrefix)
	if category != "" && !strings.HasPrefix(relative, category+"/") {
		return
	}
	relative = path.Clean(relative)
	if relative == "." || relative == ".." || strings.HasPrefix(relative, "../") || strings.HasPrefix(relative, "/") || strings.ContainsRune(relative, '\x00') {
		return
	}
	for _, root := range uploadRootCandidates() {
		target := filepath.Join(root, filepath.FromSlash(relative))
		if !withinUploadRoot(root, target) {
			continue
		}
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Printf("Error deleting file: %s\n", imagePath)
		}
	}
}

// MigrateLegacyUploads copies files from the old static/uploads directory into
// the configured uploads root (normally MEDIA_ROOT/uploads). Existing files in
// the destination are never overwritten. The legacy directory stays available
// as a read-only fallback for files that have not been migrated yet.
func MigrateLegacyUploads(legacyDir string) error {
	legacyDir = strings.TrimSpace(legacyDir)
	if legacyDir == "" {
		return nil
	}
	legacyAbs, err := filepath.Abs(legacyDir)
	if err != nil {
		return err
	}
	destinationRoot, err := filepath.Abs(configuredUploadsRoot())
	if err != nil {
		return err
	}
	if filepath.Clean(legacyAbs) == filepath.Clean(destinationRoot) {
		return nil
	}
	info, err := os.Stat(legacyAbs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(legacyAbs, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if current == legacyAbs {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(legacyAbs, current)
		if err != nil {
			return err
		}
		target := filepath.Join(destinationRoot, rel)
		if !withinUploadRoot(destinationRoot, target) {
			return nil
		}
		if _, err := os.Lstat(target); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return copyUploadFile(current, target, entry)
	})
}

func copyUploadFile(source string, destination string, entry fs.DirEntry) error {
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	mode := fs.FileMode(0o644)
	if info, err := entry.Info(); err == nil {
		mode = info.Mode().Perm()
	}
	dst, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		_ = os.Remove(destination)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(destination)
		return err
	}
	return nil
}

// UploadedFileHandler serves uploaded images from the configured uploads root
// under /static/uploads/*, falling back to legacy static/uploads files.
func UploadedFileHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		const prefix = "/static/uploads/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		relative := strings.TrimPrefix(r.URL.Path, prefix)
		if relative == "" || strings.ContainsAny(relative, `\`) || strings.ContainsRune(relative, '\x00') {
			http.NotFound(w, r)
			return
		}
		clean := path.Clean(relative)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			http.NotFound(w, r)
			return
		}
		for _, segment := range strings.Split(clean, "/") {
			if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, ".") {
				http.NotFound(w, r)
				return
			}
		}

		for _, root := range uploadRootCandidates() {
			target := filepath.Join(root, filepath.FromSlash(clean))
			if !withinUploadRoot(root, target) {
				continue
			}
			resolved, err := filepath.EvalSymlinks(target)
			if err != nil || !withinUploadRoot(root, resolved) {
				continue
			}
			info, err := os.Stat(resolved)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			file, err := os.Open(resolved)
			if err != nil {
				continue
			}
			w.Header().Del("Content-Type")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeContent(w, r, info.Name(), info.ModTime(), file)
			file.Close()
			return
		}
		http.NotFound(w, r)
	})
}
