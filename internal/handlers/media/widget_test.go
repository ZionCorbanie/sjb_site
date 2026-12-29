package media

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mediafiles "sjb_site/internal/media"
	"sjb_site/internal/store"
)

func TestPhotoWidgetPicksOnlyRecentPublishedPhotos(t *testing.T) {
	f := newMediaTestFixture(t,
		store.MediaAlbum{
			ID:        5,
			Name:      "Feest 2026",
			Directory: "feest",
			Date:      time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
			Published: true,
		},
		store.MediaAlbum{
			ID:        6,
			Name:      "Oud album",
			Directory: "oud",
			Date:      time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC),
			Published: true,
		},
		store.MediaAlbum{
			ID:        7,
			Name:      "Concept",
			Directory: "concept",
			Date:      time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
			Published: false,
		},
	)
	f.handler.now = func() time.Time {
		return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	}
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "foto", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "clip.mp4"), "video", time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "oud", "oud.jpg"), "oud", time.Date(2018, 1, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "concept", "concept.jpg"), "concept", time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC))

	rec := httptest.NewRecorder()
	f.handler.PhotoWidget(rec, mediaRequest(http.MethodGet, "/fotowidget", nil, nil, &store.User{ID: 9, UserType: "lid"}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`id="fotowidget"`,
		"Foto van de week",
		"Feest 2026",
		"01-06-2026",
		`src="/media/bestand/5/a.jpg"`,
		`hx-get="/media/foto/5/a.jpg"`,
		`hx-target="#media-viewer"`,
		`href="/media/fotos/5"`,
		"Ga naar album",
		`title="Verras me"`,
		`title="Ga naar album"`,
		`hx-get="/fotowidget?exclude_album=5&exclude_file=a.jpg"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in photo widget body: %s", want, body)
		}
	}
	for _, unwanted := range []string{"oud.jpg", "concept.jpg", "clip.mp4"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("did not expect %q in photo widget body: %s", unwanted, body)
		}
	}
}

func TestPhotoWidgetRefreshExcludesCurrentPhoto(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID:        5,
		Name:      "Feest",
		Directory: "feest",
		Date:      time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		Published: true,
	})
	f.handler.now = func() time.Time {
		return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	}
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "feest", "b.jpg"), "b", time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC))

	first := httptest.NewRecorder()
	f.handler.PhotoWidget(first, mediaRequest(http.MethodGet, "/fotowidget?exclude_album=5&exclude_file=a.jpg", nil, nil, &store.User{ID: 9}, nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d", first.Code)
	}
	firstBody := html.UnescapeString(first.Body.String())
	if !strings.Contains(firstBody, `hx-get="/media/foto/5/b.jpg"`) {
		t.Fatalf("expected b.jpg after excluding a.jpg: %s", firstBody)
	}
	if strings.Contains(firstBody, `/media/foto/5/a.jpg`) || strings.Contains(firstBody, `/media/bestand/5/a.jpg`) {
		t.Fatalf("excluded photo a.jpg should not be shown: %s", firstBody)
	}

	second := httptest.NewRecorder()
	f.handler.PhotoWidget(second, mediaRequest(http.MethodGet, "/fotowidget?exclude_album=5&exclude_file=b.jpg", nil, nil, &store.User{ID: 9}, nil))
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d", second.Code)
	}
	secondBody := html.UnescapeString(second.Body.String())
	if !strings.Contains(secondBody, `hx-get="/media/foto/5/a.jpg"`) {
		t.Fatalf("expected a.jpg after excluding b.jpg: %s", secondBody)
	}
}

func TestPhotoWidgetShowsEmptyStateWithoutRecentPublishedPhotos(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID:        5,
		Name:      "Oud album",
		Directory: "oud",
		Date:      time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC),
		Published: true,
	})
	f.handler.now = func() time.Time {
		return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	}
	writeMediaFile(t, filepath.Join(f.root, "oud", "oud.jpg"), "oud", time.Date(2018, 1, 1, 12, 0, 0, 0, time.UTC))

	rec := httptest.NewRecorder()
	f.handler.PhotoWidget(rec, mediaRequest(http.MethodGet, "/fotowidget", nil, nil, &store.User{ID: 9}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{"Foto van de week", "Nog geen foto's beschikbaar", `href="/media/fotos"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty widget: %s", want, body)
		}
	}
	if strings.Contains(body, "Verras me") || strings.Contains(body, "oud.jpg") {
		t.Fatalf("empty widget should not show a photo or refresh button: %s", body)
	}
}

func TestPhotoWidgetUsesManifestThumbnails(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID:        7,
		Name:      "Gala",
		Directory: "gala",
		Date:      time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		Published: true,
	})
	f.handler.now = func() time.Time {
		return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	}
	writeMediaFile(t, filepath.Join(f.root, "gala", "foto.jpg"), "foto", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	writeMediaFile(t, filepath.Join(f.root, "gala", "sub", "clip.mp4"), "video", time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC))
	if err := f.service.ProcessAlbumIndex(context.Background(), "gala", handlerTestThumbnailer{}); err != nil {
		t.Fatalf("ProcessAlbumIndex: %v", err)
	}
	thumbURL := "/media/thumbnail/7/" + mediafiles.ThumbnailName("foto.jpg")

	rec := httptest.NewRecorder()
	f.handler.PhotoWidget(rec, mediaRequest(http.MethodGet, "/fotowidget", nil, nil, &store.User{ID: 9}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{`src="` + thumbURL + `"`, `hx-get="/media/foto/7/foto.jpg"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in manifest widget: %s", want, body)
		}
	}
	if strings.Contains(body, "clip.mp4") {
		t.Fatalf("photo widget should skip videos: %s", body)
	}
}

func TestViewerShowsAlbumLink(t *testing.T) {
	f := newMediaTestFixture(t, store.MediaAlbum{
		ID:        5,
		Name:      "Feest",
		Directory: "feest",
		Date:      time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		Published: true,
	})
	writeMediaFile(t, filepath.Join(f.root, "feest", "a.jpg"), "a", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))

	rec := httptest.NewRecorder()
	f.handler.Viewer(rec, mediaRequest(http.MethodGet, "/media/foto/5/a.jpg", nil, map[string]string{"albumId": "5", "*": "a.jpg"}, &store.User{ID: 7}, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`href="/media/fotos/5"`, "Ga naar album", "data-media-reactions"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in viewer: %s", want, body)
		}
	}
}
