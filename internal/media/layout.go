package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// AlbumsDirectory is the directory below the media root containing all photo
	// and video album directories.
	AlbumsDirectory = "albums"

	// BromtolsDirectory contains the Bromtol PDFs and their thumbnails.
	BromtolsDirectory = "bromtols"

	// DownloadsDirectory contains downloadable documents for the member
	// downloads page.
	DownloadsDirectory = "downloads"

	// MusicDirectory contains the audio files for the member music page.
	MusicDirectory = "muziek"

	// UploadsDirectory contains user-uploaded images (profiles, groups, posts,
	// promotions) below the media root.
	UploadsDirectory = "uploads"
)

func reservedLayoutDirectories() []string {
	return []string{AlbumsDirectory, BromtolsDirectory, DownloadsDirectory, MusicDirectory, UploadsDirectory}
}

func isReservedLayoutName(name string) bool {
	switch name {
	case AlbumsDirectory, BromtolsDirectory, DownloadsDirectory, MusicDirectory, UploadsDirectory:
		return true
	default:
		return false
	}
}

// EnsureLayout creates the fixed media root layout (albums, bromtols, muziek
// and uploads) and migrates legacy top-level album directories into albums/.
func (s *Service) EnsureLayout() error {
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return err
	}
	realRoot, err := s.realRoot()
	if err != nil {
		return err
	}
	for _, name := range reservedLayoutDirectories() {
		if _, err := ensureSubdirectory(realRoot, name, true, name); err != nil {
			return err
		}
	}
	albumsDir := filepath.Join(realRoot, AlbumsDirectory)
	entries, err := os.ReadDir(realRoot)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || isReservedLayoutName(name) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		legacyPath := filepath.Join(realRoot, name)
		targetPath := filepath.Join(albumsDir, name)
		if _, err := os.Lstat(targetPath); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(legacyPath, targetPath); err != nil {
			return fmt.Errorf("legacy albummap %q verplaatsen naar %s: %w", name, AlbumsDirectory, err)
		}
	}
	return nil
}

func (s *Service) albumsBaseDirectory(create bool) (string, error) {
	realRoot, err := s.realRoot()
	if err != nil {
		return "", err
	}
	return ensureSubdirectory(realRoot, AlbumsDirectory, create, AlbumsDirectory)
}
