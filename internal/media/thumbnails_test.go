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
}

type fakeThumbnailer struct {
	mu      sync.Mutex
	calls   []fakeThumbnailCall
	errFor  map[string]error
	started chan string
	block   chan struct{}
}

func (f *fakeThumbnailer) Thumbnail(ctx context.Context, sourcePath, outputPath, kind string) error {
	f.mu.Lock()
	f.calls = append(f.calls, fakeThumbnailCall{source: sourcePath, output: outputPath, kind: kind})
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
	return os.WriteFile(outputPath, []byte("thumb:"+filepath.Base(sourcePath)), 0o644)
}

func (f *fakeThumbnailer) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func TestProcessAlbumIndexCreatesThumbnailsManifestAndCleansOrphans(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, "feest")
	writeTestFile(t, filepath.Join(dir, "foto.jpg"), "foto")
	writeTestFile(t, filepath.Join(dir, "clip.mp4"), "video")
	writeTestFile(t, filepath.Join(dir, "sub", "ander.png"), "png")
	writeTestFile(t, filepath.Join(dir, "notitie.txt"), "tekst")
	writeTestFile(t, filepath.Join(dir, ThumbnailsDirectory, "orphan.jpg"), "oud")
	writeTestFile(t, filepath.Join(dir, ThumbnailsDirectory, ".tmp-oud.jpg"), "tmp")
	setModTime(t, filepath.Join(dir, "foto.jpg"), time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC))
	setModTime(t, filepath.Join(dir, "clip.mp4"), time.Date(2025, 1, 2, 12, 0, 0, 0, time.UTC))
	setModTime(t, filepath.Join(dir, "sub", "ander.png"), time.Date(2025, 1, 3, 12, 0, 0, 0, time.UTC))

	thumbnails := &fakeThumbnailer{errFor: map[string]error{}}
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 3 {
		t.Fatalf("thumbnail calls = %d, want 3", got)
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
		if item.ModTime == 0 || item.Size == 0 {
			t.Fatalf("item %q missing metadata: %+v", item.Filename, item)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, "orphan.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("orphan thumbnail should be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, ".tmp-oud.jpg")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("temporary thumbnail should be removed")
	}
	manifestPath := filepath.Join(dir, ThumbnailsDirectory, manifestFilename)
	data, err := os.ReadFile(manifestPath)
	if err != nil || strings.Contains(string(data), "\n") {
		t.Fatalf("manifest should be compact JSON, got len=%d err=%v", len(data), err)
	}

	files, err := service.ListFiles("feest")
	if err != nil || len(files) != 3 {
		t.Fatalf("ListFiles should ignore generated thumbnails: %+v, %v", files, err)
	}

	// Unchanged files reuse existing thumbnails.
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("second ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 3 {
		t.Fatalf("unchanged album should not regenerate thumbnails, calls=%d", got)
	}

	// A stale thumbnail is regenerated.
	oldThumb := filepath.Join(dir, ThumbnailsDirectory, ThumbnailName("foto.jpg"))
	setModTime(t, oldThumb, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := service.ProcessAlbumIndex(context.Background(), "feest", thumbnails); err != nil {
		t.Fatalf("third ProcessAlbumIndex: %v", err)
	}
	if got := thumbnails.callCount(); got != 4 {
		t.Fatalf("stale thumbnail should regenerate, calls=%d", got)
	}

	// The generated thumbnail can be opened safely and traversal is rejected.
	thumbFile, _, err := service.OpenThumbnail("feest", ThumbnailName("foto.jpg"))
	if err != nil {
		t.Fatalf("OpenThumbnail: %v", err)
	}
	thumbFile.Close()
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

func TestProcessAlbumIndexHandlesThumbnailErrorsAndRetries(t *testing.T) {
	service, root := newMediaTestService(t)
	dir := filepath.Join(root, "feest")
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
			if item.Thumbnail != "" {
				t.Fatalf("failed thumbnail should not be listed: %+v", item)
			}
			continue
		}
		if item.Thumbnail == "" {
			t.Fatalf("successful thumbnail missing from manifest: %+v", item)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ThumbnailsDirectory, ".tmp-"+ThumbnailName("kapot.jpg"))); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed temporary thumbnail should be removed")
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
	if !ok || item.Thumbnail != ThumbnailName("kapot.jpg") {
		t.Fatalf("kapot.jpg should have a thumbnail after retry: %+v", item)
	}
}

func TestProcessorRunsIndexingInBackgroundAndDeduplicates(t *testing.T) {
	service, root := newMediaTestService(t)
	writeTestFile(t, filepath.Join(root, "feest", "foto.jpg"), "foto")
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

	manifestPath := filepath.Join(root, "feest", ThumbnailsDirectory, manifestFilename)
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
	if got := thumbnails.callCount(); got != 1 {
		t.Fatalf("deduplicated background job should call thumbnailer once, got %d", got)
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
