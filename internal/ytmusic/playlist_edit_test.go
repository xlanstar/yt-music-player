package ytmusic

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"yt-music-player/internal/catalog"
)

// The playlist edits signedInRoutes answer.
const (
	createKey = `playlist/create {"description":"","privacyStatus":"UNLISTED","title":"Trip Mix",` +
		`"videoIds":["fakevideo01"]}`
	createEmptyKey = `playlist/create {"description":"","privacyStatus":"PRIVATE","title":"Trip Mix"}`
	addKey         = `browse/edit_playlist {"actions":[{"action":"ACTION_ADD_VIDEO","addedVideoId":"fakevideo03"}],` +
		`"playlistId":"PLfakeplaylist0001"}`
	addAgainKey = `browse/edit_playlist {"actions":[{"action":"ACTION_ADD_VIDEO","addedVideoId":"fakevideo02"}],` +
		`"playlistId":"PLfakeplaylist0001"}`
	removeKey = `browse/edit_playlist {"actions":[{"action":"ACTION_REMOVE_VIDEO","removedVideoId":"fakevideo01",` +
		`"setVideoId":"FAKESETVIDEO0002"}],"playlistId":"PLfakeplaylist0001"}`
)

func TestOwnPlaylist(t *testing.T) {
	c, _ := signedIn(t, nil)
	pl, songs, err := c.Playlist(t.Context(), "PLfakeplaylist0001")
	if err != nil {
		t.Fatal(err)
	}
	if !pl.Editable || pl.Name != "Road Trip (Fake)" || pl.Owner != "Jane Placeholder" {
		t.Errorf("playlist = %+v", pl)
	}
	if !slices.Equal(pl.Songs, []string{"fakevideo02", "fakevideo01"}) || len(songs) != 2 {
		t.Errorf("songs = %q", pl.Songs)
	}
	if !slices.Equal(pl.EntryIDs, []string{"FAKESETVIDEO0001", "FAKESETVIDEO0002"}) {
		t.Errorf("entries = %q", pl.EntryIDs)
	}

	// Another's playlist has no entries, nor does Liked music.
	for _, id := range []string{playlistID, catalog.LikedID} {
		pl, _, err := c.Playlist(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if pl.Editable || pl.EntryIDs != nil {
			t.Errorf("%s: Editable %v, entries %d", id, pl.Editable, len(pl.EntryIDs))
		}
	}
}

func TestPlaylistEdits(t *testing.T) {
	c, s := signedIn(t, nil)
	pl, err := c.CreatePlaylist(t.Context(), "Trip Mix", catalog.PrivacyUnlisted, "fakevideo01")
	if err != nil {
		t.Fatal(err)
	}
	if pl.ID != "PLfakecreated0001" || pl.Name != "Trip Mix" || !pl.Editable || pl.Songs != nil {
		t.Errorf("created %+v", pl)
	}
	if pl, err := c.CreatePlaylist(t.Context(), "Trip Mix", catalog.PrivacyPrivate, ""); err != nil ||
		pl.ID != "PLfakecreated0001" || pl.Name != "Trip Mix" || !pl.Editable {
		t.Errorf("created %+v without a song, %v", pl, err)
	}
	entry, err := c.AddToPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo03")
	if err != nil || entry != "FAKESETVIDEO0003" {
		t.Errorf("AddToPlaylist = %q, %v", entry, err)
	}
	// "VL" names a playlist too.
	if err := c.RemoveFromPlaylist(t.Context(), "VLPLfakeplaylist0001", "fakevideo01", "FAKESETVIDEO0002"); err != nil {
		t.Error(err)
	}
	want := []served{{createKey, live}, {createEmptyKey, live}, {addKey, live}, {removeKey, live}}
	if got := s.served(); !slices.Equal(got, want) {
		t.Errorf("served %v, want %v", got, want)
	}
}

func TestPlaylistEditFailures(t *testing.T) {
	c, s := signedIn(t, nil)
	// A song the playlist holds already fails, as without dedupeOption.
	if _, err := c.AddToPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo02"); !errors.Is(err, catalog.ErrInPlaylist) {
		t.Errorf("adding a song again: err = %v, want ErrInPlaylist", err)
	}
	s.failWith(addKey, http.StatusForbidden)
	if _, err := c.AddToPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo03"); err == nil ||
		errors.Is(err, catalog.ErrSignedOut) || errors.Is(err, catalog.ErrInPlaylist) {
		t.Errorf("403: err = %v", err)
	}
	s.reset()
	// What lacks a name, privacy or entry asks nothing.
	if _, err := c.CreatePlaylist(t.Context(), " ", catalog.PrivacyPrivate, "fakevideo01"); err == nil {
		t.Error("created a playlist without a name")
	}
	if _, err := c.CreatePlaylist(t.Context(), "Trip Mix", 0, "fakevideo01"); err == nil {
		t.Error("created a playlist without a privacy")
	}
	if err := c.RemoveFromPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo01", ""); err == nil {
		t.Error("removed a song without its entry")
	}
	if got := s.served(); len(got) != 0 {
		t.Errorf("served %v", got)
	}
}

func TestPlaylistEditsSignedOut(t *testing.T) {
	c, s := accountClient(t, nil)
	_, createErr := c.CreatePlaylist(t.Context(), "Trip Mix", catalog.PrivacyPrivate, "fakevideo01")
	_, addErr := c.AddToPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo03")
	removeErr := c.RemoveFromPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo01", "FAKESETVIDEO0002")
	for _, err := range []error{createErr, addErr, removeErr} {
		if !errors.Is(err, catalog.ErrSignedOut) {
			t.Errorf("err = %v, want ErrSignedOut", err)
		}
	}
	if got := s.served(); len(got) != 0 {
		t.Errorf("served %v", got)
	}

	// An expired session is answered as a visitor.
	if _, err := c.SignIn(t.Context(), testCookie); err != nil {
		t.Fatal(err)
	}
	signWith(c.api.Auth, mustParse(t, expiredCookie))
	if _, err := c.AddToPlaylist(t.Context(), "PLfakeplaylist0001", "fakevideo03"); !errors.Is(err, catalog.ErrSignedOut) {
		t.Errorf("expired: err = %v, want ErrSignedOut", err)
	}
}
