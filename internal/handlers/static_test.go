package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStaticFileHandlerSetsCacheHeaders(t *testing.T) {
	root := t.TempDir()
	write := func(rel string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte("test"), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("css/style.css")
	write("script/app.js")
	write("img/photo.jpg")

	handler := StaticFileHandler(root)
	cases := []struct {
		target string
		want   string
	}{
		{"/static/css/style.css?v=123", "public, max-age=31536000, immutable"},
		{"/static/script/app.js", "public, max-age=3600"},
		{"/static/img/photo.jpg", "public, max-age=86400"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.target, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.want {
			t.Fatalf("%s Cache-Control = %q, want %q", tc.target, got, tc.want)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("%s X-Content-Type-Options = %q, want nosniff", tc.target, got)
		}
	}
}
