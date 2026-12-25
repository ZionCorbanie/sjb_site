package handlers

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/uuid"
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
