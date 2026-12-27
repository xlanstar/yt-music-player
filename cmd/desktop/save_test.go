package main

import (
	"errors"
	"slices"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/session"

	"github.com/egoist/mygo/ui"
)

const saveLabel = "Save to library"

// wantSave wants Save to library shown, pressed while saved.
func wantSave(t *testing.T, tt *ui.Tester, saved bool) {
	t.Helper()
	info, ok := tt.Access(saveLabel)
	if !ok || info.Disabled || info.Role != ui.RoleToggleButton || info.Checked != saved {
		t.Errorf("Save to library: %+v, %v; want pressed %v", info, ok, saved)
	}
}

// An album's Save to library is pressed while the library holds it; each
// press shows in the Library at once, and a failure takes it back.
func TestSaveAlbum(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	a.router.Push(albumPath(remoteAlbum.ID))
	answer(t, tt, q, src.Next(t, tt.Frame, "album", remoteAlbum.ID), reply{Album: remoteAlbum, Songs: remoteTracks})
	wantSave(t, tt, true)
	click(t, tt, saveLabel)
	frames(tt, 2)
	remove := src.Next(t, tt.Frame, "save album", "-"+remoteAlbum.ID)
	wantSave(t, tt, false)
	a.router.Push(libraryPath(tabAlbums))
	frames(tt, 2)
	if _, ok := tt.AccessByRole(ui.RoleButton, remoteAlbum.Title); ok {
		t.Error("the Library shows the album while it is taken out")
	}
	answer(t, tt, q, remove, reply{Err: errors.New("refused")})
	settleLoads(t, tt, a, q)
	if _, ok := tt.AccessByRole(ui.RoleButton, remoteAlbum.Title); !ok {
		t.Errorf("after a failure, the Library shows %q", tt.Texts())
	}
	if !toasted(tt, "Couldn’t remove “Far Signals” from your library") {
		t.Errorf("announced %q", tt.Announcements())
	}

	click(t, tt, "Back")
	frames(tt, 2)
	wantSave(t, tt, true)
	click(t, tt, saveLabel)
	frames(tt, 2)
	answer(t, tt, q, src.Next(t, tt.Frame, "save album", "-"+remoteAlbum.ID), reply{})
	settleLoads(t, tt, a, q)
	wantSave(t, tt, false)
	click(t, tt, saveLabel)
	frames(tt, 2)
	answer(t, tt, q, src.Next(t, tt.Frame, "save album", "+"+remoteAlbum.ID), reply{})
	settleLoads(t, tt, a, q)
	wantSave(t, tt, true)
}

// Another's playlist saved is first in the sidebar at once; the last of
// quick clicks decides.
func TestSavePlaylist(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	a.router.Push(playlistPath(remoteList.ID))
	shown := remoteList
	shown.Songs = []string{"far-1"}
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", remoteList.ID), reply{Playlist: shown, Songs: remoteTracks[:1]})
	wantSave(t, tt, false)
	click(t, tt, saveLabel)
	frames(tt, 2)
	save := src.Next(t, tt.Frame, "save playlist", "+"+remoteList.ID)
	if lib := libraryIDs(a.cat); !slices.Equal(lib, []string{remoteList.ID, adaMix.ID}) {
		t.Errorf("library %q while saving", lib)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, remoteList.Name); !ok {
		t.Error("the sidebar lacks the playlist while saving")
	}
	click(t, tt, saveLabel)
	frames(tt, 2)
	wantSave(t, tt, false)
	answer(t, tt, q, save, reply{})
	answer(t, tt, q, src.Next(t, tt.Frame, "save playlist", "-"+remoteList.ID), reply{})
	settleLoads(t, tt, a, q)
	wantSave(t, tt, false)
	if lib := libraryIDs(a.cat); !slices.Equal(lib, []string{adaMix.ID}) {
		t.Errorf("library %q", lib)
	}
}

// The account's own playlists and Liked music are in its library for good:
// they offer no Save.
func TestSaveNotOffered(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	for path, isOffered := range map[string]bool{
		playlistPath("late-night-drive"):  false,
		pathLiked:                         false,
		playlistPath("indie-discoveries"): true,
	} {
		a.router.Push(path)
		frames(tt, 2)
		if _, ok := tt.Access(saveLabel); ok != isOffered {
			t.Errorf("%s: Save to library offered %v", path, ok)
		}
	}
}

// Until the library is fetched, and while it failed, Save is disabled
// rather than say the album is not saved.
func TestSaveWithoutLibrary(t *testing.T) {
	src, a, q := accountApp(t)
	tt := newTester(a)
	a.router.Push(albumPath(remoteAlbum.ID))
	answer(t, tt, q, src.Next(t, tt.Frame, "account", ""), reply{Account: ada})
	calls := src.Take(t, tt.Frame, "library", "playlist LM", "album "+remoteAlbum.ID)
	answer(t, tt, q, calls["album "+remoteAlbum.ID], reply{Album: remoteAlbum, Songs: remoteTracks})
	wantDisabled := func(when string) {
		t.Helper()
		if info, ok := tt.Access(saveLabel); !ok || !info.Disabled {
			t.Errorf("%s: Save to library %+v, %v; want it disabled", when, info, ok)
		}
	}
	wantDisabled("loading")
	answer(t, tt, q, calls["playlist LM"], reply{Playlist: adaLikes, Songs: remoteTracks})
	answer(t, tt, q, calls["library"], reply{Err: errors.New("network is down")})
	settleLoads(t, tt, a, q)
	if a.fetches.Get(session.LibraryRes).State != fetchstate.Failed {
		t.Fatal("the library did not fail")
	}
	wantDisabled("failed")
	a.session.Retry(session.LibraryRes)
	answer(t, tt, q, src.Next(t, tt.Frame, "library", ""), reply{Library: catalog.Library{Albums: []catalog.Album{remoteAlbum}}})
	settleLoads(t, tt, a, q)
	wantSave(t, tt, true)
}

// Signed out, saving asks to sign in, as liking does, and never the source.
func TestSaveSignedOut(t *testing.T) {
	src, a, q, tt := signedOutApp(t)
	a.router.Push(albumPath(remoteAlbum.ID))
	answer(t, tt, q, src.Next(t, tt.Frame, "album", remoteAlbum.ID), reply{Album: remoteAlbum, Songs: remoteTracks})
	wantSave(t, tt, false)
	click(t, tt, saveLabel)
	frames(tt, 2)
	if !toasted(tt, "Sign in to save to your library") {
		t.Errorf("announced %q", tt.Announcements())
	}
	wantSave(t, tt, false)
	src.None(t, tt.Frame, 50*time.Millisecond)
}
