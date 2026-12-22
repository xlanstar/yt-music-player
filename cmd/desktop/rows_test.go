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
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to album", "Go to artist", like, "Add to playlist")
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

// moreButtons counts the More buttons built, one per row showing its
// actions.
func moreButtons(tt *ui.Tester) int {
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Name == "More" {
			n++
		}
	}
	return n
}

// A song in two shelves is two rows: the menu of one leaves the other's
// actions hidden, and stays as the pointer moves onto it.
func TestSongRowMenuKeepsToItsRow(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown = false
	h := *a.loader.Home()
	again := h.Shelves[0]
	again.Title = "Again"
	h.Shelves = append([]catalog.Shelf{h.Shelves[0], again}, h.Shelves[1:]...)
	a.loader.KeepHome(h)
	tt := newTester(a)
	frames(tt, 2)
	s := h.Shelves[0].Items[4].Song
	hover(t, tt, rowLabel(s))
	click(t, tt, "More")
	frames(tt, 2)
	if n := moreButtons(tt); n != 1 {
		t.Fatalf("%d More buttons, want the row's alone", n)
	}
	item := find(t, tt, "Play next")
	tt.Move(item.X+item.W/2, item.Y+item.H/2)
	frames(tt, 3)
	if got := tt.Menu(); len(got) == 0 || got[0] != "Play next" {
		t.Fatalf("menu %q with the pointer on it", got)
	}
	if n := moreButtons(tt); n != 1 {
		t.Errorf("%d More buttons with the pointer on the menu, want 1", n)
	}
}

// A menu whose row a reload took away is forgotten: the row back does
// not open it again.
func TestSongRowMenuGoesWithItsRow(t *testing.T) {
	a, tt, s := quickPick(t, 4)
	home := *a.loader.Home()
	hover(t, tt, rowLabel(s))
	click(t, tt, "More")
	frames(tt, 2)
	if tt.Menu() == nil {
		t.Fatal("More opened no menu")
	}
	a.loader.KeepHome(catalog.Home{Shelves: home.Shelves[1:]})
	frames(tt, 2)
	if a.rowMenu != (rowMenu{}) {
		t.Errorf("the row gone, rowMenu %+v", a.rowMenu)
	}
	tt.Move(0, 0)
	a.loader.KeepHome(home)
	frames(tt, 2)
	if got := tt.Menu(); got != nil {
		t.Errorf("menu %q back with its row", got)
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
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to artist", "Like", "Add to playlist")
}

// Go to artist opens the song's artist, whose own rows go to no artist.
func TestSongRowMenuGoesToArtist(t *testing.T) {
	a, q := testApp(t)
	a.panel.isShown = false
	tt := newTester(a)
	settleLoads(t, tt, a, q)
	s := a.loader.Home().Shelves[0].Items[2].Song
	if err := tt.RightClick(rowLabel(s)); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	chooseMenuItem(t, tt, "Go to artist")
	wantPath(t, a, artistPath(s.ArtistID))
	settleLoads(t, tt, a, q)
	if err := tt.RightClick(rowLabel(s)); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to album", "Like", "Add to playlist")
}

// A row on the Queue page offers Remove, not Add to queue; Shift+F10 opens
// the menu of the row with the focus, which goes to the next row, as
// Backspace gives it.
func TestQueueRowMenuRemoves(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	click(t, tt, rowLabel(songs[2]))
	frames(tt, 2)
	tt.Key(ui.Shift, ui.KeyF10)
	frames(tt, 2)
	wantMenu(t, tt, "Play next", "-", "Go to album", "Go to artist", "Like", "Add to playlist", "-", "Remove from queue")
	chooseMenuItem(t, tt, "Remove from queue")
	want := slices.Delete(slices.Clone(songs), 2, 3)
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	frames(tt, 2)
	if !toasted(tt, "Removed “"+songs[2].Title+"” from the queue") {
		t.Errorf("announced %q", tt.Announcements())
	}
	if !tt.Focused(rowLabel(songs[3])) {
		t.Error("the next row has no focus")
	}
}

// Remove in the menu of a row right-clicked leaves the focus where it was.
func TestQueueRowMenuRemovesKeepingTheFocus(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	tt.Key(ui.Cmd, ui.KeyK)
	frames(tt, 2)
	if err := tt.RightClick(rowLabel(songs[2])); err != nil {
		t.Fatal(err)
	}
	frames(tt, 2)
	chooseMenuItem(t, tt, "Remove from queue")
	if got := queued(t, a); len(got) != len(songs)-1 {
		t.Fatalf("%d songs queued, want %d", len(got), len(songs)-1)
	}
	frames(tt, 2)
	if !tt.Focused("Search") {
		t.Error("Search lost the focus")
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
	wantMenu(t, tt, "Play next", "Add to queue", "-", "Go to album", "Unlike", "Add to playlist")
	chooseMenuItem(t, tt, "Unlike")
	c := src.Next(t, tt.Frame, "like", "-far-2")
	if a.session.IsLiked("far-2") {
		t.Error("still liked")
	}
	answer(t, tt, q, c, reply{})
}

// The keys go from a hovered row's song to Like, Add to queue and More, no
// stop at its artist's link, and Enter opens More's menu.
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
