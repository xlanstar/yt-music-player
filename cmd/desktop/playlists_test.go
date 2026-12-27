package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"yt-music-player/internal/catalog"

	"github.com/egoist/mygo/ui"
)

func choosePath(t *testing.T, tt *ui.Tester, path ...string) {
	t.Helper()
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
}

func rightClick(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	if err := tt.RightClick(s); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
}

// playlistSongs returns playlist id's songs as the catalog has them.
func playlistSongs(t *testing.T, a *app, id string) []string {
	t.Helper()
	pl, ok := a.cat.Playlist(id)
	if !ok {
		t.Fatalf("no playlist %q", id)
	}
	return pl.Songs
}

// Add to playlist lists the account's own playlists, not another's; a
// song added shows at the end of the playlist's page fetched before.
func TestAddToPlaylistFromSongMenu(t *testing.T) {
	a, q := testApp(t)
	a.panel.isShown = false
	tt := newTester(a)
	settleLoads(t, tt, a, q)
	const own = "late-night-drive"
	a.router.Push(playlistPath(own))
	settleLoads(t, tt, a, q)
	before := playlistSongs(t, a, own)
	a.router.Push(pathHome)
	settleLoads(t, tt, a, q)

	var s catalog.Song
	for _, it := range a.loader.Home().Shelves[0].Items {
		if !slices.Contains(before, it.Song.ID) {
			s = it.Song
			break
		}
	}
	rightClick(t, tt, rowLabel(s))
	if err := tt.ChooseMenuItem("Add to playlist", "Indie Discoveries"); err == nil {
		t.Error("another's playlist is offered")
	}
	choosePath(t, tt, "Add to playlist", "Late Night Drive")
	settleLoads(t, tt, a, q)
	if !toasted(tt, "Added to “Late Night Drive”") {
		t.Errorf("announced %q", tt.Announcements())
	}
	if got := playlistSongs(t, a, own); !slices.Equal(got, append(slices.Clone(before), s.ID)) {
		t.Errorf("playlist %q, want %q and %q", got, before, s.ID)
	}
	a.router.Push(playlistPath(own))
	settleLoads(t, tt, a, q)
	if !tt.HasText(s.Title) {
		t.Errorf("the page lacks %q, texts %q", s.Title, tt.Texts())
	}

	// Again, it asks nothing and says so.
	a.router.Push(pathHome)
	settleLoads(t, tt, a, q)
	rightClick(t, tt, rowLabel(s))
	choosePath(t, tt, "Add to playlist", "Late Night Drive")
	if !toasted(tt, "Already in “Late Night Drive”") {
		t.Errorf("announced %q", tt.Announcements())
	}

	// So says ytmd of a playlist not fetched.
	held := playlistSongs(t, a, "deep-focus")
	for _, it := range a.loader.Home().Shelves[0].Items {
		if slices.Contains(held, it.Song.ID) {
			s = it.Song
			break
		}
	}
	rightClick(t, tt, rowLabel(s))
	choosePath(t, tt, "Add to playlist", "Deep Focus")
	settleLoads(t, tt, a, q)
	if !toasted(tt, "Already in “Deep Focus”") {
		t.Errorf("announced %q", tt.Announcements())
	}
}

// New playlist… from the song playing opens a dialog: Create, with a name,
// makes a private playlist holding the song, first in the sidebar.
func TestNewPlaylistFromNowPlaying(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	s := a.currentSong()
	click(t, tt, "More")
	choosePath(t, tt, "Add to playlist", "New playlist…")
	if !a.newPlaylist.isOpen || !tt.HasText("“"+s.Title+"” goes in it first.") {
		t.Fatalf("no dialog, texts %q", tt.Texts())
	}
	if info, ok := tt.AccessByRole(ui.RoleButton, "Create"); !ok || !info.Disabled {
		t.Error("Create is enabled without a name")
	}
	tt.Type("Road Trip")
	frames(tt, 2)
	click(t, tt, "Create")
	frames(tt, 2)
	if a.newPlaylist.isOpen {
		t.Error("the dialog stayed open")
	}
	created := catalog.Playlist{ID: "ada-new", Name: "Road Trip", Owner: ada.Name, Editable: true}
	answer(t, tt, q, src.Next(t, tt.Frame, "create", "Road Trip/"+s.ID+"/1"), reply{Playlist: created})
	settleLoads(t, tt, a, q)
	if !toasted(tt, "Added to “Road Trip”") {
		t.Errorf("announced %q", tt.Announcements())
	}
	if lib := libraryIDs(a.cat); !slices.Equal(lib, []string{"ada-new", "ada-mix"}) {
		t.Errorf("library %q", lib)
	}

	// Unlisted, and Enter creates it too.
	click(t, tt, "More")
	choosePath(t, tt, "Add to playlist", "New playlist…")
	tt.Type("Shared")
	click(t, tt, "Unlisted")
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	answer(t, tt, q, src.Next(t, tt.Frame, "create", "Shared/"+s.ID+"/2"), reply{Err: errors.New("refused")})
	settleLoads(t, tt, a, q)
	if !toasted(tt, "Couldn’t create “Shared”") {
		t.Errorf("announced %q", tt.Announcements())
	}
}

// The sidebar's New playlist opens the same dialog for no song, also after
// one for a song was cancelled: Create makes an empty playlist, first in the
// sidebar, whose page says so.
func TestNewPlaylistFromSidebar(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	click(t, tt, "More")
	choosePath(t, tt, "Add to playlist", "New playlist…")
	tt.Type("Dropped")
	click(t, tt, "Cancel")
	frames(tt, 2)

	clickAccess(t, tt, ui.RoleButton, "New playlist")
	if !a.newPlaylist.isOpen || !tt.HasText("Create") {
		t.Fatalf("no dialog, texts %q", tt.Texts())
	}
	for _, s := range tt.Texts() {
		if strings.Contains(s, "goes in it first") {
			t.Errorf("the dialog says %q for no song", s)
		}
	}
	tt.Type("Road Trip")
	frames(tt, 2)
	click(t, tt, "Create")
	frames(tt, 2)
	if a.newPlaylist.isOpen {
		t.Error("the dialog stayed open")
	}
	created := catalog.Playlist{ID: "ada-new", Name: "Road Trip", Owner: ada.Name, Editable: true}
	answer(t, tt, q, src.Next(t, tt.Frame, "create", "Road Trip//1"), reply{Playlist: created})
	settleLoads(t, tt, a, q)
	if !toasted(tt, "Created “Road Trip”") || toasted(tt, "Added to") {
		t.Errorf("announced %q", tt.Announcements())
	}
	if lib := libraryIDs(a.cat); !slices.Equal(lib, []string{"ada-new", "ada-mix"}) {
		t.Errorf("library %q", lib)
	}

	clickAccess(t, tt, ui.RoleButton, "Road Trip")
	wantPath(t, a, playlistPath(created.ID))
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", created.ID), reply{Playlist: created})
	settleLoads(t, tt, a, q)
	if !tt.HasText("Nothing here yet") {
		t.Errorf("the empty playlist's page, texts %q", tt.Texts())
	}
}

// Remove from playlist, on a page of the account's own playlist, takes the
// song out at once; a failure puts it back.
func TestRemoveFromPlaylistPage(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	own := catalog.Playlist{
		ID: "ada-own", Name: "Night Shift", Owner: ada.Name, Songs: []string{"far-1", "far-2"},
		EntryIDs: []string{"e1", "e2"}, Editable: true,
	}
	a.router.Push(playlistPath(own.ID))
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", own.ID), reply{Playlist: own, Songs: remoteTracks})
	row := rowLabel(remoteTracks[1])
	rightClick(t, tt, row)
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to album", "Unlike", "Add to playlist", "-", "Remove from playlist")
	chooseMenuItem(t, tt, "Remove from playlist")
	c := src.Next(t, tt.Frame, "remove", "ada-own/far-2/e2")
	if got := playlistSongs(t, a, own.ID); !slices.Equal(got, []string{"far-1"}) || tt.HasText(remoteTracks[1].Title) {
		t.Errorf("songs %q while removing", got)
	}
	answer(t, tt, q, c, reply{Err: errors.New("refused")})
	settleLoads(t, tt, a, q)
	if got := playlistSongs(t, a, own.ID); !slices.Equal(got, own.Songs) || !tt.HasText(remoteTracks[1].Title) {
		t.Errorf("songs %q after a failure", got)
	}
	if !toasted(tt, "Couldn’t remove the song from “Night Shift”") {
		t.Errorf("announced %q", tt.Announcements())
	}

	rightClick(t, tt, row)
	chooseMenuItem(t, tt, "Remove from playlist")
	answer(t, tt, q, src.Next(t, tt.Frame, "remove", "ada-own/far-2/e2"), reply{})
	settleLoads(t, tt, a, q)
	if got := playlistSongs(t, a, own.ID); !slices.Equal(got, []string{"far-1"}) {
		t.Errorf("songs %q once removed", got)
	}

	// Another's playlist offers no removal.
	a.router.Push(playlistPath("remote-list"))
	other := remoteList
	other.Songs = []string{"far-1"}
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", "remote-list"), reply{Playlist: other, Songs: remoteTracks[:1]})
	rightClick(t, tt, rowLabel(remoteTracks[0]))
	if slices.Contains(tt.Menu(), "Remove from playlist") {
		t.Errorf("menu %q on another's playlist", tt.Menu())
	}

	// Nor the account's own without its entries, as the library says it
	// before its page refetches after a sign-in.
	unfetched := own
	unfetched.ID, unfetched.EntryIDs = "ada-unfetched", nil
	a.router.Push(playlistPath(unfetched.ID))
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", unfetched.ID), reply{Playlist: unfetched, Songs: remoteTracks})
	rightClick(t, tt, rowLabel(remoteTracks[0]))
	if slices.Contains(tt.Menu(), "Remove from playlist") {
		t.Errorf("menu %q without entries", tt.Menu())
	}
}

// Signed out, neither songs nor the sidebar offer playlists; the sidebar's
// keep their place once signed in.
func TestPlaylistMenusSignedOut(t *testing.T) {
	_, a, _, tt := signedOutApp(t)
	click(t, tt, "More")
	if got := tt.Menu(); slices.Contains(got, "Add to playlist") {
		t.Errorf("menu %q signed out", got)
	}
	if a.session.IsSignedIn() {
		t.Error("signed in")
	}
	if _, ok := tt.Access("New playlist"); ok {
		t.Error("the sidebar offers a new playlist signed out")
	}
	_, _, _, signedIn := signedInApp(t)
	out, in := sidebarLiked(t, tt), sidebarLiked(t, signedIn)
	if out != in {
		t.Errorf("the sidebar's playlists start at %v signed out, %v signed in", out, in)
	}
}

// sidebarLiked is where the sidebar shows Liked music.
func sidebarLiked(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, "Liked music")
	if !ok {
		t.Fatalf("no Liked music in %q", tt.Texts())
	}
	return info.Bounds
}
