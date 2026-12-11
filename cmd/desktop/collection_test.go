package main

import (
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
