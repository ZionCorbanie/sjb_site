package media

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
		"feest":               "feest",
		" feest/2025/ ":       "feest/2025",
		`feest\sub`:           "feest/sub",
		"nested//2024/./gala": "nested/2024/gala",
		filepath.Join(root, AlbumsDirectory, "feest"): "feest",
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
	dir := filepath.Join(root, AlbumsDirectory, "feest")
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
	nestedPhoto := filepath.Join(dir, "sub", "foto.jpg")
	setModTime(t, nestedPhoto, time.Date(2025, 1, 4, 10, 0, 0, 0, time.UTC))

	files, err := service.ListFiles("feest")
	if err != nil {
		t.Fatalf("ListFiles: %v", err)
	}
	if len(files) != 4 {
		t.Fatalf("got %d files, want 4: %+v", len(files), files)
	}
	wantNames := []string{"sub/foto.jpg", "nieuw.png", "clip.mp4", "oud.jpg"}
	wantKinds := []string{FileKindImage, FileKindImage, FileKindVideo, FileKindImage}
	for i := range wantNames {
		if files[i].Name != wantNames[i] || files[i].Kind != wantKinds[i] {
			t.Fatalf("file %d = %+v, want %s (%s)", i, files[i], wantNames[i], wantKinds[i])
		}
	}
}

func TestListDirectoriesFindsMediaDirectoriesAndSkipsHiddenAndEmpty(t *testing.T) {
	service, root := newMediaTestService(t)
	writeTestFile(t, filepath.Join(root, "root.jpg"), "root")
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, "feest", "foto.jpg"), "feest")
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, "nested", "2024", "gala", "clip.webm"), "gala")
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, "leeg", "notitie.txt"), "tekst")
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, ".hidden", "foto.jpg"), "hidden")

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
	dir := filepath.Join(root, AlbumsDirectory, "feest")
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

	emptyDir := filepath.Join(root, AlbumsDirectory, "leeg")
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
	dir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(dir, "a.jpg"), "a")
	writeTestFile(t, filepath.Join(dir, "b.png"), "b")
	writeTestFile(t, filepath.Join(dir, "sub", "nested.png"), "nested")
	writeTestFile(t, filepath.Join(dir, "clip.mp4"), "video")

	images := map[string]bool{"a.jpg": true, "b.png": true, "sub/nested.png": true}
	thumbnail, err := service.PickRandomThumbnail("feest")
	if err != nil {
		t.Fatalf("PickRandomThumbnail: %v", err)
	}
	if !images[thumbnail] {
		t.Fatalf("thumbnail = %q, want one of the photos", thumbnail)
	}
	for _, valid := range []string{"a.jpg", "b.png", "sub/nested.png"} {
		if err := service.ValidateThumbnail("feest", valid); err != nil {
			t.Fatalf("ValidateThumbnail(%q): %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "clip.mp4", "bestaat-niet.jpg", "../a.jpg", "sub/a.jpg", "notitie.txt"} {
		if err := service.ValidateThumbnail("feest", invalid); !errors.Is(err, ErrInvalidThumbnail) {
			t.Fatalf("ValidateThumbnail(%q) = %v, want ErrInvalidThumbnail", invalid, err)
		}
	}

	empty := filepath.Join(root, AlbumsDirectory, "leeg")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if got, err := service.PickRandomThumbnail("leeg"); err != nil || got != "" {
		t.Fatalf("PickRandomThumbnail empty = %q, %v; want empty", got, err)
	}
}

func TestOpenFileRejectsUnsafeAndUnsupportedFiles(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(dir, "foto.jpg"), "jpeg-inhoud")
	writeTestFile(t, filepath.Join(dir, "sub", "genest.png"), "png-inhoud")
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
	nestedFile, _, err := service.OpenFile("feest", "sub/genest.png")
	if err != nil {
		t.Fatalf("OpenFile nested: %v", err)
	}
	nestedContent, err := io.ReadAll(nestedFile)
	nestedFile.Close()
	if err != nil || string(nestedContent) != "png-inhoud" {
		t.Fatalf("nested OpenFile content=%q err=%v", nestedContent, err)
	}

	for _, filename := range []string{"", ".", "..", "../foto.jpg", "sub/../foto.jpg", "/foto.jpg", "notitie.txt", "onbekend.jpg"} {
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
	if err := os.Symlink(outsideDir, filepath.Join(root, AlbumsDirectory, "escape")); err != nil {
		t.Fatalf("dir symlink: %v", err)
	}
	if _, err := service.ListFiles("escape"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("escaped directory ListFiles error = %v, want ErrInvalidPath", err)
	}
	if _, _, err := service.OpenFile("escape", "foto.jpg"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("escaped directory OpenFile error = %v, want ErrInvalidPath", err)
	}
}

func TestEnsureLayoutCreatesSubdirectoriesAndMigratesLegacyAlbums(t *testing.T) {
	service, root := newMediaTestService(t)
	writeTestFile(t, filepath.Join(root, "oud", "foto.jpg"), "oud")
	writeTestFile(t, filepath.Join(root, "2025", "gala", "foto.jpg"), "gala")
	writeTestFile(t, filepath.Join(root, BromtolsDirectory, "bromtol.pdf"), "%PDF-1.4")
	writeTestFile(t, filepath.Join(root, DownloadsDirectory, "document.pdf"), "%PDF-1.4")
	writeTestFile(t, filepath.Join(root, MusicDirectory, "nummer.mp3"), "muziek")
	writeTestFile(t, filepath.Join(root, UploadsDirectory, "user", "profiel.png"), "upload")

	if err := service.EnsureLayout(); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}
	for _, name := range []string{AlbumsDirectory, BromtolsDirectory, DownloadsDirectory, MusicDirectory, UploadsDirectory} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil || !info.IsDir() {
			t.Fatalf("media root directory %q missing: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "oud")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("legacy album directory should be moved into albums/")
	}
	for _, relative := range []string{
		"albums/oud/foto.jpg",
		"albums/2025/gala/foto.jpg",
		"bromtols/bromtol.pdf",
		"downloads/document.pdf",
		"muziek/nummer.mp3",
		"uploads/user/profiel.png",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(relative))); err != nil {
			t.Fatalf("expected layout file %q: %v", relative, err)
		}
	}
	directories, err := service.ListDirectories()
	if err != nil {
		t.Fatalf("ListDirectories after layout: %v", err)
	}
	want := []string{"2025/gala", "oud"}
	if len(directories) != len(want) || directories[0] != want[0] || directories[1] != want[1] {
		t.Fatalf("ListDirectories = %v, want %v", directories, want)
	}
	if err := service.EnsureLayout(); err != nil {
		t.Fatalf("second EnsureLayout should be idempotent: %v", err)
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

type zipTestEntry struct {
	name     string
	content  string
	mode     fs.FileMode
	modified time.Time
}

func makeZipBytes(t *testing.T, entries []zipTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		if entry.mode != 0 {
			header.SetMode(entry.mode)
		}
		if !entry.modified.IsZero() {
			header.Modified = entry.modified
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("zip create %q: %v", entry.name, err)
		}
		if _, err := part.Write([]byte(entry.content)); err != nil {
			t.Fatalf("zip write %q: %v", entry.name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func assertNoUploadTempDirs(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".upload-") {
			t.Fatalf("temporary upload directory left behind: %s", entry.Name())
		}
	}
}

func TestExtractZipAlbumFlattensMediaIntoSingleAlbumDirectory(t *testing.T) {
	service, root := newMediaTestService(t)
	data := makeZipBytes(t, []zipTestEntry{
		{name: "album/", mode: fs.ModeDir | 0o755},
		{name: "album/foto.jpg", content: "foto"},
		{name: "album/sub/clip.mp4", content: "video"},
		{name: "album/sub/extra.png", content: "extra"},
		{name: `album\win\foto2.png`, content: "win"},
		{name: "album/notitie.txt", content: "tekst"},
		{name: "album/.DS_Store", content: "verborgen"},
		{name: "__MACOSX/album/._foto.jpg", content: "mac"},
	})

	directory, mediaCount, err := service.ExtractZipAlbum("feest", bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("ExtractZipAlbum: %v", err)
	}
	if directory != "feest" || mediaCount != 4 {
		t.Fatalf("directory=%q mediaCount=%d, want feest and 4", directory, mediaCount)
	}
	for _, relative := range []string{
		"feest/foto.jpg",
		"feest/clip.mp4",
		"feest/extra.png",
		"feest/foto2.png",
	} {
		if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, filepath.FromSlash(relative))); err != nil {
			t.Fatalf("expected extracted file %q: %v", relative, err)
		}
	}
	for _, relative := range []string{"feest/notitie.txt", "feest/album", "feest/sub", "feest/win"} {
		if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, filepath.FromSlash(relative))); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected extracted path %q", relative)
		}
	}
	files, err := service.ListFiles("feest")
	if err != nil || len(files) != 4 {
		t.Fatalf("ListFiles extracted album = %+v, %v", files, err)
	}
	thumbnail, err := service.PickRandomThumbnail("feest")
	if err != nil {
		t.Fatalf("PickRandomThumbnail: %v", err)
	}
	switch thumbnail {
	case "foto.jpg", "extra.png", "foto2.png":
	default:
		t.Fatalf("unexpected random thumbnail %q", thumbnail)
	}
	if err := service.ValidateThumbnail("feest", "extra.png"); err != nil {
		t.Fatalf("extracted thumbnail validation: %v", err)
	}
	file, _, err := service.OpenFile("feest", "clip.mp4")
	if err != nil {
		t.Fatalf("open extracted file: %v", err)
	}
	content, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(content) != "video" {
		t.Fatalf("extracted content=%q err=%v", content, err)
	}
	assertNoUploadTempDirs(t, filepath.Join(root, AlbumsDirectory))

	// Zip entry timestamps are kept so old uploaded albums keep their date.
	stamp := time.Date(2023, 7, 4, 12, 0, 0, 0, time.UTC)
	datedData := makeZipBytes(t, []zipTestEntry{{name: "oud.jpg", content: "oud", modified: stamp}})
	if _, _, err := service.ExtractZipAlbum("oud", bytes.NewReader(datedData), int64(len(datedData))); err != nil {
		t.Fatalf("dated extraction: %v", err)
	}
	gotDate, err := service.DirectoryDate("oud")
	if err != nil || !gotDate.Equal(stamp) {
		t.Fatalf("extracted media date = %v, %v; want %v", gotDate, err, stamp)
	}
}

func TestExtractZipAlbumRejectsDuplicateFlatFilenames(t *testing.T) {
	service, root := newMediaTestService(t)
	data := makeZipBytes(t, []zipTestEntry{
		{name: "a/foto.jpg", content: "a"},
		{name: "b/foto.jpg", content: "b"},
	})
	if _, _, err := service.ExtractZipAlbum("feest", bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("flat duplicate error = %v, want ErrUnsafeArchive", err)
	}
	if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, "feest")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed flat duplicate extraction should not create directory")
	}
}

func TestAlbumDirectorySlugAndLifecycle(t *testing.T) {
	if got := AlbumDirectorySlug("  Zomerfeest 2026! "); got != "zomerfeest-2026" {
		t.Fatalf("AlbumDirectorySlug = %q", got)
	}
	if got := AlbumDirectorySlug("thumbnails"); got != "album-thumbnails" {
		t.Fatalf("reserved folder slug = %q", got)
	}
	if got := AlbumDirectorySlug("!!!"); got != "album" {
		t.Fatalf("empty slug = %q", got)
	}

	service, root := newMediaTestService(t)
	first, err := service.CreateAlbumDirectory("Feestavond 2026")
	if err != nil || first != "feestavond-2026" {
		t.Fatalf("CreateAlbumDirectory = %q, %v", first, err)
	}
	if info, err := os.Stat(filepath.Join(root, AlbumsDirectory, first)); err != nil || !info.IsDir() {
		t.Fatalf("created album directory missing: %v", err)
	}
	second, err := service.CreateAlbumDirectory("Feestavond 2026")
	if err != nil || second != "feestavond-2026-2" {
		t.Fatalf("duplicate CreateAlbumDirectory = %q, %v", second, err)
	}
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, first, "foto.jpg"), "foto")
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, first, ThumbnailsDirectory, "thumb.jpg"), "thumb")
	if err := service.DeleteAlbumDirectory(first); err != nil {
		t.Fatalf("DeleteAlbumDirectory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, first)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("album directory should be removed with its files")
	}
	if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, second, "foto.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deleting one album should not affect another")
	}
	if err := service.DeleteAlbumDirectory("bestaat-niet"); err != nil {
		t.Fatalf("deleting missing album directory should be a no-op: %v", err)
	}
}

func TestExtractZipAlbumRejectsUnsafeAndInvalidArchives(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(t *testing.T, root string)
		directory string
		entries   []zipTestEntry
		raw       []byte
		wantErr   error
	}{
		{
			name:      "traversal entry",
			directory: "feest",
			entries:   []zipTestEntry{{name: "../evil.jpg", content: "evil"}},
			wantErr:   ErrUnsafeArchive,
		},
		{
			name:      "absolute entry",
			directory: "feest",
			entries:   []zipTestEntry{{name: "/evil.jpg", content: "evil"}},
			wantErr:   ErrUnsafeArchive,
		},
		{
			name:      "symlink entry",
			directory: "feest",
			entries:   []zipTestEntry{{name: "link.jpg", content: "target", mode: fs.ModeSymlink | 0o777}},
			wantErr:   ErrUnsafeArchive,
		},
		{
			name:      "no media",
			directory: "feest",
			entries:   []zipTestEntry{{name: "notitie.txt", content: "tekst"}},
			wantErr:   ErrArchiveNoMedia,
		},
		{
			name:      "duplicate entry",
			directory: "feest",
			entries:   []zipTestEntry{{name: "foto.jpg", content: "a"}, {name: "foto.jpg", content: "b"}},
			wantErr:   ErrUnsafeArchive,
		},
		{
			name:      "invalid zip data",
			directory: "feest",
			raw:       []byte("geen zip"),
			wantErr:   ErrInvalidArchive,
		},
		{
			name:      "invalid target directory",
			directory: "../escape",
			entries:   []zipTestEntry{{name: "foto.jpg", content: "foto"}},
			wantErr:   ErrInvalidPath,
		},
		{
			name: "existing directory",
			setup: func(t *testing.T, root string) {
				writeTestFile(t, filepath.Join(root, AlbumsDirectory, "feest", "bestaand.jpg"), "bestaand")
			},
			directory: "feest",
			entries:   []zipTestEntry{{name: "foto.jpg", content: "foto"}},
			wantErr:   ErrDirectoryExists,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, root := newMediaTestService(t)
			if tc.setup != nil {
				tc.setup(t, root)
			}
			data := tc.raw
			if data == nil {
				data = makeZipBytes(t, tc.entries)
			}
			_, _, err := service.ExtractZipAlbum(tc.directory, bytes.NewReader(data), int64(len(data)))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ExtractZipAlbum error = %v, want %v", err, tc.wantErr)
			}
			if _, statErr := os.Stat(filepath.Join(filepath.Dir(root), "evil.jpg")); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("archive escaped media root")
			}
			if !errors.Is(tc.wantErr, ErrDirectoryExists) {
				if _, statErr := os.Stat(filepath.Join(root, AlbumsDirectory, "feest")); !errors.Is(statErr, fs.ErrNotExist) {
					t.Fatalf("target directory should not be created on failure")
				}
			}
			assertNoUploadTempDirs(t, filepath.Join(root, AlbumsDirectory))
		})
	}

	t.Run("existing directory is untouched", func(t *testing.T) {
		service, root := newMediaTestService(t)
		existing := filepath.Join(root, AlbumsDirectory, "feest", "bestaand.jpg")
		writeTestFile(t, existing, "bestaand")
		data := makeZipBytes(t, []zipTestEntry{{name: "foto.jpg", content: "nieuw"}})
		if _, _, err := service.ExtractZipAlbum("feest", bytes.NewReader(data), int64(len(data))); !errors.Is(err, ErrDirectoryExists) {
			t.Fatalf("error = %v, want ErrDirectoryExists", err)
		}
		content, err := os.ReadFile(existing)
		if err != nil || string(content) != "bestaand" {
			t.Fatalf("existing file changed: %q %v", content, err)
		}
		if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, "feest", "foto.jpg")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("new file must not be extracted into existing directory")
		}
	})

	t.Run("validate new directory", func(t *testing.T) {
		service, root := newMediaTestService(t)
		writeTestFile(t, filepath.Join(root, AlbumsDirectory, "bestaat.jpg"), "x")
		if _, err := service.ValidateNewDirectory("bestaat.jpg"); !errors.Is(err, ErrDirectoryExists) {
			t.Fatalf("existing file target error = %v, want ErrDirectoryExists", err)
		}
		if _, err := service.ValidateNewDirectory("bestaat.jpg/kind"); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("file parent error = %v, want ErrInvalidPath", err)
		}
		if got, err := service.ValidateNewDirectory("nieuw"); err != nil || got != "nieuw" {
			t.Fatalf("ValidateNewDirectory valid = %q, %v", got, err)
		}
	})
}
