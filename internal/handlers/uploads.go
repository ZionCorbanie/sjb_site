package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// SaveUploadedImage stores an uploaded file and removes the previous image when
// it lives in the same upload directory. It returns the new public path and
// whether a new file was saved.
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

	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		return "", false, err
	}

	fileName := fmt.Sprintf("%d%s", uuid.New().ID(), filepath.Ext(header.Filename))
	filePath := filepath.Join(uploadDir, fileName)

	dst, err := os.Create(filePath)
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
	return "/" + filepath.ToSlash(filePath), true, nil
}

func RemoveUploadedImage(imagePath string, uploadDir string) {
	if imagePath == "" {
		return
	}

	clean := strings.TrimPrefix(filepath.ToSlash(imagePath), "/")
	dir := strings.TrimSuffix(filepath.ToSlash(uploadDir), "/")
	if !strings.HasPrefix(clean, dir+"/") {
		return
	}

	if err := os.Remove(clean); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Error deleting file: %s\n", imagePath)
	}
}
