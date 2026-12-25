package media

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeThumbnailCall struct {
	source string
	output string
	kind   string
	method string
}

type fakeThumbnailer struct {
	mu      sync.Mutex
	calls   []fakeThumbnailCall
	errFor  map[string]error
	started chan string
	block   chan struct{}
}

func (f *fakeThumbnailer) render(ctx context.Context, sourcePath, outputPath, kind, method string) error {
	f.mu.Lock()
	f.calls = append(f.calls, fakeThumbnailCall{source: sourcePath, output: outputPath, kind: kind, method: method})
	f.mu.Unlock()
	if f.started != nil {
		select {
		case f.started <- filepath.Base(sourcePath):
		default:
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := f.errFor[filepath.Base(sourcePath)]; err != nil {
		return err
	}
	prefix := "thumb:"
	if method == "preview" {
		prefix = "preview:"
	}
	return os.WriteFile(outputPath, []byte(prefix+filepath.Base(sourcePath)), 0o644)
}

func (f *fakeThumbnailer) Thumbnail(ctx context.Context, sourcePath, outputPath, kind string) error {
	return f.render(ctx, sourcePath, outputPath, kind, "thumbnail")
}

func (f *fakeThumbnailer) Preview(ctx context.Context, sourcePath, outputPath, kind string) error {
	return f.render(ctx, sourcePath, outputPath, kind, "preview")
}

func (f *fakeThumbnailer) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeThumbnailer) countMethod(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, call := range f.calls {
		if call.method == method {
			count++
		}
	}
	return count
}

func TestProcessAlbumIndexCreatesThumbnailsManifestAndCleansOrphans(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(dir, "foto.jpg"), "foto")
	writeTestFile(t, filepath.Join(dir, "clip.mp4"), "video")
	writeTestFile(t, filepath.Join(dir, "sub", "ander.png"), "png")
	writeTestFile(t, filepath.Join(dir, "notitie.txt"), "tekst")
	writeTestFile(t, filepath.Join(dir, ThumbnailsDirectory, "orphan.jpg"), "oud")
	writeTestFile(t, filepath.Join(dir, ThumbnailsDirectory, "orphan-preview.jpg"), "oud")
	writeTestFile(t, filepath.Join(dir, ThumbnailsDirectory, ".tmp-oud.jpg"), "tmp")
	setModTime(t, filepath.Join(dir, "foto.jpg"), time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	setModTime(t, filepath.Join(dir, "clip.mp4"), time.Date(2025, 1, 2, 12, 0, 0, 0, time.UTC))
	setModTime(t, filepath.Join(dir, "sub", "ander.png"), time.Date(2025, 1, 3, 12, 0, 0, 0, time.UTC))

	thumbnails := &fakeThumbnailer{errFor: map[string]error{}}
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 5 {
		t.Fatalf("thumbnail/preview calls = %d, want 5", got)
	}
	if thumbnails.countMethod("thumbnail") != 3 || thumbnails.countMethod("preview") != 2 {
		t.Fatalf("unexpected rendition calls: thumbnails=%d previews=%d", thumbnails.countMethod("thumbnail"), thumbnails.countMethod("preview"))
	}

	manifest, err := service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if manifest.Version != manifestVersion || len(manifest.Items) != 3 {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	photos, videos := manifest.Counts()
	if photos != 2 || videos != 1 {
		t.Fatalf("manifest counts photos=%d videos=%d, want 2 and 1", photos, videos)
	}
	for _, item := range manifest.Items {
		wantThumb := ThumbnailName(item.Filename)
		if item.Thumbnail != wantThumb {
			t.Fatalf("item %q thumbnail=%q, want %q", item.Filename, item.Thumbnail, wantThumb)
		}
		if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, wantThumb)); err != nil {
			t.Fatalf("thumbnail for %q missing: %v", item.Filename, err)
		}
		if item.Kind == FileKindImage {
			wantPreview := PreviewName(item.Filename)
			if item.Preview != wantPreview {
				t.Fatalf("item %q preview=%q, want %q", item.Filename, item.Preview, wantPreview)
			}
			if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, wantPreview)); err != nil {
				t.Fatalf("preview for %q missing: %v", item.Filename, err)
			}
		} else if item.Preview != "" {
			t.Fatalf("video %q should not have an image preview: %+v", item.Filename, item)
		}
		if item.ModTime == 0 || item.Size == 0 {
			t.Fatalf("item %q missing metadata: %+v", item.Filename, item)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, "orphan.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("orphan thumbnail should be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, "orphan-preview.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("orphan preview should be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, ".tmp-oud.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("temporary thumbnail should be removed")
	}
	manifestPath := filepath.Join(dir, ThumbnailsDirectory, manifestFilename)
	data, err := os.ReadFile(manifestPath)
	if err != nil || strings.Contains(string(data), "\n") {
		t.Fatalf("manifest should be compact JSON, got len=%d err=%v", len(data), err)
	}
	manifestInfo, err := os.Stat(manifestPath)
	if err != nil {
		t.Fatalf("manifest stat: %v", err)
	}
	if manifestInfo.Mode().Perm() != 0o644 {
		t.Fatalf("manifest permissions = %o, want 0644", manifestInfo.Mode().Perm())
	}

	files, err := service.ListFiles("feest")
	if err != nil || len(files) != 3 {
		t.Fatalf("ListFiles should ignore generated thumbnails: %+v, %v", files, err)
	}

	// Unchanged files reuse existing thumbnails and previews.
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("second ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 5 {
		t.Fatalf("unchanged album should not regenerate renditions, calls=%d", got)
	}

	// A stale thumbnail is regenerated without touching the preview.
	oldThumb := filepath.Join(dir, ThumbnailsDirectory, ThumbnailName("foto.jpg"))
	setModTime(t, oldThumb, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("third ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 6 || thumbnails.countMethod("preview") != 2 {
		t.Fatalf("stale thumbnail should regenerate only thumbnail, calls=%d previews=%d", got, thumbnails.countMethod("preview"))
	}

	// A stale viewer preview is regenerated independently.
	oldPreview := filepath.Join(dir, ThumbnailsDirectory, PreviewName("foto.jpg"))
	setModTime(t, oldPreview, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("fourth ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 7 || thumbnails.countMethod("preview") != 3 {
		t.Fatalf("stale preview should regenerate only preview, calls=%d previews=%d", got, thumbnails.countMethod("preview"))
	}

	// Generated thumbnails and previews can be opened safely and traversal is rejected.
	thumbFile, _, err := service.OpenThumbnail("feest", ThumbnailName("foto.jpg"))
	if err != nil {
		t.Fatalf("OpenThumbnail: %v", err)
	}
	thumbFile.Close()
	previewFile, _, err := service.OpenThumbnail("feest", PreviewName("foto.jpg"))
	if err != nil {
		t.Fatalf("OpenThumbnail preview: %v", err)
	}
	previewFile.Close()
	if !service.HasRendition("feest", ThumbnailName("foto.jpg")) || !service.HasRendition("feest", PreviewName("foto.jpg")) {
		t.Fatalf("HasRendition should be true for generated files")
	}
	for _, invalid := range []string{"", "../x.jpg", "bestaat-niet.jpg", "manifest.json"} {
		if service.HasRendition("feest", invalid) {
			t.Fatalf("HasRendition(%q) should be false", invalid)
		}
	}
	for _, invalid := range []string{"", "../x.jpg", "sub/x.jpg", "manifest.json", "x.png"} {
		if _, _, err := service.OpenThumbnail("feest", invalid); !errors.Is(err, ErrInvalidFile) {
			t.Fatalf("OpenThumbnail(%q) error=%v, want ErrInvalidFile", invalid, err)
		}
	}
	if _, _, err := service.OpenFile("feest", ThumbnailsDirectory+"/"+ThumbnailName("foto.jpg")); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("generated thumbnails must not be served through OpenFile, got %v", err)
	}
	directories, err := service.ListDirectories()
	if err != nil {
		t.Fatalf("ListDirectories: %v", err)
	}
	for _, directory := range directories {
		if strings.Contains(directory, ThumbnailsDirectory) {
			t.Fatalf("generated thumbnails directory must not be discovered as album: %q", directory)
		}
	}
}

func TestIncrementalManifestUpdatesOnlyProcessChangedItems(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(dir, "a.jpg"), "a")
	writeTestFile(t, filepath.Join(dir, "b.jpg"), "b")
	writeTestFile(t, filepath.Join(dir, "clip.mp4"), "clip")
	setModTime(t, filepath.Join(dir, "a.jpg"), time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	setModTime(t, filepath.Join(dir, "b.jpg"), time.Date(2025, 1, 2, 12, 0, 0, 0, time.UTC))
	setModTime(t, filepath.Join(dir, "clip.mp4"), time.Date(2025, 1, 3, 12, 0, 0, 0, time.UTC))

	thumbnails := &fakeThumbnailer{errFor: map[string]error{}}
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("initial ProcessAlbumIndex: %v", err)
	}
	if thumbnails.callCount() != 5 {
		t.Fatalf("initial rendition calls = %d, want 5", thumbnails.callCount())
	}

	// Rename: the manifest entry and existing renditions move without rendering.
	renamed, err := service.RenameMediaFile("feest", "a.jpg", "a-nieuw.jpg")
	if err != nil {
		t.Fatalf("RenameMediaFile: %v", err)
	}
	needsProcessing, err := service.RenameManifestEntry("feest", "a.jpg", renamed)
	if err != nil || needsProcessing {
		t.Fatalf("RenameManifestEntry = needsProcessing %v, err %v", needsProcessing, err)
	}
	if thumbnails.callCount() != 5 {
		t.Fatalf("rename should not render renditions, calls=%d", thumbnails.callCount())
	}
	manifest, err := service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after rename: %v", err)
	}
	if _, ok := manifest.Item("a.jpg"); ok {
		t.Fatalf("old manifest filename should be gone")
	}
	renamedItem, ok := manifest.Item("a-nieuw.jpg")
	if !ok || renamedItem.Thumbnail != ThumbnailName("a-nieuw.jpg") || renamedItem.Preview != PreviewName("a-nieuw.jpg") {
		t.Fatalf("unexpected renamed manifest item: %+v", renamedItem)
	}
	for _, rendition := range []string{renamedItem.Thumbnail, renamedItem.Preview} {
		if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, rendition)); err != nil {
			t.Fatalf("renamed rendition %q missing: %v", rendition, err)
		}
	}
	for _, rendition := range []string{ThumbnailName("a.jpg"), PreviewName("a.jpg")} {
		if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, rendition)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("old rendition %q should be gone", rendition)
		}
	}

	// New uploaded file gets a pending manifest entry; only that item renders.
	writeTestFile(t, filepath.Join(dir, "c.jpg"), "c")
	setModTime(t, filepath.Join(dir, "c.jpg"), time.Date(2025, 1, 4, 12, 0, 0, 0, time.UTC))
	if err := service.AddManifestFiles("feest", []string{"c.jpg"}); err != nil {
		t.Fatalf("AddManifestFiles: %v", err)
	}
	if thumbnails.callCount() != 5 {
		t.Fatalf("adding manifest entry should not render yet, calls=%d", thumbnails.callCount())
	}
	manifest, err = service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after add: %v", err)
	}
	if item, ok := manifest.Item("c.jpg"); !ok || item.Thumbnail != "" || item.Preview != "" {
		t.Fatalf("new manifest item should be pending: %+v", item)
	}
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("ProcessAlbumIndex after add: %v", err)
	}
	if thumbnails.callCount() != 7 {
		t.Fatalf("only the new photo should render thumbnail+preview, calls=%d", thumbnails.callCount())
	}
	manifest, err = service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after incremental render: %v", err)
	}
	if item, _ := manifest.Item("c.jpg"); item.Thumbnail != ThumbnailName("c.jpg") || item.Preview != PreviewName("c.jpg") {
		t.Fatalf("new file should have renditions after processing: %+v", item)
	}
	if item, _ := manifest.Item("a-nieuw.jpg"); item.Thumbnail != ThumbnailName("a-nieuw.jpg") || item.Preview != PreviewName("a-nieuw.jpg") {
		t.Fatalf("unchanged item should be preserved: %+v", item)
	}

	// Delete: only the removed manifest entry and its renditions disappear.
	if _, err := service.DeleteMediaFile("feest", "b.jpg"); err != nil {
		t.Fatalf("DeleteMediaFile: %v", err)
	}
	if err := service.RemoveManifestFiles("feest", []string{"b.jpg"}); err != nil {
		t.Fatalf("RemoveManifestFiles: %v", err)
	}
	if thumbnails.callCount() != 7 {
		t.Fatalf("delete should not render anything, calls=%d", thumbnails.callCount())
	}
	manifest, err = service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after delete: %v", err)
	}
	if _, ok := manifest.Item("b.jpg"); ok {
		t.Fatalf("deleted filename should be gone from manifest")
	}
	for _, rendition := range []string{ThumbnailName("b.jpg"), PreviewName("b.jpg")} {
		if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, rendition)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("deleted rendition %q should be gone", rendition)
		}
	}

	// Rename with a missing preview only regenerates the missing rendition.
	if err := os.Remove(filepath.Join(dir, ThumbnailsDirectory, PreviewName("a-nieuw.jpg"))); err != nil {
		t.Fatalf("remove preview: %v", err)
	}
	renamedAgain, err := service.RenameMediaFile("feest", "a-nieuw.jpg", "a-weer.jpg")
	if err != nil {
		t.Fatalf("RenameMediaFile second: %v", err)
	}
	needsProcessing, err = service.RenameManifestEntry("feest", "a-nieuw.jpg", renamedAgain)
	if err != nil || !needsProcessing {
		t.Fatalf("rename with missing preview should need processing: needs=%v err=%v", needsProcessing, err)
	}
	manifest, err = service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after partial rename: %v", err)
	}
	partial, ok := manifest.Item("a-weer.jpg")
	if !ok || partial.Thumbnail != ThumbnailName("a-weer.jpg") || partial.Preview != "" {
		t.Fatalf("unexpected partial renamed item: %+v", partial)
	}
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("ProcessAlbumIndex after partial rename: %v", err)
	}
	if thumbnails.callCount() != 8 {
		t.Fatalf("partial rename should only render the missing preview, calls=%d", thumbnails.callCount())
	}
	manifest, err = service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest final: %v", err)
	}
	if item, _ := manifest.Item("a-weer.jpg"); item.Thumbnail != ThumbnailName("a-weer.jpg") || item.Preview != PreviewName("a-weer.jpg") {
		t.Fatalf("partial item should be complete after processing: %+v", item)
	}
}

func TestManifestFileOperationsWithoutManifest(t *testing.T) {
	service, root := newMediaTestService(t)
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, "feest", "a.jpg"), "a")
	if err := service.AddManifestFiles("feest", []string{"a.jpg"}); err != nil {
		t.Fatalf("AddManifestFiles without manifest: %v", err)
	}
	if err := service.RemoveManifestFiles("feest", []string{"a.jpg"}); err != nil {
		t.Fatalf("RemoveManifestFiles without manifest: %v", err)
	}
	needs, err := service.RenameManifestEntry("feest", "a.jpg", "b.jpg")
	if err != nil || !needs {
		t.Fatalf("RenameManifestEntry without manifest = needs %v err %v, want true nil", needs, err)
	}
	if _, err := os.Stat(filepath.Join(root, AlbumsDirectory, "feest", ThumbnailsDirectory, manifestFilename)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("manifest operations must not create a partial manifest without renditions")
	}
}

func TestProcessAlbumIndexHandlesThumbnailErrorsAndRetries(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, AlbumsDirectory, "feest")
	writeTestFile(t, filepath.Join(dir, "goed.jpg"), "goed")
	writeTestFile(t, filepath.Join(dir, "kapot.jpg"), "kapot")
	writeTestFile(t, filepath.Join(dir, "clip.mp4"), "video")

	thumbnails := &fakeThumbnailer{
		errFor: map[string]error{"kapot.jpg": errors.New("ffmpeg kapot")},
	}
	err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails)
	if err == nil || !strings.Contains(err.Error(), "kapot.jpg") {
		t.Fatalf("expected error for kapot.jpg, got %v", err)
	}
	manifest, loadErr := service.LoadManifest("feest")
	if loadErr != nil {
		t.Fatalf("manifest should still be written: %v", loadErr)
	}
	for _, item := range manifest.Items {
		if item.Filename == "kapot.jpg" {
			if item.Thumbnail != "" || item.Preview != "" {
				t.Fatalf("failed renditions should not be listed: %+v", item)
			}
			continue
		}
		if item.Thumbnail == "" {
			t.Fatalf("successful thumbnail missing from manifest: %+v", item)
		}
		if item.Kind == FileKindImage && item.Preview == "" {
			t.Fatalf("successful preview missing from manifest: %+v", item)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, ".tmp-"+ThumbnailName("kapot.jpg"))); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed temporary thumbnail should be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, ".tmp-"+PreviewName("kapot.jpg"))); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed temporary preview should be removed")
	}

	delete(thumbnails.errFor, "kapot.jpg")
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("retry ProcessAlbumIndex: %v", err)
	}
	manifest, err = service.LoadManifest("feest")
	if err != nil {
		t.Fatalf("LoadManifest after retry: %v", err)
	}
	item, ok := manifest.Item("kapot.jpg")
	if !ok || item.Thumbnail != ThumbnailName("kapot.jpg") || item.Preview != PreviewName("kapot.jpg") {
		t.Fatalf("kapot.jpg should have thumbnail and preview after retry: %+v", item)
	}
}

func TestProcessorRunsIndexingInBackgroundAndDeduplicates(t *testing.T) {
	service, root := newMediaTestService(t)
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, "feest", "foto.jpg"), "foto")
	block := make(chan struct{})
	started := make(chan string, 1)
	thumbnails := &fakeThumbnailer{block: block, started: started}
	processor := NewProcessor(service, thumbnails, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	processor.Start(ctx)

	processor.Enqueue("feest")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("background worker did not start")
	}
	processor.Enqueue("feest")
	close(block)

	manifestPath := filepath.Join(root, AlbumsDirectory, "feest", ThumbnailsDirectory, manifestFilename)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(manifestPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background worker did not write manifest")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := thumbnails.callCount(); got != 2 {
		t.Fatalf("deduplicated background job should render one thumbnail and one preview, got %d calls", got)
	}
	if thumbnails.countMethod("thumbnail") != 1 || thumbnails.countMethod("preview") != 1 {
		t.Fatalf("unexpected background rendition calls: thumbnails=%d previews=%d", thumbnails.countMethod("thumbnail"), thumbnails.countMethod("preview"))
	}
}

func writeTestImage(t *testing.T, path string, width int, height int, asPNG bool) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}
	defer file.Close()
	if asPNG {
		err = png.Encode(file, img)
	} else {
		err = jpeg.Encode(file, img, &jpeg.Options{Quality: 80})
	}
	if err != nil {
		t.Fatalf("encode image: %v", err)
	}
}

func TestFFmpegThumbnailerPhotosAndVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is niet beschikbaar")
	}
	root := t.TempDir()
	thumbnailer := NewFFmpegThumbnailer()
	thumbnailer.MaxSize = 320

	jpgSource := filepath.Join(root, "source.jpg")
	writeTestImage(t, jpgSource, 800, 400, false)
	jpgOut := filepath.Join(root, "thumb.jpg")
	if err := thumbnailer.Thumbnail(context.Background(), jpgSource, jpgOut, FileKindImage); err != nil {
		t.Fatalf("jpeg thumbnail: %v", err)
	}
	thumb, err := os.Open(jpgOut)
	if err != nil {
		t.Fatalf("open jpeg thumbnail: %v", err)
	}
	cfg, err := jpeg.DecodeConfig(thumb)
	thumb.Close()
	if err != nil || cfg.Width > 320 || cfg.Height > 320 || cfg.Width == 0 || cfg.Height == 0 {
		t.Fatalf("unexpected jpeg thumbnail config %+v err=%v", cfg, err)
	}

	pngSource := filepath.Join(root, "source.png")
	writeTestImage(t, pngSource, 500, 1000, true)
	pngOut := filepath.Join(root, "thumb-png.jpg")
	if err := thumbnailer.Thumbnail(context.Background(), pngSource, pngOut, FileKindImage); err != nil {
		t.Fatalf("png thumbnail: %v", err)
	}
	if info, err := os.Stat(pngOut); err != nil || info.Size() == 0 {
		t.Fatalf("png thumbnail missing: %v", err)
	}

	largeSource := filepath.Join(root, "large.jpg")
	writeTestImage(t, largeSource, 2000, 1000, false)
	thumbnailer.PreviewMaxSize = 800
	previewOut := filepath.Join(root, "preview-large.jpg")
	if err := thumbnailer.Preview(context.Background(), largeSource, previewOut, FileKindImage); err != nil {
		t.Fatalf("image preview: %v", err)
	}
	preview, err := os.Open(previewOut)
	if err != nil {
		t.Fatalf("open image preview: %v", err)
	}
	previewCfg, err := jpeg.DecodeConfig(preview)
	preview.Close()
	if err != nil || previewCfg.Width != 800 || previewCfg.Height != 400 {
		t.Fatalf("unexpected preview config %+v err=%v, want 800x400", previewCfg, err)
	}

	videoSource := filepath.Join(root, "source.mp4")
	generate := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=blue:s=160x90:d=2",
		"-c:v", "mpeg4", "-pix_fmt", "yuv420p", videoSource)
	if output, err := generate.CombinedOutput(); err != nil {
		t.Skipf("kan testvideo niet genereren: %v (%s)", err, output)
	}
	videoOut := filepath.Join(root, "thumb-video.jpg")
	if err := thumbnailer.Thumbnail(context.Background(), videoSource, videoOut, FileKindVideo); err != nil {
		t.Fatalf("video thumbnail: %v", err)
	}
	videoThumb, err := os.Open(videoOut)
	if err != nil {
		t.Fatalf("open video thumbnail: %v", err)
	}
	videoCfg, err := jpeg.DecodeConfig(videoThumb)
	videoThumb.Close()
	if err != nil || videoCfg.Width == 0 || videoCfg.Height == 0 {
		t.Fatalf("invalid video thumbnail config %+v err=%v", videoCfg, err)
	}
}
