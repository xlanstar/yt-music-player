package main

import (
	"slices"
	"testing"
	"yt-music-player/internal/catalog"

	"github.com/egoist/mygo/ui"
)

// wantMenu wants the menu shown to list items, "-" a separator.
func wantMenu(t *testing.T, tt *ui.Tester, items ...string) {
	t.Helper()
	if got := tt.Menu(); !slices.Equal(got, items) {
		t.Fatalf("menu %q, want %q", got, items)
	}
}

func chooseMenuItem(t *testing.T, tt *ui.Tester, item string) {
	t.Helper()
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
}

// quickPick is the Home's quick pick i, with the panel hidden: its More
// is then the only one.
func quickPick(t *testing.T, i int) (*app, *ui.Tester, catalog.Song) {
	t.Helper()
	a := idleApp(t)
	a.panel.isShown = false
	tt := newTester(a)
	frames(tt, 2)
	return a, tt, a.loader.Home().Shelves[0].Items[i].Song
}

// The pointer leaving the row for its menu keeps the menu, whose Play next
// puts the song after the current one.
func TestSongRowMenuPlaysNext(t *testing.T) {
	a, tt, s := quickPick(t, 4)
	hover(t, tt, rowLabel(s))
	click(t, tt, "More")
	like := "Like"
	if a.session.IsLiked(s.ID) {
		like = "Unlike"
	}
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to album", like)
	item := find(t, tt, "Play next")
	tt.Move(item.X+item.W/2, item.Y+item.H/2)
	frames(tt, 3)
	click(t, tt, "Play next")
	frames(tt, 2)
	if tt.Menu() != nil {
		t.Errorf("the menu stayed open: %q", tt.Menu())
	}
	settled(t, a)
	queue, at := a.mirror.Queue(), a.mirror.State().Index
	if at+1 >= len(queue) || queue[at+1] != s.ID {
		t.Errorf("queue %q at %d, want %q next", queue, at, s.ID)
	}
	if !toasted(tt, "“"+s.Title+"” plays next") {
		t.Errorf("announced %q", tt.Announcements())
	}
}

// Go to album opens the song's album, whose own rows go to no album.
func TestSongRowMenuGoesToAlbum(t *testing.T) {
	a, tt, s := quickPick(t, 2)
	if err := tt.RightClick(rowLabel(s)); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	chooseMenuItem(t, tt, "Go to album")
	wantPath(t, a, albumPath(s.AlbumID))
	frames(tt, 2)
	if err := tt.RightClick(rowLabel(s)); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Like")
}

// A row on the Queue page offers Remove, not Add to queue; Shift+F10 opens
// the menu of the row with the focus.
func TestQueueRowMenuRemoves(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	click(t, tt, rowLabel(songs[2]))
	frames(tt, 2)
	tt.Key(ui.Shift, ui.KeyF10)
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "-", "Go to album", "Like", "-", "Remove from queue")
	chooseMenuItem(t, tt, "Remove from queue")
	want := slices.Delete(slices.Clone(songs), 2, 3)
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	frames(tt, 2)
	if !toasted(tt, "Removed “"+songs[2].Title+"” from the queue") {
		t.Errorf("announced %q", tt.Announcements())
	}
}

// Like in the menu says Unlike while liked, and unlikes through ytmd.
func TestSongRowMenuUnlikes(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	a.router.Push(pathLiked)
	frames(tt, 2)
	if err := tt.RightClick("Dead Air by Nova Static"); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to album", "Unlike")
	chooseMenuItem(t, tt, "Unlike")
	c := src.Next(t, tt.Frame, "like", "-far-2")
	if a.session.IsLiked("far-2") {
		t.Error("still liked")
	}
	answer(t, tt, q, c, reply{})
}

// The keys reach a row's More past Like and Add to queue, and Enter opens
// its menu.
func TestSongRowMenuOpensWithEnter(t *testing.T) {
	_, tt, s := quickPick(t, 4)
	click(t, tt, rowLabel(s))
	frames(tt, 2)
	for range 3 {
		tt.Key(0, ui.KeyRight)
		frames(tt, 1)
	}
	if !tt.Focused("More") {
		t.Fatal("the keys reach no More")
	}
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	if got := tt.Menu(); len(got) == 0 || got[0] != "Play next" {
		t.Fatalf("menu %q after Enter", got)
	}
	tt.Key(0, ui.KeyEscape)
	frames(tt, 2)
	if tt.Menu() != nil || !tt.Focused("More") {
		t.Errorf("Escape left menu %q, the focus not on More", tt.Menu())
	}
}
