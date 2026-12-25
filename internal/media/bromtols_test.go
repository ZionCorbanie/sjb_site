package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testPDFBytes() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R >>",
		"<< /Length 27 >>\nstream\n0 0 1 rg 50 50 120 120 re f\nendstream",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(objects))
	for index, object := range objects {
		offsets = append(offsets, buf.Len())
		buf.WriteString(strconv.Itoa(index + 1))
		buf.WriteString(" 0 obj\n")
		buf.WriteString(object)
		buf.WriteString("\nendobj\n")
	}
	xref := buf.Len()
	buf.WriteString("xref\n0 ")
	buf.WriteString(strconv.Itoa(len(objects) + 1))
	buf.WriteString("\n0000000000 65535 f \n")
	for _, offset := range offsets {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", offset))
	}
	buf.WriteString("trailer\n<< /Size ")
	buf.WriteString(strconv.Itoa(len(objects) + 1))
	buf.WriteString(" /Root 1 0 R >>\nstartxref\n")
	buf.WriteString(strconv.Itoa(xref))
	buf.WriteString("\n%%EOF\n")
	return buf.Bytes()
}

type fakePDFThumbnailer struct {
	t      *testing.T
	err    error
	width  int
	height int
	calls  int
}

func (f *fakePDFThumbnailer) Thumbnail(_ context.Context, pdfPath string, outputPath string) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	if info, err := os.Stat(pdfPath); err != nil || info.Size() == 0 {
		return errors.New("pdf ontbreekt")
	}
	writeTestImage(f.t, outputPath, f.width, f.height, false)
	return nil
}

func TestBromtolPDFStorageAndThumbnailLifecycle(t *testing.T) {
	service, root := newMediaTestService(t)
	pdfData := testPDFBytes()

	if _, err := service.SaveBromtolPDF("notitie.txt", bytes.NewReader(pdfData), MaxBromtolPDFBytes); !errors.Is(err, ErrInvalidPDF) {
		t.Fatalf("non-pdf extension error = %v, want ErrInvalidPDF", err)
	}
	if _, err := service.SaveBromtolPDF("kapot.pdf", strings.NewReader("geen pdf"), MaxBromtolPDFBytes); !errors.Is(err, ErrInvalidPDF) {
		t.Fatalf("invalid PDF header error = %v, want ErrInvalidPDF", err)
	}
	if _, err := service.SaveBromtolPDF("groot.pdf", bytes.NewReader(pdfData), 10); !errors.Is(err, ErrPDFTooLarge) {
		t.Fatalf("oversized PDF error = %v, want ErrPDFTooLarge", err)
	}

	filename, err := service.SaveBromtolPDF("../De Bromtol 2026.pdf", bytes.NewReader(pdfData), MaxBromtolPDFBytes)
	if err != nil {
		t.Fatalf("SaveBromtolPDF: %v", err)
	}
	if !strings.HasPrefix(filename, "de-bromtol-2026-") || !strings.HasSuffix(filename, ".pdf") || strings.ContainsAny(filename, `/\`) {
		t.Fatalf("unexpected stored PDF filename %q", filename)
	}
	storedPath := filepath.Join(root, BromtolsDirectory, filename)
	content, err := os.ReadFile(storedPath)
	if err != nil || !bytes.Equal(content, pdfData) {
		t.Fatalf("stored PDF content mismatch: len=%d err=%v", len(content), err)
	}
	secondFilename, err := service.SaveBromtolPDF("De Bromtol 2026.pdf", bytes.NewReader(pdfData), MaxBromtolPDFBytes)
	if err != nil || secondFilename == filename {
		t.Fatalf("second SaveBromtolPDF = %q, %v; want unique filename", secondFilename, err)
	}

	pdfFile, _, err := service.OpenBromtolPDF(filename)
	if err != nil {
		t.Fatalf("OpenBromtolPDF: %v", err)
	}
	pdfFile.Close()
	for _, invalid := range []string{"", "../x.pdf", "sub/x.pdf", ".hidden.pdf", "x.txt"} {
		if _, _, err := service.OpenBromtolPDF(invalid); !errors.Is(err, ErrInvalidPDF) {
			t.Fatalf("OpenBromtolPDF(%q) error=%v, want ErrInvalidPDF", invalid, err)
		}
	}

	thumbnails := &fakePDFThumbnailer{t: t, width: 300, height: 424}
	thumbnail, err := service.GenerateBromtolThumbnail(context.Background(), filename, thumbnails)
	if err != nil {
		t.Fatalf("GenerateBromtolThumbnail: %v", err)
	}
	if thumbnail != BromtolThumbnailName(filename) {
		t.Fatalf("thumbnail name = %q, want %q", thumbnail, BromtolThumbnailName(filename))
	}
	if thumbnails.calls != 1 {
		t.Fatalf("thumbnailer calls = %d, want 1", thumbnails.calls)
	}
	thumbFile, _, err := service.OpenBromtolThumbnail(thumbnail)
	if err != nil {
		t.Fatalf("OpenBromtolThumbnail: %v", err)
	}
	thumbFile.Close()
	if _, err := os.Stat(filepath.Join(root, BromtolsDirectory, ThumbnailsDirectory, thumbnail)); err != nil {
		t.Fatalf("thumbnail not stored below bromtols/thumbnails: %v", err)
	}

	// Generated thumbnails are not exposed as media albums.
	writeTestFile(t, filepath.Join(root, AlbumsDirectory, "feest", "foto.jpg"), "foto")
	directories, err := service.ListDirectories()
	if err != nil {
		t.Fatalf("ListDirectories: %v", err)
	}
	for _, directory := range directories {
		if directory == BromtolsDirectory || strings.HasPrefix(directory, BromtolsDirectory+"/") {
			t.Fatalf("bromtols directory must not be discovered as album: %q", directory)
		}
	}
	if _, err := service.ValidateNewDirectory("bromtols/nieuw"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("ValidateNewDirectory under bromtols error = %v, want ErrInvalidPath", err)
	}

	if err := service.DeleteBromtolThumbnail(thumbnail); err != nil {
		t.Fatalf("DeleteBromtolThumbnail: %v", err)
	}
	if _, _, err := service.OpenBromtolThumbnail(thumbnail); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deleted thumbnail error = %v, want not exist", err)
	}
	if err := service.DeleteBromtolThumbnail(thumbnail); err != nil {
		t.Fatalf("second DeleteBromtolThumbnail should be a no-op: %v", err)
	}
	if err := service.DeleteBromtolPDF(filename); err != nil {
		t.Fatalf("DeleteBromtolPDF: %v", err)
	}
	if _, _, err := service.OpenBromtolPDF(filename); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deleted PDF error = %v, want not exist", err)
	}
	if err := service.DeleteBromtolPDF(filename); err != nil {
		t.Fatalf("second DeleteBromtolPDF should be a no-op: %v", err)
	}
}

func TestGenerateBromtolThumbnailCleansUpOnRendererError(t *testing.T) {
	service, root := newMediaTestService(t)
	filename, err := service.SaveBromtolPDF("test.pdf", bytes.NewReader(testPDFBytes()), MaxBromtolPDFBytes)
	if err != nil {
		t.Fatalf("SaveBromtolPDF: %v", err)
	}
	thumbnailer := &fakePDFThumbnailer{t: t, err: errors.New("kapot")}
	if _, err := service.GenerateBromtolThumbnail(context.Background(), filename, thumbnailer); err == nil {
		t.Fatalf("expected renderer error")
	}
	if _, err := os.Stat(filepath.Join(root, BromtolsDirectory, ThumbnailsDirectory, BromtolThumbnailName(filename))); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed thumbnail should not remain")
	}
}

func TestPDPopplerThumbnailerGeneratesPortraitCover(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm is niet beschikbaar")
	}
	service, root := newMediaTestService(t)
	filename, err := service.SaveBromtolPDF("De Bromtol.pdf", bytes.NewReader(testPDFBytes()), MaxBromtolPDFBytes)
	if err != nil {
		t.Fatalf("SaveBromtolPDF: %v", err)
	}
	thumbnailer := NewPDPopplerThumbnailer()
	thumbnailer.MaxSize = 800
	thumbnail, err := service.GenerateBromtolThumbnail(context.Background(), filename, thumbnailer)
	if err != nil {
		t.Fatalf("GenerateBromtolThumbnail: %v", err)
	}
	file, err := os.Open(filepath.Join(root, BromtolsDirectory, ThumbnailsDirectory, thumbnail))
	if err != nil {
		t.Fatalf("open thumbnail: %v", err)
	}
	defer file.Close()
	config, err := jpeg.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode thumbnail: %v", err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Height <= config.Width {
		t.Fatalf("Bromtol thumbnail should be vertical, got %dx%d", config.Width, config.Height)
	}
}
