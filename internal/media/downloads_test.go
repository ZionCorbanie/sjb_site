package media

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadFileStorageLifecycle(t *testing.T) {
	service, root := newMediaTestService(t)

	if _, _, err := service.SaveDownloadFile("script.exe", strings.NewReader("x"), MaxDownloadFileBytes); !errors.Is(err, ErrInvalidDownload) {
		t.Fatalf("unsupported extension error = %v, want ErrInvalidDownload", err)
	}
	if _, _, err := service.SaveDownloadFile("leeg.pdf", strings.NewReader(""), MaxDownloadFileBytes); !errors.Is(err, ErrInvalidDownload) {
		t.Fatalf("empty file error = %v, want ErrInvalidDownload", err)
	}
	if _, _, err := service.SaveDownloadFile("te-groot.pdf", bytes.NewReader([]byte("12345")), 4); !errors.Is(err, ErrDownloadTooLarge) {
		t.Fatalf("oversized file error = %v, want ErrDownloadTooLarge", err)
	}

	stored, size, err := service.SaveDownloadFile("Privacyverklaring 2026.pdf", strings.NewReader("pdf-inhoud"), MaxDownloadFileBytes)
	if err != nil {
		t.Fatalf("SaveDownloadFile: %v", err)
	}
	if size != int64(len("pdf-inhoud")) || !strings.HasPrefix(stored, "privacyverklaring-2026-") || !strings.HasSuffix(stored, ".pdf") {
		t.Fatalf("stored=%q size=%d", stored, size)
	}
	content, err := os.ReadFile(filepath.Join(root, DownloadsDirectory, stored))
	if err != nil || string(content) != "pdf-inhoud" {
		t.Fatalf("stored download content=%q err=%v", content, err)
	}
	second, _, err := service.SaveDownloadFile("Privacyverklaring 2026.pdf", strings.NewReader("nieuw"), MaxDownloadFileBytes)
	if err != nil || second == stored {
		t.Fatalf("second upload should get a unique filename: %q err=%v", second, err)
	}

	file, info, err := service.OpenDownloadFile(stored)
	if err != nil {
		t.Fatalf("OpenDownloadFile: %v", err)
	}
	file.Close()
	if info.Size() != int64(len("pdf-inhoud")) {
		t.Fatalf("open file size = %d", info.Size())
	}
	for _, invalid := range []string{"", "../x.pdf", "sub/x.pdf", ".hidden.pdf", "x.exe"} {
		if _, _, err := service.OpenDownloadFile(invalid); !errors.Is(err, ErrInvalidDownload) {
			t.Fatalf("OpenDownloadFile(%q) error = %v, want ErrInvalidDownload", invalid, err)
		}
	}

	if err := service.DeleteDownloadFile(stored); err != nil {
		t.Fatalf("DeleteDownloadFile: %v", err)
	}
	if _, _, err := service.OpenDownloadFile(stored); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deleted file error = %v, want not-exist", err)
	}
	if err := service.DeleteDownloadFile(stored); err != nil {
		t.Fatalf("deleting missing download should be a no-op: %v", err)
	}
}
