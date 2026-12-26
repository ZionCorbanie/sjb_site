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

// ensureSubdirectory returns parent/name, optionally creating it, and rejects
// paths that escape parent or resolve through a symlink.
func ensureSubdirectory(parent, name string, create bool, display string) (string, error) {
	dir := filepath.Join(parent, name)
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
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() || !withinRoot(parent, dir) {
		if display == "" {
			display = name
		}
		return "", fmt.Errorf("%w: %s is geen veilige map", ErrInvalidPath, display)
	}
	return dir, nil
}

func validateUploadFilename(filename string, allowed map[string]bool, invalidErr error) (string, error) {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) ||
		strings.HasPrefix(filename, ".") || strings.ContainsRune(filename, '\x00') {
		return "", invalidErr
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if !allowed[ext] {
		return "", invalidErr
	}
	return ext, nil
}

func randomFileSuffix() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func fileSlug(originalName, fallback string) string {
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
		return fallback
	}
	return slug
}

func openUniqueFile(dir, slug, ext, kind string) (*os.File, string, error) {
	for attempt := 0; attempt < 5; attempt++ {
		suffix, err := randomFileSuffix()
		if err != nil {
			return nil, "", err
		}
		filename := slug + "-" + suffix + ext
		file, openErr := os.OpenFile(filepath.Join(dir, filename), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(openErr, os.ErrExist) {
			continue
		}
		if openErr != nil {
			return nil, "", openErr
		}
		return file, filename, nil
	}
	return nil, "", fmt.Errorf("kon geen unieke bestandsnaam voor het %s maken", kind)
}

func saveStoredFile(dir, originalName string, allowed map[string]bool, maxBytes int64, invalidErr, tooLargeErr error, fallbackSlug, kind string, src io.Reader) (string, int64, error) {
	if src == nil {
		return "", 0, invalidErr
	}
	cleanOriginal := strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/")
	baseName := filepath.Base(cleanOriginal)
	ext, err := validateUploadFilename(baseName, allowed, invalidErr)
	if err != nil {
		return "", 0, err
	}
	destination, filename, err := openUniqueFile(dir, fileSlug(baseName, fallbackSlug), ext, kind)
	if err != nil {
		return "", 0, err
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
		return "", 0, invalidErr
	}
	if written > maxBytes {
		return "", 0, tooLargeErr
	}
	if err := destination.Close(); err != nil {
		return "", 0, err
	}
	success = true
	return filename, written, nil
}

func openStoredFile(dir, filename string, invalidErr error) (*os.File, os.FileInfo, error) {
	pathOnDisk := filepath.Join(dir, filename)
	info, err := os.Lstat(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, invalidErr
	}
	realFile, err := filepath.EvalSymlinks(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	if realFile != pathOnDisk {
		return nil, nil, invalidErr
	}
	file, err := os.Open(pathOnDisk)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

func deleteStoredFile(dir, filename string, invalidErr error) error {
	pathOnDisk := filepath.Join(dir, filename)
	info, err := os.Lstat(pathOnDisk)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return invalidErr
	}
	return os.Remove(pathOnDisk)
}
