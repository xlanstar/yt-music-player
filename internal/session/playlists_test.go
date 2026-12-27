package session

import (
	"errors"
	"slices"
	"testing"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/notice"
)

// adaOwn is a playlist of Ada's, its page fetched.
var adaOwn = catalog.Playlist{
	ID: "ada-own", Name: "Night Shift", Songs: []string{"far-1", "far-2"}, EntryIDs: []string{"e1", "e2"},
	Editable: true,
}

func withOwnPlaylist(t *testing.T) *fixture {
	t.Helper()
	f := signedIn(t)
	f.cat.Add(nil, nil, []catalog.Playlist{adaOwn})
	f.fetches.Set(playlistRes(adaOwn.ID), fetchstate.Fetch{State: fetchstate.Loaded})
	return f
}

func playlistOf(t *testing.T, f *fixture, id string) catalog.Playlist {
	t.Helper()
	pl, ok := f.cat.Playlist(id)
	if !ok {
		t.Fatalf("no playlist %q", id)
	}
	return pl
}

func TestAddToPlaylist(t *testing.T) {
	f := withOwnPlaylist(t)
	far3 := catalog.Song{ID: "far-3", Title: "Static"}
	f.cat.Add([]catalog.Song{far3}, nil, nil)
	f.s.AddToPlaylist(adaOwn.ID, "far-3")
	add := f.d.next(t, "add ada-own/far-3")
	if add.song == nil || *add.song != far3 || !f.s.IsBusy() {
		t.Errorf("add described %+v; busy %v", add.song, f.s.IsBusy())
	}
	add.done(nil)
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindInfo, Title: notice.PlaylistAdded, Args: []string{"Night Shift"}, Topic: notice.TopicPlaylist,
	})
	// The event that follows puts it at the end of the playlist fetched.
	gen := f.cat.Gen()
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: adaOwn.ID}, SongID: "far-3", EntryID: "e3"})
	pl := playlistOf(t, f, adaOwn.ID)
	if !slices.Equal(pl.Songs, []string{"far-1", "far-2", "far-3"}) || !slices.Equal(pl.EntryIDs, []string{"e1", "e2", "e3"}) ||
		f.cat.Gen() == gen || f.s.IsBusy() {
		t.Errorf("playlist %q, %q", pl.Songs, pl.EntryIDs)
	}

	// A song it holds already asks nothing.
	f.s.AddToPlaylist(adaOwn.ID, "far-1")
	f.d.take(t)
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindInfo, Title: notice.PlaylistHasSong, Args: []string{"Night Shift"}, Topic: notice.TopicPlaylist,
	})

	// One the playlist not fetched holds already says so, as the daemon does.
	f.cat.Add(nil, nil, []catalog.Playlist{{ID: "ada-other", Name: "Day Shift", Editable: true}})
	f.s.AddToPlaylist("ada-other", "far-1")
	f.d.next(t, "add ada-other/far-1").done(catalog.ErrInPlaylist)
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindInfo, Title: notice.PlaylistHasSong, Args: []string{"Day Shift"}, Topic: notice.TopicPlaylist,
	})

	// A failure says why; a sign-out, to sign in.
	f.s.AddToPlaylist(adaOwn.ID, "far-4")
	f.d.next(t, "add ada-own/far-4").done(errors.New("refused"))
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindFailure, Title: notice.PlaylistAddFailed, Detail: notice.Reason,
		Args: []string{"Night Shift", "refused"}, Topic: notice.TopicPlaylist,
	})
	f.s.AddToPlaylist(adaOwn.ID, "far-4")
	f.d.next(t, "add ada-own/far-4").done(catalog.ErrSignedOut)
	wantNotices(t, f, signInForPlaylists())
}

// Another front-end's add describes the song, which a playlist fetched
// shows; one not fetched waits for its fetch, and a fetch in flight is
// made again.
func TestApplyPlaylistEditAdded(t *testing.T) {
	f := withOwnPlaylist(t)
	far5 := catalog.Song{ID: "far-5", Title: "Telemetry"}
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: adaOwn.ID}, SongID: "far-5", EntryID: "e5", Song: &far5})
	if got, ok := f.cat.Song("far-5"); !ok || got != far5 {
		t.Errorf("song %+v, %v", got, ok)
	}
	if pl := playlistOf(t, f, adaOwn.ID); pl.Songs[len(pl.Songs)-1] != "far-5" {
		t.Errorf("songs %q", pl.Songs)
	}

	f.cat.Add(nil, nil, []catalog.Playlist{{ID: "ada-other", Editable: true}})
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: "ada-other"}, SongID: "far-5", EntryID: "e6"})
	if pl := playlistOf(t, f, "ada-other"); pl.Songs != nil {
		t.Errorf("a playlist not fetched got %q", pl.Songs)
	}
	f.fetches.Set(playlistRes("ada-other"), fetchstate.Fetch{State: fetchstate.Loading})
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: "ada-other"}, SongID: "far-5", EntryID: "e6"})
	wantState(t, f, playlistRes("ada-other"), fetchstate.Idle)
}

func TestCreatePlaylist(t *testing.T) {
	f := signedIn(t)
	f.s.CreatePlaylist("  ", catalog.PrivacyPrivate, "far-1")
	f.s.CreatePlaylist(" Road Trip ", catalog.PrivacyPrivate, "far-1")
	f.d.next(t, "create Road Trip/far-1").created(catalog.Playlist{ID: "ada-new"}, nil)
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindInfo, Title: notice.PlaylistAdded, Args: []string{"Road Trip"}, Topic: notice.TopicPlaylist,
	})
	created := catalog.Playlist{ID: "ada-new", Name: "Road Trip", Owner: ada.Name, Editable: true}
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: created, SongID: "far-1", Created: true})
	lib := f.cat.LibraryPlaylists()
	if len(lib) != 2 || lib[0].ID != "ada-new" || !lib[0].Editable || lib[1].ID != adaMix.ID {
		t.Errorf("library %+v", lib)
	}
	// Its page fetches its songs.
	wantState(t, f, playlistRes("ada-new"), fetchstate.Idle)

	f.s.CreatePlaylist("Road Trip", catalog.PrivacyPrivate, "far-1")
	f.d.next(t, "create Road Trip/far-1").created(catalog.Playlist{}, errors.New("refused"))
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindFailure, Title: notice.PlaylistCreateFailed, Detail: notice.Reason,
		Args: []string{"Road Trip", "refused"}, Topic: notice.TopicPlaylist,
	})
}

// A playlist made without a song says it was made, not added to; the first
// song added to it, once its page is fetched, shows.
func TestCreateEmptyPlaylist(t *testing.T) {
	f := signedIn(t)
	f.s.CreatePlaylist("  ", catalog.PrivacyPrivate, "")
	f.s.CreatePlaylist("Road Trip", catalog.PrivacyPrivate, "")
	created := catalog.Playlist{ID: "ada-new", Name: "Road Trip", Owner: ada.Name, Editable: true}
	f.d.next(t, "create Road Trip/").created(created, nil)
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindInfo, Title: notice.PlaylistCreated, Args: []string{"Road Trip"}, Topic: notice.TopicPlaylist,
	})
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: created, Created: true})
	if lib := f.cat.LibraryPlaylists(); len(lib) != 2 || lib[0].ID != "ada-new" || len(lib[0].Songs) != 0 {
		t.Errorf("library %+v", lib)
	}
	f.fetches.Set(playlistRes(created.ID), fetchstate.Fetch{State: fetchstate.Loaded})
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: created.ID}, SongID: "far-1", EntryID: "e1"})
	if pl := playlistOf(t, f, created.ID); !slices.Equal(pl.Songs, []string{"far-1"}) || !slices.Equal(pl.EntryIDs, []string{"e1"}) {
		t.Errorf("songs %q, entries %q", pl.Songs, pl.EntryIDs)
	}
}

// A playlist created while the library's fetch is in flight is fetched
// with it: that fetch may have been answered before.
func TestCreatePlaylistRefetchesLibrary(t *testing.T) {
	f := signedIn(t)
	f.s.Retry(LibraryRes)
	stale := f.src.Next(t, nil, "library", "")
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: "ada-new"}, Created: true})
	if stale.Ctx.Err() == nil {
		t.Error("the fetch in flight goes on")
	}
	f.answer(t, "library", "", catalogtest.Reply{Library: adaLibrary()})
	stale.Reply <- catalogtest.Reply{}
	wantState(t, f, LibraryRes, fetchstate.Loaded)
}

func TestRemoveFromPlaylist(t *testing.T) {
	f := withOwnPlaylist(t)
	f.s.RemoveFromPlaylist(adaOwn.ID, "far-2", 1)
	remove := f.d.next(t, "remove ada-own/far-2/e2")
	// Gone at once.
	if pl := playlistOf(t, f, adaOwn.ID); !slices.Equal(pl.Songs, []string{"far-1"}) || !f.s.IsBusy() {
		t.Errorf("songs %q while removing", pl.Songs)
	}
	remove.done(nil)
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: adaOwn.ID}, SongID: "far-2", EntryID: "e2", Removed: true})
	if pl := playlistOf(t, f, adaOwn.ID); !slices.Equal(pl.Songs, []string{"far-1"}) || f.s.IsBusy() {
		t.Errorf("songs %q once removed", pl.Songs)
	}
	wantNotices(t, f)

	// A failure puts it back where it was and says why; a wrong place
	// finds the song's entry.
	f.s.RemoveFromPlaylist(adaOwn.ID, "far-1", 7)
	f.d.next(t, "remove ada-own/far-1/e1").done(errors.New("refused"))
	if pl := playlistOf(t, f, adaOwn.ID); !slices.Equal(pl.Songs, []string{"far-1"}) || !slices.Equal(pl.EntryIDs, []string{"e1"}) {
		t.Errorf("songs %q, entries %q after a failure", pl.Songs, pl.EntryIDs)
	}
	wantNotices(t, f, notice.Notice{
		Kind: notice.KindFailure, Title: notice.PlaylistRemoveFailed, Detail: notice.Reason,
		Args: []string{"Night Shift", "refused"}, Topic: notice.TopicPlaylist,
	})

	// Another's playlist, or a song it lacks, asks nothing.
	f.s.RemoveFromPlaylist(adaMix.ID, "far-1", 0)
	f.s.RemoveFromPlaylist(adaOwn.ID, "far-9", 0)
	f.d.take(t)
}

// A sign-in, of another account or the same again, makes the playlists
// no one's to edit until fetched again: their pages refetch with the
// account's entries.
func TestSwitchForgetsOwnPlaylists(t *testing.T) {
	for _, user := range []catalog.Account{grace, ada} {
		t.Run(user.Name, func(t *testing.T) {
			f := withOwnPlaylist(t)
			f.s.ApplyAccount(api.AccountEvent{Account: user, SignedIn: true, Switched: true})
			if pl := playlistOf(t, f, adaOwn.ID); pl.Editable || pl.EntryIDs != nil {
				t.Errorf("Ada's playlist for %s: %+v", user.Name, pl)
			}
			wantState(t, f, playlistRes(adaOwn.ID), fetchstate.Idle)
			f.takeFetches(t)
			f.s.RemoveFromPlaylist(adaOwn.ID, "far-1", 0)
			f.d.take(t)
		})
	}
}

// Signed out, an edit asks nothing but says to sign in.
func TestPlaylistEditsSignedOut(t *testing.T) {
	f := signedOut(t)
	f.cat.Add(nil, nil, []catalog.Playlist{adaOwn})
	f.s.CreatePlaylist("Road Trip", catalog.PrivacyPrivate, "far-1")
	f.s.AddToPlaylist(adaOwn.ID, "far-3")
	f.s.RemoveFromPlaylist(adaOwn.ID, "far-1", 0)
	f.d.take(t)
	wantNotices(t, f, signInForPlaylists(), signInForPlaylists(), signInForPlaylists())
	f.s.ApplyPlaylistEdit(api.PlaylistEdit{Playlist: catalog.Playlist{ID: "ada-new"}, Created: true})
	if len(f.cat.LibraryPlaylists()) != 0 {
		t.Error("an edit applied while signed out")
	}
}
