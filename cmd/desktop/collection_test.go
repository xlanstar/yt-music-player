package main

import (
	"fmt"
	"slices"
	"testing"
	"yt-music-player/internal/catalog"

	"github.com/egoist/mygo/ui"
)

const likedEmpty = "Songs you like will show up here."

// Only Liked music says what fills it: likes fill no other playlist or
// album.
func TestEmptyPlaylist(t *testing.T) {
	src, a, q := scriptedApp(t)
	tt := newTester(a)
	a.router.Push(playlistPath("blank"))
	pl := catalog.Playlist{ID: "blank", Name: "Blank Tape", Owner: "Lan"}
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", "blank"), reply{Playlist: pl})
	if !tt.HasText("Blank Tape") || !tt.HasText("Nothing here yet") || tt.HasText(likedEmpty) {
		t.Errorf("empty playlist wrong, texts %q", tt.Texts())
	}
	for _, info := range tt.AccessAll() {
		if info.Name == "Play" && info.Bounds.Y < find(t, tt, "Nothing here yet").Y && !info.Disabled {
			t.Error("Play offers to play nothing")
		}
	}
}

// An album's artist is shown by their picture, never by their initials.
func TestAlbumArtistPicture(t *testing.T) {
	s := newImageServer(t)
	for _, tc := range []struct {
		name string
		art  catalog.Art
	}{
		{"known", catalog.Art(s.URL + "/green.png")},
		{"unknown", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, a, q := scriptedApp(t)
			tt := newTester(a)
			album := remoteAlbum
			album.ArtistArt = tc.art
			a.router.Push(albumPath(album.ID))
			answer(t, tt, q, src.Next(t, tt.Frame, "album", album.ID), reply{Album: album, Songs: remoteTracks})
			if tt.HasText("NS") {
				t.Error("the artist's initials show")
			}
			if tc.art == "" {
				return
			}
			waitPost(t, tt, q)
			settleMotion(t, tt)
			if n := pixels(tt, green); n < 300 || n > ownerAvatar*ownerAvatar {
				t.Errorf("%d pixels of the artist's picture, want a disc %d wide", n, ownerAvatar)
			}
		})
	}
}

// More opens from the keys too: Enter, then Enter on its first item, Play
// next, puts the album's songs after the current one, in order.
func TestCollectionMenuPlaysNext(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown = false
	tt := newTester(a)
	album := a.cat.Albums[1]
	a.router.Push(albumPath(album.ID))
	frames(tt, 3)
	// Tab reaches the header's buttons at Play, and End goes to the last,
	// More. Focused also matches the list around them, rows and all.
	tracks := a.cat.AlbumTracks(album.ID)
	row := rowLabel(tracks[0])
	for range 30 {
		tt.Key(0, ui.KeyTab)
		if tt.Focused("Play") && !tt.Focused(row) {
			break
		}
	}
	tt.Key(0, ui.KeyEnd)
	frames(tt, 2)
	if !tt.Focused("More") || tt.Focused(row) {
		t.Fatal("the keys reach no More")
	}
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "Add to queue")
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	settled(t, a)
	queue, at := a.mirror.Queue(), a.mirror.State().Index
	for i, s := range tracks {
		if at+1+i >= len(queue) || queue[at+1+i] != s.ID {
			t.Fatalf("queue %q at %d, want %v next", queue, at, tracks)
		}
	}
	if !toasted(tt, "2 songs play next") {
		t.Errorf("announced %q", tt.Announcements())
	}
	// Space opens it again, and Escape closes it.
	tt.Key(0, ui.KeySpace)
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "Add to queue")
	tt.Key(0, ui.KeyEscape)
	frames(tt, 2)
	if tt.Menu() != nil {
		t.Errorf("Escape left the menu open: %q", tt.Menu())
	}
}

// Play on an album queues all its songs, from the first, rather than
// only the first after what was playing.
func TestCollectionPlayQueuesAllSongs(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown = false
	tt := newTester(a)
	album := a.cat.Albums[1]
	a.router.Push(albumPath(album.ID))
	frames(tt, 3)
	click(t, tt, "Play")
	settled(t, a)
	var want []string
	for _, s := range a.cat.AlbumTracks(album.ID) {
		want = append(want, s.ID)
	}
	if len(want) < 2 {
		t.Fatalf("album %q has too few songs", want)
	}
	if got := a.mirror.Queue(); !slices.Equal(got, want) {
		t.Errorf("queue %q, want %q", got, want)
	}
	wantPlaying(t, a, want[0])
}

// Whatever the window's width, a table's titles keep their room, and no
// column reaches over another: the album, then the cover, give theirs up.
func TestTableKeepsTitles(t *testing.T) {
	for _, page := range []struct {
		name string
		open func(a *app) []catalog.Song
	}{
		{"Queue", func(a *app) []catalog.Song {
			a.router.Push(pathQueue)
			return queued(t, a)
		}},
		{"Playlist", func(a *app) []catalog.Song {
			pl := a.cat.Playlists[0]
			a.router.Push(playlistPath(pl.ID))
			return a.cat.SongsByID(pl.Songs)
		}},
	} {
		// The minimum window with the panel open leaves 380 px, the
		// narrowest a table gets.
		for _, width := range []int{1040, 1100, 1160, 1360} {
			t.Run(fmt.Sprint(page.name, "/", width), func(t *testing.T) {
				a := idleApp(t)
				tt := ui.NewTester(a.view, width, 680)
				tt.SetTitleBar(ui.TitleBar{Height: a.theme.Layout.TitleBar, Left: 78})
				songs := page.open(a)
				frames(tt, 3)
				settle(t, tt, "the page change's motions", func() bool { return !tt.FramePending() })
				if !a.panelOpen() {
					t.Fatal("the panel is shut")
				}
				s := songs[0]
				button, ok := tt.AccessByRole(ui.RoleButton, rowLabel(s))
				if !ok {
					t.Fatalf("no row for %q in %q", s.Title, tt.Texts())
				}
				title, duration := find(t, tt, s.Title), find(t, tt, clock(s.Seconds))
				if title.W < titleMinWidth {
					t.Errorf("title %v, want at least %v wide", title, float32(titleMinWidth))
				}
				if title.X < button.Bounds.X+numberColumn+tableGap() {
					t.Errorf("title %v over the number, row's cells from %v", title, button.Bounds)
				}
				end := title.X + title.W
				if album, ok := tt.Find(s.Album); ok {
					if album.X < end {
						t.Errorf("album %v over the title ending at %v", album, end)
					}
					end = album.X + album.W
				}
				if duration.X < end {
					t.Errorf("duration %v over what ends at %v", duration, end)
				}
				_, hasAlbumHead := tt.Find("ALBUM")
				if _, hasAlbum := tt.Find(s.Album); hasAlbum != hasAlbumHead {
					t.Errorf("album column head %v, cells %v", hasAlbumHead, hasAlbum)
				}
			})
		}
	}
}
