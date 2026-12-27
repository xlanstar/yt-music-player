package ytmusic

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"yt-music-player/internal/catalog"
)

// The library's edits signedInRoutes answer: an album's are its audio
// playlist's, which album.json names.
const (
	saveKey        = `like/like {"target":{"playlistId":"PLfakeplaylist0002"}}`
	unsaveKey      = `like/removelike {"target":{"playlistId":"PLfakeplaylist0002"}}`
	saveAlbumKey   = `like/like {"target":{"playlistId":"OLAK5uy_mz6eafmqdRHSaR4IwG0ll6J6rgv0_ZpGw"}}`
	unsaveAlbumKey = `like/removelike {"target":{"playlistId":"OLAK5uy_mz6eafmqdRHSaR4IwG0ll6J6rgv0_ZpGw"}}`
)

func TestLibraryEdits(t *testing.T) {
	c, s := signedIn(t, nil)
	if err := errors.Join(
		c.SavePlaylist(t.Context(), "PLfakeplaylist0002", true),
		// "VL" names a playlist too.
		c.SavePlaylist(t.Context(), "VLPLfakeplaylist0002", false),
		c.SaveAlbum(t.Context(), albumID, true),
		c.SaveAlbum(t.Context(), albumID, false),
	); err != nil {
		t.Fatal(err)
	}
	albumKey := `browse {"browseId":"` + albumID + `"}`
	want := []served{
		{saveKey, live},
		{unsaveKey, live},
		{albumKey, live},
		{saveAlbumKey, live},
		{albumKey, live},
		{unsaveAlbumKey, live},
	}
	if got := s.served(); !slices.Equal(got, want) {
		t.Errorf("served %v, want %v", got, want)
	}
}

func TestLibraryEditFailures(t *testing.T) {
	c, s := signedIn(t, nil)
	// A 403 refuses the edit, not the sign-in.
	s.failWith(saveAlbumKey, http.StatusForbidden)
	if err := c.SaveAlbum(t.Context(), albumID, true); err == nil || errors.Is(err, catalog.ErrSignedOut) {
		t.Errorf("403: err = %v", err)
	}
	// An album whose page fails is not saved.
	s.reset()
	albumKey := `browse {"browseId":"` + albumID + `"}`
	s.failWith(albumKey, http.StatusNotFound)
	if err := c.SaveAlbum(t.Context(), albumID, true); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("no page: err = %v, want ErrNotFound", err)
	}
	if got := s.served(); !slices.Equal(got, []served{{albumKey, live}}) {
		t.Errorf("served %v", got)
	}
	s.reset()
	if err := c.SaveAlbum(t.Context(), "PLfakeplaylist0002", true); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("not an album: err = %v, want ErrNotFound", err)
	}
	if err := c.SavePlaylist(t.Context(), "VL", true); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("no playlist: err = %v, want ErrNotFound", err)
	}
	if got := s.served(); len(got) != 0 {
		t.Errorf("served %v", got)
	}
}

func TestLibraryEditsSignedOut(t *testing.T) {
	c, s := accountClient(t, nil)
	for _, err := range []error{
		c.SaveAlbum(t.Context(), albumID, true), c.SavePlaylist(t.Context(), "PLfakeplaylist0002", false),
	} {
		if !errors.Is(err, catalog.ErrSignedOut) {
			t.Errorf("err = %v, want ErrSignedOut", err)
		}
	}
	if got := s.served(); len(got) != 0 {
		t.Errorf("served %v", got)
	}
}

// Pages other than an album's name no audio playlist.
func TestAudioPlaylist(t *testing.T) {
	if got := audioPlaylist(decoded(t, "album.json")); got != "OLAK5uy_mz6eafmqdRHSaR4IwG0ll6J6rgv0_ZpGw" {
		t.Errorf("album.json: %q", got)
	}
	for _, file := range []string{"not_found.json", "search_songs.json"} {
		if got := audioPlaylist(decoded(t, file)); got != "" {
			t.Errorf("%s: %q", file, got)
		}
	}
}
