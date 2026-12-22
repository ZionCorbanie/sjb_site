package media

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setModTime(t *testing.T, path string, stamp time.Time) {
	t.Helper()
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func newMediaTestService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	service, err := NewService(root)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return service, root
}

func TestNewServiceRejectsEmptyRoot(t *testing.T) {
	if _, err := NewService("  "); err == nil {
		t.Fatalf("expected empty root error")
	}
}

func TestNormalizeDirectory(t *testing.T) {
	service, root := newMediaTestService(t)
	valid := map[string]string{
		"feest":                      "feest",
		" feest/2025/ ":              "feest/2025",
		`feest\sub`:                  "feest/sub",
		"nested//2024/./gala":        "nested/2024/gala",
		filepath.Join(root, "feest"): "feest",
	}
	for input, want := range valid {
		got, err := service.NormalizeDirectory(input)
		if err != nil || got != want {
			t.Fatalf("NormalizeDirectory(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", ".", "..", "../outside", "feest/../../outside", filepath.Join(root, "..", "outside")} {
		if got, err := service.NormalizeDirectory(input); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("NormalizeDirectory(%q) = %q, %v; want ErrInvalidPath", input, got, err)
		}
	}
}

func TestFileKind(t *testing.T) {
	cases := map[string]string{
		"foto.JPG":  FileKindImage,
		"foto.jpeg": FileKindImage,
		"foto.png":  FileKindImage,
		"foto.webp": FileKindImage,
		"clip.mp4":  FileKindVideo,
		"clip.WEBM": FileKindVideo,
	}
	for name, want := range cases {
		got, ok := FileKind(name)
		if !ok || got != want {
			t.Fatalf("FileKind(%q) = %q, %v; want %q", name, got, ok, want)
		}
	}
	for _, name := range []string{"tekst.txt", "archief.zip", "geen-extensie", "foto.jpg.exe"} {
		if kind, ok := FileKind(name); ok {
			t.Fatalf("FileKind(%q) unexpectedly returned %q", name, kind)
		}
	}
}

func TestListFilesSortsNewestFirstAndFiltersSupportedFiles(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, "feest")
	oldPhoto := filepath.Join(dir, "oud.jpg")
	video := filepath.Join(dir, "clip.mp4")
	newPhoto := filepath.Join(dir, "nieuw.png")
	writeTestFile(t, oldPhoto, "oud")
	writeTestFile(t, video, "video")
	writeTestFile(t, newPhoto, "nieuw")
	writeTestFile(t, filepath.Join(dir, "notitie.txt"), "tekst")
	writeTestFile(t, filepath.Join(dir, "sub", "foto.jpg"), "sub")
	writeTestFile(t, filepath.Join(dir, ".verborgen.jpg"), "verborgen")

	outside := filepath.Join(t.TempDir(), "buiten.jpg")
	writeTestFile(t, outside, "buiten")
	if err := os.Symlink(outside, filepath.Join(dir, "symlink.jpg")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	setModTime(t, oldPhoto, time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC))
	setModTime(t, video, time.Date(2025, 1, 2, 10, 0, 0, 0, time.UTC))
	setModTime(t, newPhoto, time.Date(2025, 1, 3, 10, 0, 0, 0, time.UTC))

	files, err := service.ListFiles("feest")
	if err != nil {
		t.Fatalf("ListFiles: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("got %d files, want 3: %+v", len(files), files)
	}
	wantNames := []string{"nieuw.png", "clip.mp4", "oud.jpg"}
	wantKinds := []string{FileKindImage, FileKindVideo, FileKindImage}
	for i := range wantNames {
		if files[i].Name != wantNames[i] || files[i].Kind != wantKinds[i] {
			t.Fatalf("file %d = %+v, want %s (%s)", i, files[i], wantNames[i], wantKinds[i])
		}
	}
}

func TestListDirectoriesFindsMediaDirectoriesAndSkipsHiddenAndEmpty(t *testing.T) {
	service, root := newMediaTestService(t)
	writeTestFile(t, filepath.Join(root, "root.jpg"), "root")
	writeTestFile(t, filepath.Join(root, "feest", "foto.jpg"), "feest")
	writeTestFile(t, filepath.Join(root, "nested", "2024", "gala", "clip.webm"), "gala")
	writeTestFile(t, filepath.Join(root, "leeg", "notitie.txt"), "tekst")
	writeTestFile(t, filepath.Join(root, ".hidden", "foto.jpg"), "hidden")

	directories, err := service.ListDirectories()
	if err != nil {
		t.Fatalf("ListDirectories: %v", err)
	}
	want := []string{"feest", "nested/2024/gala"}
	if len(directories) != len(want) {
		t.Fatalf("directories = %v, want %v", directories, want)
	}
	for i := range want {
		if directories[i] != want[i] {
			t.Fatalf("directories = %v, want %v", directories, want)
		}
	}
}

func TestDirectoryDateUsesLatestMediaFile(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, "feest")
	oldPhoto := filepath.Join(dir, "oud.jpg")
	newPhoto := filepath.Join(dir, "nieuw.jpg")
	writeTestFile(t, oldPhoto, "oud")
	writeTestFile(t, newPhoto, "nieuw")
	oldTime := time.Date(2024, 9, 1, 12, 0, 0, 0, time.UTC)
	newTime := time.Date(2025, 3, 15, 20, 0, 0, 0, time.UTC)
	setModTime(t, oldPhoto, oldTime)
	setModTime(t, newPhoto, newTime)

	got, err := service.DirectoryDate("feest")
	if err != nil {
		t.Fatalf("DirectoryDate: %v", err)
	}
	if !got.Equal(newTime) {
		t.Fatalf("DirectoryDate = %v, want %v", got, newTime)
	}

	emptyDir := filepath.Join(root, "leeg")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dirTime := time.Date(2025, 5, 1, 9, 0, 0, 0, time.UTC)
	setModTime(t, emptyDir, dirTime)
	got, err = service.DirectoryDate("leeg")
	if err != nil {
		t.Fatalf("DirectoryDate empty: %v", err)
	}
	if !got.Equal(dirTime) {
		t.Fatalf("DirectoryDate empty = %v, want %v", got, dirTime)
	}

	if _, err := service.DirectoryDate("bestaat-niet"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected not-exist error, got %v", err)
	}
}

func TestPickRandomThumbnailAndValidateThumbnail(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, "feest")
	writeTestFile(t, filepath.Join(dir, "a.jpg"), "a")
	writeTestFile(t, filepath.Join(dir, "b.png"), "b")
	writeTestFile(t, filepath.Join(dir, "clip.mp4"), "video")

	images := map[string]bool{"a.jpg": true, "b.png": true}
	thumbnail, err := service.PickRandomThumbnail("feest")
	if err != nil {
		t.Fatalf("PickRandomThumbnail: %v", err)
	}
	if !images[thumbnail] {
		t.Fatalf("thumbnail = %q, want one of the photos", thumbnail)
	}
	for _, valid := range []string{"a.jpg", "b.png"} {
		if err := service.ValidateThumbnail("feest", valid); err != nil {
			t.Fatalf("ValidateThumbnail(%q): %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "clip.mp4", "bestaat-niet.jpg", "../a.jpg", "sub/a.jpg", "notitie.txt"} {
		if err := service.ValidateThumbnail("feest", invalid); !errors.Is(err, ErrInvalidThumbnail) {
			t.Fatalf("ValidateThumbnail(%q) = %v, want ErrInvalidThumbnail", invalid, err)
		}
	}

	empty := filepath.Join(root, "leeg")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if got, err := service.PickRandomThumbnail("leeg"); err != nil || got != "" {
		t.Fatalf("PickRandomThumbnail empty = %q, %v; want empty", got, err)
	}
}

func TestOpenFileRejectsUnsafeAndUnsupportedFiles(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, "feest")
	writeTestFile(t, filepath.Join(dir, "foto.jpg"), "jpeg-inhoud")
	writeTestFile(t, filepath.Join(dir, "notitie.txt"), "tekst")

	file, info, err := service.OpenFile("feest", "foto.jpg")
	if err != nil {
		t.Fatalf("OpenFile valid: %v", err)
	}
	content, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(content) != "jpeg-inhoud" || info.Name() != "foto.jpg" {
		t.Fatalf("OpenFile content = %q info=%v err=%v", content, info, err)
	}

	for _, filename := range []string{"", ".", "..", "../foto.jpg", "sub/foto.jpg", "notitie.txt", "onbekend.jpg"} {
		if _, _, err := service.OpenFile("feest", filename); err == nil {
			t.Fatalf("OpenFile(%q) should fail", filename)
		}
	}

	outside := filepath.Join(t.TempDir(), "buiten.jpg")
	writeTestFile(t, outside, "buiten")
	if err := os.Symlink(outside, filepath.Join(dir, "link.jpg")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, _, err := service.OpenFile("feest", "link.jpg"); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("symlink OpenFile error = %v, want ErrInvalidFile", err)
	}

	outsideDir := t.TempDir()
	writeTestFile(t, filepath.Join(outsideDir, "foto.jpg"), "buiten")
	if err := os.Symlink(outsideDir, filepath.Join(root, "escape")); err != nil {
		t.Fatalf("dir symlink: %v", err)
	}
	if _, err := service.ListFiles("escape"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("escaped directory ListFiles error = %v, want ErrInvalidPath", err)
	}
	if _, _, err := service.OpenFile("escape", "foto.jpg"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("escaped directory OpenFile error = %v, want ErrInvalidPath", err)
	}
}

func TestListDirectoriesMissingRoot(t *testing.T) {
	service, err := NewService(filepath.Join(t.TempDir(), "bestaat-niet"))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if _, err := service.ListDirectories(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ListDirectories missing root error = %v, want not-exist", err)
	}
}
