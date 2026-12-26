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

func TestMusicFileStorageLifecycle(t *testing.T) {
	service, root := newMediaTestService(t)

	if _, _, err := service.SaveMusicFile("script.exe", strings.NewReader("x"), MaxMusicFileBytes); !errors.Is(err, ErrInvalidMusic) {
		t.Fatalf("unsupported extension error = %v, want ErrInvalidMusic", err)
	}
	if _, _, err := service.SaveMusicFile("leeg.mp3", strings.NewReader(""), MaxMusicFileBytes); !errors.Is(err, ErrInvalidMusic) {
		t.Fatalf("empty file error = %v, want ErrInvalidMusic", err)
	}
	if _, _, err := service.SaveMusicFile("te-groot.mp3", bytes.NewReader([]byte("12345")), 4); !errors.Is(err, ErrMusicTooLarge) {
		t.Fatalf("oversized file error = %v, want ErrMusicTooLarge", err)
	}

	stored, size, err := service.SaveMusicFile("Mooi Liedje (Live).mp3", strings.NewReader("mp3-inhoud"), MaxMusicFileBytes)
	if err != nil {
		t.Fatalf("SaveMusicFile: %v", err)
	}
	if size != int64(len("mp3-inhoud")) || !strings.HasPrefix(stored, "mooi-liedje-live-") || !strings.HasSuffix(stored, ".mp3") {
		t.Fatalf("stored=%q size=%d", stored, size)
	}
	content, err := os.ReadFile(filepath.Join(root, MusicDirectory, stored))
	if err != nil || string(content) != "mp3-inhoud" {
		t.Fatalf("stored music content=%q err=%v", content, err)
	}
	second, _, err := service.SaveMusicFile("Mooi Liedje (Live).mp3", strings.NewReader("nieuw"), MaxMusicFileBytes)
	if err != nil || second == stored {
		t.Fatalf("second upload should get a unique filename: %q err=%v", second, err)
	}

	file, info, err := service.OpenMusicFile(stored)
	if err != nil {
		t.Fatalf("OpenMusicFile: %v", err)
	}
	file.Close()
	if info.Size() != int64(len("mp3-inhoud")) {
		t.Fatalf("open file size = %d", info.Size())
	}
	for _, invalid := range []string{"", "../x.mp3", "sub/x.mp3", ".hidden.mp3", "x.exe"} {
		if _, _, err := service.OpenMusicFile(invalid); !errors.Is(err, ErrInvalidMusic) {
			t.Fatalf("OpenMusicFile(%q) error = %v, want ErrInvalidMusic", invalid, err)
		}
	}

	if err := service.DeleteMusicFile(stored); err != nil {
		t.Fatalf("DeleteMusicFile: %v", err)
	}
	if _, _, err := service.OpenMusicFile(stored); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deleted file error = %v, want not-exist", err)
	}
	if err := service.DeleteMusicFile(stored); err != nil {
		t.Fatalf("deleting missing music file should be a no-op: %v", err)
	}
}

func TestMusicContentType(t *testing.T) {
	cases := map[string]string{
		"nummer.mp3":  "audio/mpeg",
		"nummer.m4a":  "audio/mp4",
		"nummer.wav":  "audio/wav",
		"nummer.ogg":  "audio/ogg",
		"nummer.opus": "audio/ogg",
		"nummer.flac": "audio/flac",
		"nummer.webm": "audio/webm",
		"nummer.exe":  "application/octet-stream",
	}
	for name, want := range cases {
		if got := MusicContentType(name); got != want {
			t.Fatalf("MusicContentType(%q) = %q, want %q", name, got, want)
		}
	}
}
