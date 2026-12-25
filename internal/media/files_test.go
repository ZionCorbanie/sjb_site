package media

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadFilenameValidatesPlainSupportedMediaNames(t *testing.T) {
	valid := map[string]string{
		"foto.jpg":         "foto.jpg",
		" feest foto.JPG ": "feest foto.JPG",
		"clip.mp4":         "clip.mp4",
	}
	for input, want := range valid {
		got, err := UploadFilename(input)
		if err != nil || got != want {
			t.Fatalf("UploadFilename(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", ".", "..", ".verborgen.jpg", "../buiten.jpg", `sub\foto.jpg`, "sub/foto.jpg", "notitie.txt", "foto.jpg\x00.png"} {
		if _, err := UploadFilename(input); !errors.Is(err, ErrInvalidFile) {
			t.Fatalf("UploadFilename(%q) error = %v, want ErrInvalidFile", input, err)
		}
	}
}

func TestSaveUploadedFileDeleteMediaFileAndManifestInvalidation(t *testing.T) {
	service, root := newMediaTestService(t)
	albumDir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(albumDir, "thumbnails", manifestFilename), `{}`)

	written, err := service.SaveUploadedFile("feest", "nieuw bestand.jpg", strings.NewReader("foto-inhoud"), 100)
	if err != nil || written != int64(len("foto-inhoud")) {
		t.Fatalf("SaveUploadedFile written=%d err=%v", written, err)
	}
	content, err := os.ReadFile(filepath.Join(albumDir, "nieuw bestand.jpg"))
	if err != nil || string(content) != "foto-inhoud" {
		t.Fatalf("uploaded file content = %q err=%v", content, err)
	}
	exists, err := service.FileExists("feest", "nieuw bestand.jpg")
	if err != nil || !exists {
		t.Fatalf("FileExists existing = %v, %v", exists, err)
	}
	exists, err = service.FileExists("feest", "bestaat-niet.jpg")
	if err != nil || exists {
		t.Fatalf("FileExists missing = %v, %v", exists, err)
	}

	if _, err := service.SaveUploadedFile("feest", "nieuw bestand.jpg", strings.NewReader("overschrijven"), 100); !errors.Is(err, ErrFileExists) {
		t.Fatalf("duplicate upload error = %v, want ErrFileExists", err)
	}
	content, _ = os.ReadFile(filepath.Join(albumDir, "nieuw bestand.jpg"))
	if string(content) != "foto-inhoud" {
		t.Fatalf("duplicate upload must not overwrite existing file")
	}
	if _, err := service.SaveUploadedFile("feest", "te-groot.jpg", strings.NewReader("te groot"), 4); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversized upload error = %v, want ErrFileTooLarge", err)
	}
	if _, err := os.Stat(filepath.Join(albumDir, "te-groot.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("oversized upload should not leave a file")
	}
	if _, err := service.SaveUploadedFile("feest", "notitie.txt", strings.NewReader("tekst"), 100); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("unsupported upload error = %v, want ErrInvalidFile", err)
	}
	if _, err := service.SaveUploadedFile("bestaat-niet", "foto.jpg", strings.NewReader("x"), 100); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing album directory error = %v", err)
	}

	writeTestFile(t, filepath.Join(albumDir, "sub", "genest.png"), "png")
	if err := service.InvalidateManifest("feest"); err != nil {
		t.Fatalf("InvalidateManifest: %v", err)
	}
	if _, err := os.Stat(filepath.Join(albumDir, ThumbnailsDirectory, manifestFilename)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("manifest should be removed")
	}
	if err := service.InvalidateManifest("feest"); err != nil {
		t.Fatalf("InvalidateManifest without manifest: %v", err)
	}

	clean, err := service.DeleteMediaFile("feest", "sub/genest.png")
	if err != nil || clean != "sub/genest.png" {
		t.Fatalf("DeleteMediaFile nested = %q, %v", clean, err)
	}
	if _, err := os.Stat(filepath.Join(albumDir, "sub", "genest.png")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("nested file should be deleted")
	}
	if _, err := os.Stat(filepath.Join(albumDir, "nieuw bestand.jpg")); err != nil {
		t.Fatalf("unrelated file should remain: %v", err)
	}

	outside := filepath.Join(t.TempDir(), "buiten.jpg")
	writeTestFile(t, outside, "buiten")
	if err := os.Symlink(outside, filepath.Join(albumDir, "link.jpg")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	for _, filename := range []string{"notitie.txt", "../buiten.jpg", "thumbnails/thumb.jpg", "link.jpg", "bestaat-niet.jpg"} {
		if _, err := service.DeleteMediaFile("feest", filename); err == nil {
			t.Fatalf("DeleteMediaFile(%q) should fail", filename)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("symlink target must not be deleted: %v", err)
	}
}

func TestRenameMediaFileKeepsSubdirectoryAndNeverOverwrites(t *testing.T) {
	service, root := newMediaTestService(t)
	albumDir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(albumDir, "foto.jpg"), "foto-inhoud")
	writeTestFile(t, filepath.Join(albumDir, "bezet.jpg"), "bezet-inhoud")
	writeTestFile(t, filepath.Join(albumDir, "sub", "genest.png"), "png-inhoud")

	clean, err := service.RenameMediaFile("feest", "foto.jpg", "nieuwe foto.jpg")
	if err != nil || clean != "nieuwe foto.jpg" {
		t.Fatalf("RenameMediaFile = %q, %v", clean, err)
	}
	content, err := os.ReadFile(filepath.Join(albumDir, "nieuwe foto.jpg"))
	if err != nil || string(content) != "foto-inhoud" {
		t.Fatalf("renamed content = %q err=%v", content, err)
	}
	if _, err := os.Stat(filepath.Join(albumDir, "foto.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("old filename should be gone after rename")
	}

	if _, err := service.RenameMediaFile("feest", "nieuwe foto.jpg", "bezet.jpg"); !errors.Is(err, ErrFileExists) {
		t.Fatalf("rename to existing file error = %v, want ErrFileExists", err)
	}
	content, _ = os.ReadFile(filepath.Join(albumDir, "bezet.jpg"))
	if string(content) != "bezet-inhoud" {
		t.Fatalf("rename must not overwrite existing file")
	}

	clean, err = service.RenameMediaFile("feest", "sub/genest.png", "ander.png")
	if err != nil || clean != "sub/ander.png" {
		t.Fatalf("nested rename = %q, %v", clean, err)
	}
	if _, err := os.Stat(filepath.Join(albumDir, "sub", "ander.png")); err != nil {
		t.Fatalf("nested renamed file missing: %v", err)
	}

	for _, tc := range []struct {
		oldName string
		newName string
	}{
		{oldName: "nieuwe foto.jpg", newName: "verkeerd.png"},
		{oldName: "../buiten.jpg", newName: "x.jpg"},
		{oldName: "nieuwe foto.jpg", newName: "../x.jpg"},
		{oldName: "nieuwe foto.jpg", newName: ".verborgen.jpg"},
		{oldName: "notitie.txt", newName: "x.txt"},
		{oldName: ThumbnailsDirectory + "/x.jpg", newName: "y.jpg"},
		{oldName: "bestaat-niet.jpg", newName: "y.jpg"},
	} {
		if _, err := service.RenameMediaFile("feest", tc.oldName, tc.newName); err == nil {
			t.Fatalf("RenameMediaFile(%q, %q) should fail", tc.oldName, tc.newName)
		}
	}
	if _, err := service.RenameMediaFile("feest", "nieuwe foto.jpg", "nieuwe foto.jpg"); err != nil {
		t.Fatalf("same-name rename should be a safe no-op: %v", err)
	}
}
