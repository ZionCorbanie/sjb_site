package handlers

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sjb_site/internal/store"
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

func uploadImageRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		t.Fatalf("create image part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write image part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func testImage(t *testing.T, width, height int, c color.Color) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	stddraw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, stddraw.Src)
	return img
}

func testPNGBytes(t *testing.T, width, height int, c color.Color) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(t, width, height, c)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func testJPEGBytes(t *testing.T, width, height int, c color.Color) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, testImage(t, width, height, c), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func testGIFBytes(t *testing.T, width, height int, c color.Color) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gif.Encode(&buf, testImage(t, width, height, c), nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

func TestSaveUploadedProfilePictureProcessesToJPEGInMediaUploadsDirectory(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)

	publicPath, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "profielfoto.PNG", testPNGBytes(t, 1200, 800, color.RGBA{R: 200, G: 30, B: 40, A: 255})), "image", "user", "")
	if err != nil || !uploaded {
		t.Fatalf("SaveUploadedImage uploaded=%v err=%v", uploaded, err)
	}
	if !strings.HasPrefix(publicPath, "/static/uploads/user/") || !strings.HasSuffix(publicPath, ".jpg") {
		t.Fatalf("unexpected public path %q", publicPath)
	}
	relative := strings.TrimPrefix(publicPath, "/static/uploads/")
	filePath := filepath.Join(uploadsDir, filepath.FromSlash(relative))
	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read profile picture: %v", err)
	}
	if len(content) < 2 || content[0] != 0xff || content[1] != 0xd8 {
		t.Fatalf("profile picture should be a JPEG, got prefix %x", content[:min(4, len(content))])
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(content))
	if err != nil || config.Width != profileImageSize || config.Height != profileImageSize {
		t.Fatalf("profile picture config = %+v err=%v, want %dx%d", config, err, profileImageSize, profileImageSize)
	}

	// Replacing a profile picture processes the new upload and removes the old
	// JPEG from the media uploads directory.
	replacementPath, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "nieuw.gif", testGIFBytes(t, 300, 600, color.RGBA{R: 20, G: 120, B: 220, A: 255})), "image", "user", publicPath)
	if err != nil || !uploaded {
		t.Fatalf("replacement uploaded=%v err=%v", uploaded, err)
	}
	if replacementPath == publicPath || !strings.HasSuffix(replacementPath, ".jpg") {
		t.Fatalf("unexpected replacement path %q", replacementPath)
	}
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Fatalf("old profile picture should be removed, stat err=%v", err)
	}
	replacementFile := filepath.Join(uploadsDir, "user", filepath.Base(replacementPath))
	replacementContent, err := os.ReadFile(replacementFile)
	if err != nil {
		t.Fatalf("read replacement profile picture: %v", err)
	}
	replacementConfig, err := jpeg.DecodeConfig(bytes.NewReader(replacementContent))
	if err != nil || replacementConfig.Width != profileImageSize || replacementConfig.Height != profileImageSize {
		t.Fatalf("replacement config = %+v err=%v", replacementConfig, err)
	}

	// The configured media storage also accepts the legacy category notation.
	legacyPublic, legacyUploaded, err := SaveUploadedImage(uploadImageRequest(t, "oud.jpg", testJPEGBytes(t, 400, 300, color.RGBA{R: 10, G: 150, B: 80, A: 255})), "image", "static/uploads/user", "")
	if err != nil || !legacyUploaded || !strings.HasPrefix(legacyPublic, "/static/uploads/user/") || !strings.HasSuffix(legacyPublic, ".jpg") {
		t.Fatalf("legacy category save path=%q uploaded=%v err=%v", legacyPublic, legacyUploaded, err)
	}
	RemoveUploadedImage(legacyPublic, "user")
	if _, err := os.Stat(filepath.Join(uploadsDir, "user", filepath.Base(legacyPublic))); !os.IsNotExist(err) {
		t.Fatalf("removed upload should be deleted")
	}

	RemoveUploadedImage(replacementPath, "user")
	if _, err := os.Stat(replacementFile); !os.IsNotExist(err) {
		t.Fatalf("uploaded file should be deleted")
	}
}

func TestSaveUploadedProfilePictureFlattensTransparencyToWhite(t *testing.T) {
	configureTestUploadRoots(t)
	transparent := image.NewRGBA(image.Rect(0, 0, 100, 100))
	var buf bytes.Buffer
	if err := png.Encode(&buf, transparent); err != nil {
		t.Fatalf("encode transparent png: %v", err)
	}
	publicPath, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "transparant.png", buf.Bytes()), "image", "user", "")
	if err != nil || !uploaded {
		t.Fatalf("SaveUploadedImage uploaded=%v err=%v", uploaded, err)
	}
	defer RemoveUploadedImage(publicPath, "user")

	stored, err := os.ReadFile(filepath.Join(configuredUploadsRoot(), "user", filepath.Base(publicPath)))
	if err != nil {
		t.Fatalf("read stored image: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(stored))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	r, g, b, _ := img.At(profileImageSize/2, profileImageSize/2).RGBA()
	if r < 0xf000 || g < 0xf000 || b < 0xf000 {
		t.Fatalf("transparent pixels should be flattened onto white, got r=%d g=%d b=%d", r, g, b)
	}
}

func TestSaveUploadedProfilePictureRejectsInvalidImageAndKeepsOldFile(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)
	oldRel := "user/oud.jpg"
	oldPath := filepath.Join(uploadsDir, filepath.FromSlash(oldRel))
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte("oude-foto"), 0o644); err != nil {
		t.Fatalf("write old image: %v", err)
	}

	_, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "geen-foto.png", []byte("geen-afbeelding")), "image", "user", "/static/uploads/"+oldRel)
	if uploaded || !errors.Is(err, ErrInvalidProfileImage) {
		t.Fatalf("expected ErrInvalidProfileImage, got uploaded=%v err=%v", uploaded, err)
	}
	if content, err := os.ReadFile(oldPath); err != nil || string(content) != "oude-foto" {
		t.Fatalf("old image should remain after invalid upload: %q %v", content, err)
	}
	entries, err := os.ReadDir(filepath.Join(uploadsDir, "user"))
	if err != nil {
		t.Fatalf("read user upload dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "oud.jpg" {
		t.Fatalf("invalid upload should not create files, entries=%v", entries)
	}
}

func TestSaveUploadedImageProcessesOtherCategoriesToResizedJPEG(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)
	content := testPNGBytes(t, 2000, 1000, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	publicPath, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "promo.PNG", content), "image", "promo", "")
	if err != nil || !uploaded {
		t.Fatalf("SaveUploadedImage uploaded=%v err=%v", uploaded, err)
	}
	if !strings.HasPrefix(publicPath, "/static/uploads/promo/") || !strings.HasSuffix(publicPath, ".jpg") {
		t.Fatalf("unexpected public path %q", publicPath)
	}
	stored, err := os.ReadFile(filepath.Join(uploadsDir, "promo", filepath.Base(publicPath)))
	if err != nil {
		t.Fatalf("read promo image: %v", err)
	}
	if len(stored) < 2 || stored[0] != 0xff || stored[1] != 0xd8 {
		t.Fatalf("processed upload should be a JPEG, got prefix %x", stored[:min(4, len(stored))])
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(stored))
	if err != nil {
		t.Fatalf("decode uploaded JPEG config: %v", err)
	}
	if config.Width != uploadImageMaxDimension || config.Height != 800 {
		t.Fatalf("processed upload dimensions = %dx%d, want %dx800", config.Width, config.Height, uploadImageMaxDimension)
	}
	entries, err := os.ReadDir(filepath.Join(uploadsDir, "promo"))
	if err != nil {
		t.Fatalf("read promo upload dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(publicPath) {
		t.Fatalf("only the processed JPEG should be stored, entries=%v", entries)
	}

	// Replacing removes the previous processed file and keeps the same JPEG-only policy.
	replacement, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "nieuw.gif", testGIFBytes(t, 300, 200, color.RGBA{R: 20, G: 120, B: 220, A: 255})), "image", "promo", publicPath)
	if err != nil || !uploaded || replacement == publicPath || !strings.HasSuffix(replacement, ".jpg") {
		t.Fatalf("replacement path=%q uploaded=%v err=%v", replacement, uploaded, err)
	}
	if _, err := os.Stat(filepath.Join(uploadsDir, "promo", filepath.Base(publicPath))); !os.IsNotExist(err) {
		t.Fatalf("old promo image should be removed, stat err=%v", err)
	}
	replacementContent, err := os.ReadFile(filepath.Join(uploadsDir, "promo", filepath.Base(replacement)))
	if err != nil {
		t.Fatalf("read replacement promo image: %v", err)
	}
	replacementConfig, err := jpeg.DecodeConfig(bytes.NewReader(replacementContent))
	if err != nil || replacementConfig.Width != 300 || replacementConfig.Height != 200 {
		t.Fatalf("small image should keep its dimensions, config=%+v err=%v", replacementConfig, err)
	}
	RemoveUploadedImage(replacement, "promo")
}

func TestSaveUploadedImageFlattensTransparencyToWhite(t *testing.T) {
	configureTestUploadRoots(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 80, 60))); err != nil {
		t.Fatalf("encode transparent png: %v", err)
	}
	publicPath, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "transparant.png", buf.Bytes()), "image", "group", "")
	if err != nil || !uploaded {
		t.Fatalf("SaveUploadedImage uploaded=%v err=%v", uploaded, err)
	}
	defer RemoveUploadedImage(publicPath, "group")

	stored, err := os.ReadFile(filepath.Join(configuredUploadsRoot(), "group", filepath.Base(publicPath)))
	if err != nil {
		t.Fatalf("read stored group image: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(stored))
	if err != nil {
		t.Fatalf("decode group jpeg: %v", err)
	}
	r, g, b, _ := img.At(40, 30).RGBA()
	if r < 0xf000 || g < 0xf000 || b < 0xf000 {
		t.Fatalf("transparent pixels should be flattened onto white, got r=%d g=%d b=%d", r, g, b)
	}
}

func TestSaveUploadedImageRejectsInvalidImageAndKeepsOldFile(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)
	oldRel := "posts/oud.png"
	oldPath := filepath.Join(uploadsDir, filepath.FromSlash(oldRel))
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte("oude-afbeelding"), 0o644); err != nil {
		t.Fatalf("write old image: %v", err)
	}
	_, uploaded, err := SaveUploadedImage(uploadImageRequest(t, "kapot.png", []byte("geen-afbeelding")), "image", "posts", "/static/uploads/"+oldRel)
	if uploaded || !errors.Is(err, ErrInvalidUploadImage) {
		t.Fatalf("expected ErrInvalidUploadImage, got uploaded=%v err=%v", uploaded, err)
	}
	if content, err := os.ReadFile(oldPath); err != nil || string(content) != "oude-afbeelding" {
		t.Fatalf("old image should remain after invalid upload: %q %v", content, err)
	}
	entries, err := os.ReadDir(filepath.Join(uploadsDir, "posts"))
	if err != nil {
		t.Fatalf("read posts upload dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "oud.png" {
		t.Fatalf("invalid upload should not create files, entries=%v", entries)
	}
}

type fakeProfileImageStore struct {
	users     []store.User
	updates   map[uint]string
	updateErr error
}

func (s *fakeProfileImageStore) ListUsersWithUploadedProfileImage() ([]store.User, error) {
	result := make([]store.User, len(s.users))
	copy(result, s.users)
	return result, nil
}

func (s *fakeProfileImageStore) UpdateUserImage(userID uint, imagePath string) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	if s.updates == nil {
		s.updates = make(map[uint]string)
	}
	s.updates[userID] = imagePath
	for i := range s.users {
		if s.users[i].ID == userID {
			s.users[i].Image = imagePath
		}
	}
	return nil
}

func TestMigrateProfileImagesProcessesExistingUploadsToJPEG(t *testing.T) {
	uploadsDir, legacyDir := configureTestUploadRoots(t)
	writeUpload := func(root, name string, content []byte) {
		t.Helper()
		path := filepath.Join(root, "user", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	writeUpload(uploadsDir, "123.png", testPNGBytes(t, 800, 600, color.RGBA{R: 200, G: 30, B: 40, A: 255}))
	writeUpload(legacyDir, "456.gif", testGIFBytes(t, 300, 300, color.RGBA{R: 20, G: 120, B: 220, A: 255}))
	writeUpload(uploadsDir, "789.jpg", testJPEGBytes(t, 640, 480, color.RGBA{R: 10, G: 150, B: 80, A: 255}))

	imageStore := &fakeProfileImageStore{users: []store.User{
		{ID: 7, Image: "/static/uploads/user/123.png"},
		{ID: 8, Image: "/static/uploads/user/456.gif"},
		{ID: 9, Image: "/static/uploads/user/789.jpg"},
	}}
	if err := MigrateProfileImages(imageStore); err != nil {
		t.Fatalf("MigrateProfileImages: %v", err)
	}
	if len(imageStore.updates) != 3 {
		t.Fatalf("updates = %+v, want 3 converted images", imageStore.updates)
	}
	for userID, images := range map[uint]string{
		7: "/static/uploads/user/123.png",
		8: "/static/uploads/user/456.gif",
		9: "/static/uploads/user/789.jpg",
	} {
		newPath := imageStore.updates[userID]
		if !strings.HasPrefix(newPath, "/static/uploads/user/") || !strings.HasSuffix(newPath, ".jpg") {
			t.Fatalf("user %d new path = %q, want jpg in user uploads", userID, newPath)
		}
		newFile := filepath.Join(uploadsDir, "user", filepath.Base(newPath))
		stored, err := os.ReadFile(newFile)
		if err != nil {
			t.Fatalf("read converted image %q: %v", newFile, err)
		}
		config, err := jpeg.DecodeConfig(bytes.NewReader(stored))
		if err != nil || config.Width != profileImageSize || config.Height != profileImageSize {
			t.Fatalf("user %d converted config=%+v err=%v, want %dx%d", userID, config, err, profileImageSize, profileImageSize)
		}
		oldFile := filepath.Join(uploadsDir, "user", filepath.Base(images))
		if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
			t.Fatalf("old image %q should be removed, stat err=%v", oldFile, err)
		}
	}
	if _, err := os.Stat(filepath.Join(legacyDir, "user", "456.gif")); !os.IsNotExist(err) {
		t.Fatalf("legacy source image should be removed after migration, stat err=%v", err)
	}

	// Running again on the processed paths is a no-op.
	firstUpdates := len(imageStore.updates)
	if err := MigrateProfileImages(imageStore); err != nil {
		t.Fatalf("second MigrateProfileImages: %v", err)
	}
	if len(imageStore.updates) != firstUpdates {
		t.Fatalf("already processed profile images should not be converted again: %+v", imageStore.updates)
	}
}

func TestMigrateProfileImagesLeavesInvalidFilesUntouched(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)
	oldPath := filepath.Join(uploadsDir, "user", "kapot.png")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := []byte("geen-afbeelding")
	if err := os.WriteFile(oldPath, content, 0o644); err != nil {
		t.Fatalf("write invalid image: %v", err)
	}
	imageStore := &fakeProfileImageStore{users: []store.User{{ID: 7, Image: "/static/uploads/user/kapot.png"}}}
	err := MigrateProfileImages(imageStore)
	if !errors.Is(err, ErrInvalidProfileImage) {
		t.Fatalf("MigrateProfileImages error = %v, want ErrInvalidProfileImage", err)
	}
	if len(imageStore.updates) != 0 {
		t.Fatalf("invalid image should not update user: %+v", imageStore.updates)
	}
	if stored, err := os.ReadFile(oldPath); err != nil || !bytes.Equal(stored, content) {
		t.Fatalf("invalid source should remain untouched: %q %v", stored, err)
	}
}

func TestMigrateProfileImagesRollsBackWhenDatabaseUpdateFails(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)
	oldPath := filepath.Join(uploadsDir, "user", "123.png")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(oldPath, testPNGBytes(t, 300, 300, color.RGBA{R: 10, G: 20, B: 30, A: 255}), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	imageStore := &fakeProfileImageStore{
		users:     []store.User{{ID: 7, Image: "/static/uploads/user/123.png"}},
		updateErr: errors.New("db kapot"),
	}
	if err := MigrateProfileImages(imageStore); err == nil {
		t.Fatalf("expected database update error")
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("original image should remain after rollback: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(uploadsDir, "user"))
	if err != nil {
		t.Fatalf("read user dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "123.png" {
		t.Fatalf("failed migration should not leave converted files behind, entries=%v", entries)
	}
}

func TestOptimizeUploadedImagesConvertsLargeLegacyPNGAndServesCorrectType(t *testing.T) {
	uploadsDir, _ := configureTestUploadRoots(t)
	legacyPath := filepath.Join(uploadsDir, "promo", "legacy.png")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir promo: %v", err)
	}
	if err := os.WriteFile(legacyPath, testPNGBytes(t, 2400, 1200, color.RGBA{R: 30, G: 100, B: 180, A: 255}), 0o644); err != nil {
		t.Fatalf("write legacy png: %v", err)
	}
	profilePath := filepath.Join(uploadsDir, "user", "legacy.png")
	if err := os.MkdirAll(filepath.Dir(profilePath), 0o755); err != nil {
		t.Fatalf("mkdir user: %v", err)
	}
	profileData := testPNGBytes(t, 2400, 1200, color.RGBA{R: 200, G: 30, B: 40, A: 255})
	if err := os.WriteFile(profilePath, profileData, 0o644); err != nil {
		t.Fatalf("write profile png: %v", err)
	}

	optimized, err := OptimizeUploadedImages()
	if err != nil {
		t.Fatalf("OptimizeUploadedImages: %v", err)
	}
	if optimized != 1 {
		t.Fatalf("optimized = %d, want 1", optimized)
	}
	data, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("read optimized image: %v", err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" || config.Width != 1600 || config.Height != 800 {
		t.Fatalf("optimized config = %+v format=%q err=%v, want 1600x800 jpeg", config, format, err)
	}
	if profileAfter, err := os.ReadFile(profilePath); err != nil || !bytes.Equal(profileAfter, profileData) {
		t.Fatalf("profile upload should be handled by profile migration, not optimized here: %v", err)
	}
	if again, err := OptimizeUploadedImages(); err != nil || again != 0 {
		t.Fatalf("second optimization = %d, %v; want 0, nil", again, err)
	}

	rec := httptest.NewRecorder()
	UploadedFileHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/uploads/promo/legacy.png", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("optimized upload response status=%d Content-Type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=86400" {
		t.Fatalf("Cache-Control = %q, want public, max-age=86400", got)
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
