package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configureTestUploadRoots(t *testing.T) (uploadsDir string, legacyDir string) {
	t.Helper()
	temp := t.TempDir()
	uploadsDir = filepath.Join(temp, "uploads")
	legacyDir = filepath.Join(temp, "legacy-uploads")
	if err := ConfigureUploadsRoot(uploadsDir); err != nil {
		t.Fatalf("ConfigureUploadsRoot: %v", err)
	}
	if err := ConfigureLegacyUploadsRoot(legacyDir); err != nil {
		t.Fatalf("ConfigureLegacyUploadsRoot: %v", err)
	}
	t.Cleanup(func() {
		_ = ConfigureUploadsRoot("static/uploads")
		_ = ConfigureLegacyUploadsRoot("static/uploads")
	})
	return uploadsDir, legacyDir
}

func uploadImageRequest(t *testing.T, filename, content string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		t.Fatalf("create image part: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write image part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestSaveAndRemoveUploadedImageUsesMediaUploadsDirectory(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)

	publicPath, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "profielfoto.PNG", "image-bytes"), "image", "user", "")
	if err != nil || !uploaded {
		t.Fatalf("SaveUploadedImage uploaded=%v err=%v", uploaded, err)
	}
	if !strings.HasPrefix(publicPath, "/static/uploads/user/") || !strings.HasSuffix(publicPath, ".png") {
		t.Fatalf("unexpected public path %q", publicPath)
	}
	relative := strings.TrimPrefix(publicPath, "/static/uploads/")
	filePath := filepath.Join(uploadsDir, filepath.FromSlash(relative))
	content, err := os.ReadFile(filePath)
	if err != nil || string(content) != "image-bytes" {
		t.Fatalf("stored upload = %q err=%v", content, err)
	}

	legacyPublic, legacyUploaded, err := SaveUploadedImage(uploadImageRequest(t, "oud.gif", "legacy-category"), "image", "static/uploads/user", "")
	if err != nil || !legacyUploaded || !strings.HasPrefix(legacyPublic, "/static/uploads/user/") {
		t.Fatalf("legacy category save path=%q uploaded=%v err=%v", legacyPublic, legacyUploaded, err)
	}
	RemoveUploadedImage(legacyPublic, "user")
	if _, err := os.Stat(filepath.Join(uploadsDir, "user", filepath.Base(legacyPublic))); !os.IsNotExist(err) {
		t.Fatalf("removed upload should be deleted")
	}

	RemoveUploadedImage(publicPath, "user")
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Fatalf("uploaded file should be deleted")
	}
}

func TestMigrateLegacyUploadsAndServeFallback(t *testing.T) {
	uploadsDir, legacyDir := configureTestUploadRoots(t)
	writeFile := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	writeFile(filepath.Join(legacyDir, "user", "oud.png"), "oud-bestand")
	writeFile(filepath.Join(legacyDir, "posts", "foto.jpg"), "post-bestand")
	writeFile(filepath.Join(uploadsDir, "user", "oud.png"), "nieuwer-bestand")

	if err := MigrateLegacyUploads(legacyDir); err != nil {
		t.Fatalf("MigrateLegacyUploads: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(uploadsDir, "user", "oud.png"))
	if err != nil || string(content) != "nieuwer-bestand" {
		t.Fatalf("migration must not overwrite existing file: %q %v", content, err)
	}
	content, err = os.ReadFile(filepath.Join(uploadsDir, "posts", "foto.jpg"))
	if err != nil || string(content) != "post-bestand" {
		t.Fatalf("migrated file = %q %v", content, err)
	}
	// Re-running migration is safe.
	if err := MigrateLegacyUploads(legacyDir); err != nil {
		t.Fatalf("second MigrateLegacyUploads: %v", err)
	}

	// Files in the new uploads root are served under the public static URL.
	handler := UploadedFileHandler()
	req := httptest.NewRequest(http.MethodGet, "/static/uploads/posts/foto.jpg", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "post-bestand" {
		t.Fatalf("serve migrated file status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("upload Content-Type = %q, want image/jpeg", got)
	}

	// Legacy-only files remain available as fallback.
	writeFile(filepath.Join(legacyDir, "group", "alleen-oud.png"), "alleen-oud")
	fallbackRec := httptest.NewRecorder()
	handler.ServeHTTP(fallbackRec, httptest.NewRequest(http.MethodGet, "/static/uploads/group/alleen-oud.png", nil))
	if fallbackRec.Code != http.StatusOK || fallbackRec.Body.String() != "alleen-oud" {
		t.Fatalf("legacy fallback status=%d body=%q", fallbackRec.Code, fallbackRec.Body.String())
	}

	for _, target := range []string{
		"/static/uploads/../secret.png",
		"/static/uploads/user/../../secret.png",
		"/static/uploads/.verborgen.png",
		"/static/uploads/user/bestaat-niet.png",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d, want 404", target, rec.Code)
		}
	}
}
