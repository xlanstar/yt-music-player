package main

import (
	"slices"
	"strings"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/theme"

	"github.com/egoist/mygo/ui"
)

// queueApp shows the Queue page over the placeholder's queue of 18 songs.
func queueApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := idleApp(t)
	tt := newTester(a)
	// The sidebar's pages are ⌘1 to ⌘4.
	tt.Key(ui.Cmd, ui.Key4)
	frames(tt, 2)
	wantPath(t, a, pathQueue)
	// Motions stand still on the Tester's clock: unfinished, the page
	// change's would have every input draw 20 frames.
	settle(t, tt, "the page change's motions", func() bool { return !tt.FramePending() })
	return a, tt
}

// rowLabel is a song row's name, as screen readers and Tester.Find read it.
func rowLabel(s catalog.Song) string { return s.Title + " by " + s.Artist }

// queued is the queue's songs, as the daemon describes them.
func queued(t *testing.T, a *app) []catalog.Song {
	t.Helper()
	settled(t, a)
	var songs []catalog.Song
	for _, id := range a.mirror.Queue() {
		s, ok := a.mirror.Song(id)
		if !ok {
			t.Fatalf("no song %q", id)
		}
		songs = append(songs, s)
	}
	return songs
}

func hover(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	r := find(t, tt, s)
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	frames(tt, 2)
}

// drag presses at (x, y) and lets go dy lower, in steps a frame each.
func drag(tt *ui.Tester, x, y, dy float32) {
	tt.Press(x, y)
	for i := 1; i <= 10; i++ {
		tt.Move(x, y+dy*float32(i)/10)
		tt.Frame()
	}
	tt.Release(x, y+dy)
	frames(tt, 2)
}

func TestQueuePageListsTheQueue(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	if len(songs) != 18 {
		t.Fatalf("%d songs queued, want the placeholder's 18", len(songs))
	}
	if !tt.HasText("18 songs · 66 min") || !tt.HasText("Clear up next") {
		t.Errorf("no header, texts %q", tt.Texts())
	}
	// In play order, numbered after the current song's equalizer.
	first, second := find(t, tt, rowLabel(songs[0])), find(t, tt, rowLabel(songs[1]))
	if second.Y <= first.Y || !tt.HasText("2") {
		t.Errorf("rows at %v and %v, texts %q", first, second, tt.Texts())
	}
	// The line under the title follows the language.
	inLanguage(t, "zh-Hant")
	frames(tt, 2)
	if !tt.HasText("18 首歌曲 · 66 分鐘") {
		t.Errorf("texts %q in Chinese", tt.Texts())
	}
}

func TestQueueRowJumpsToItsSong(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	click(t, tt, rowLabel(songs[3]))
	wantPlaying(t, a, songs[3].ID)
	if got := queued(t, a); !slices.Equal(got, songs) {
		t.Errorf("queue %v after a jump, want %v", got, songs)
	}
}

func TestQueueRemovesASong(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	hover(t, tt, rowLabel(songs[2]))
	click(t, tt, "Remove from queue")
	settled(t, a)
	frames(tt, 2)
	want := slices.Delete(slices.Clone(songs), 2, 3)
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	if !toasted(tt, "Removed “"+songs[2].Title+"” from the queue") {
		t.Errorf("no toast, announced %q", tt.Announcements())
	}
	if _, ok := tt.Find(rowLabel(songs[2])); ok {
		t.Error("the song removed still shows")
	}
}

// Backspace takes the focused row's song out, and the next row takes the
// focus, as ytm's cursor stays on the song after it.
func TestQueueBackspaceRemovesTheFocusedSong(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	click(t, tt, rowLabel(songs[4]))
	frames(tt, 2)
	if !tt.Focused(rowLabel(songs[4])) {
		t.Fatal("the row clicked has no focus")
	}
	tt.Key(0, ui.KeyBackspace)
	settled(t, a)
	frames(tt, 3)
	want := slices.Delete(slices.Clone(songs), 4, 5)
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	if !tt.Focused(rowLabel(songs[5])) {
		t.Errorf("the next row has no focus")
	}
	// The last row gives the focus back to the one before, once the rows
	// glided into place.
	tt.Advance(time.Second)
	last := len(want) - 1
	a.page.queue.list.ScrollToEnd()
	frames(tt, 2)
	click(t, tt, rowLabel(want[last]))
	tt.Key(0, ui.KeyDelete)
	settled(t, a)
	frames(tt, 3)
	if got := queued(t, a); len(got) != last {
		t.Fatalf("%d songs queued, want %d", len(got), last)
	}
	if !tt.Focused(rowLabel(want[last-1])) {
		t.Errorf("the row before has no focus")
	}
}

// Keys pressed before ytmd answers the last removal take out the songs
// shown, which ytmd finds by ID wherever they are now.
func TestQueueRemovesWhatItShows(t *testing.T) {
	a := idleApp(t)
	y := ytmdOf(a)
	isHeld := false
	tt := ui.NewTester(func(c *ui.Context) {
		if !isHeld {
			y.runClient()
		}
		a.view(c)
	}, 1360, 860)
	a.router.Push(pathQueue)
	frames(tt, 2)
	songs := queued(t, a)
	frames(tt, 2)
	click(t, tt, rowLabel(songs[4]))
	settled(t, a)
	frames(tt, 2)
	// ytmd's events wait: the page still shows the songs removed.
	isHeld = true
	tt.Key(0, ui.KeyBackspace)
	frames(tt, 2)
	if !tt.Focused(rowLabel(songs[5])) {
		t.Fatal("the next row has no focus")
	}
	tt.Key(0, ui.KeyBackspace)
	frames(tt, 2)
	// The row focused now shows its ×: a double click takes one song out.
	if !tt.Focused(rowLabel(songs[6])) {
		t.Fatal("the next row has no focus")
	}
	hover(t, tt, rowLabel(songs[6]))
	click(t, tt, "Remove from queue")
	click(t, tt, "Remove from queue")
	announced := tt.Announcements()
	isHeld = false
	want := slices.Concat(songs[:4], songs[7:])
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Errorf("queue %v, want %v", got, want)
	}
	for _, s := range songs[4:7] {
		if !slices.ContainsFunc(announced, func(text string) bool { return strings.Contains(text, "Removed “"+s.Title+"”") }) {
			t.Errorf("no toast for %s, announced %q", s.Title, announced)
		}
	}
}

func TestQueueRowsDragToAnotherPlace(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	from, to := find(t, tt, rowLabel(songs[3])), find(t, tt, rowLabel(songs[1]))
	drag(tt, from.X+20, from.Y+from.H/2, to.Y+4-(from.Y+from.H/2))
	want := []catalog.Song{songs[0], songs[3], songs[1], songs[2], songs[4]}
	if got := queued(t, a); !slices.Equal(got[:5], want) {
		t.Fatalf("dragged up, the queue starts %v, want %v", got[:5], want)
	}
	// Down, before the song two rows below.
	from, to = find(t, tt, rowLabel(songs[3])), find(t, tt, rowLabel(songs[4]))
	drag(tt, from.X+20, from.Y+from.H/2, to.Y+to.H-4-(from.Y+from.H/2))
	want = []catalog.Song{songs[0], songs[1], songs[2], songs[4], songs[3]}
	if got := queued(t, a); !slices.Equal(got[:5], want) {
		t.Fatalf("dragged down, the queue starts %v, want %v", got[:5], want)
	}
	// The header, row 0, drags from neither its text nor its buttons.
	reorder := a.page.queue.list.Reorder
	a.page.queue.list.Reorder = func(rows []int, to int) {
		if slices.Contains(rows, 0) {
			t.Errorf("the header dragged, to row %d", to)
		}
		reorder(rows, to)
	}
	for _, s := range []string{"18 songs · 66 min", "Shuffle", "Clear up next"} {
		r := find(t, tt, s)
		drag(tt, r.X+r.W/2, r.Y+r.H/2, 300)
	}
	if got, st := queued(t, a), a.mirror.State(); !slices.Equal(got[:5], want) || st.Shuffled {
		t.Errorf("header drags left the queue starting %v, shuffled %v", got[:5], st.Shuffled)
	}
}

func TestQueueClearsUpNext(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	click(t, tt, rowLabel(songs[2]))
	wantPlaying(t, a, songs[2].ID)
	click(t, tt, "Clear up next")
	if got := queued(t, a); !slices.Equal(got, songs[:3]) {
		t.Fatalf("queue %v, want %v", got, songs[:3])
	}
	frames(tt, 2)
	if !tt.HasText("3 songs · 11 min") {
		t.Errorf("texts %q", tt.Texts())
	}
	// Nothing left after the current song: nothing to clear.
	click(t, tt, "Clear up next")
	if got := queued(t, a); len(got) != 3 {
		t.Errorf("queue %v, want 3 songs", got)
	}
}

func TestQueueEmpty(t *testing.T) {
	a, tt := queueApp(t)
	a.client.ClearUpNext()
	a.client.Remove(0, a.mirror.State().Current)
	settled(t, a)
	frames(tt, 2)
	if !tt.HasText("The queue is empty") || tt.HasText("Clear up next") {
		t.Errorf("texts %q", tt.Texts())
	}
	for _, name := range []string{"Previous", "Play", "Next", "Like"} {
		if info, ok := tt.Access(name); !ok || !info.Disabled {
			t.Errorf("%s is enabled with nothing to act on: %+v", name, info)
		}
	}
}

// The page follows the current song as ytm's cursor does: from the page
// opening or a row played, until the list is scrolled away from it.
func TestQueueFollowsTheCurrentSong(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	songs := queued(t, a)
	shows := func(i int) bool {
		first, last := a.page.queue.list.Visible()
		return i+1 >= first && i+1 <= last
	}
	play := func(i int) {
		a.client.Play([]string{songs[i].ID}, 0, nil)
		settled(t, a)
		frames(tt, 3)
	}
	play(15)
	a.router.Push(pathQueue)
	frames(tt, 3)
	if !shows(15) {
		t.Fatal("the page opened away from the current song")
	}
	play(0)
	if !shows(0) {
		t.Fatal("the list stayed away from the new current song")
	}
	// A row played, and focused, follows on.
	click(t, tt, rowLabel(songs[2]))
	settled(t, a)
	frames(tt, 2)
	play(15)
	if !shows(15) {
		t.Fatal("the list stopped following after a row played")
	}
	// The current song's row moves to a row the list builds above those
	// shown, gliding from where it showed: the list goes to its place.
	a.client.Move(15, 3, songs[15].ID, songs[3].ID)
	settled(t, a)
	frames(tt, 3)
	if !shows(3) {
		t.Fatal("moved, the current song's row 4 is out of view")
	}
	a.client.Move(3, 15, songs[15].ID, songs[16].ID)
	settled(t, a)
	frames(tt, 3)
	if !shows(15) {
		t.Fatal("moved back, the current song's row 16 is out of view")
	}
	// And as the queue shuffles.
	a.client.ToggleShuffle()
	settled(t, a)
	frames(tt, 3)
	if st := a.mirror.State(); !shows(st.Index) {
		t.Fatalf("shuffled, the current song's row %d is out of view", st.Index+1)
	}
	a.client.ToggleShuffle()
	settled(t, a)
	frames(tt, 3)
	// Scrolled away, the list stays.
	a.page.queue.list.ScrollTo(0, ui.Start)
	frames(tt, 2)
	play(16)
	if shows(16) {
		t.Error("the list scrolled away followed the current song")
	}
}

// Rows glide to their places as the queue changes, and the list to the
// current song's row as it follows it; then nothing draws. With less
// motion, they jump.
func TestQueueRowsGlideThenStop(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		a, tt := queueApp(t)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
		// The page fades in, with less motion too.
		tt.Advance(time.Second)
		songs := queued(t, a)
		a.client.Remove(1, songs[1].ID)
		settled(t, a)
		tt.Frame()
		if tt.FramePending() == reduce {
			t.Errorf("reduce motion %v: rows glide %v", reduce, tt.FramePending())
		}
		tt.Advance(time.Second)
		if tt.FramePending() {
			t.Errorf("reduce motion %v: rows still glide", reduce)
		}
		// The song below the last row shown plays: the list follows it,
		// which shows once it arrives.
		_, last := a.page.queue.list.Visible()
		a.client.Play([]string{a.mirror.Queue()[last]}, 0, nil)
		settled(t, a)
		tt.Frame()
		row := a.mirror.State().Index + 1
		if _, last := a.page.queue.list.Visible(); (row <= last) != reduce {
			t.Errorf("reduce motion %v: row %d shown at once %v", reduce, row, row <= last)
		}
		tt.Advance(time.Second)
		if _, last := a.page.queue.list.Visible(); row > last || tt.FramePending() {
			t.Errorf("reduce motion %v: row %d shown %v, drawing %v", reduce, row, row <= last, tt.FramePending())
		}
	}
}

func TestAddToQueue(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	a.client.ClearUpNext()
	settled(t, a)
	album := a.cat.Albums[1]
	a.router.Push(albumPath(album.ID))
	frames(tt, 3)
	tracks := a.cat.AlbumTracks(album.ID)
	click(t, tt, "Add to queue")
	want := append([]catalog.Song{songs[0]}, tracks...)
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	frames(tt, 2)
	if !toasted(tt, "Added 2 songs to the queue") {
		t.Errorf("announced %q", tt.Announcements())
	}
	click(t, tt, "Add to queue")
	frames(tt, 2)
	if !toasted(tt, "These songs are already in the queue") {
		t.Errorf("announced %q", tt.Announcements())
	}
	// A song's row adds it alone.
	a.router.Push(libraryPath(tabSongs))
	frames(tt, 3)
	hover(t, tt, rowLabel(songs[5]))
	click(t, tt, "Add to queue")
	want = append(want, songs[5])
	if got := queued(t, a); !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	frames(tt, 2)
	if !toasted(tt, "Added “"+songs[5].Title+"” to the queue") {
		t.Errorf("announced %q", tt.Announcements())
	}
	click(t, tt, "Add to queue")
	frames(tt, 2)
	if !toasted(tt, "“"+songs[5].Title+"” is already in the queue") {
		t.Errorf("announced %q", tt.Announcements())
	}
}

// Without the panel, the player bar's Show queue opens the Queue page.
func TestQueueWithoutThePanel(t *testing.T) {
	a := arranged(t, func(l *theme.Layout) { l.PanelSide = theme.Hidden })
	tt := newTester(a)
	click(t, tt, "Show queue")
	frames(tt, 2)
	wantPath(t, a, pathQueue)
	// Shown, it stays.
	click(t, tt, "Show queue")
	frames(tt, 2)
	wantPath(t, a, pathQueue)
	if !a.router.CanGoBack() {
		t.Fatal("no page to go back to")
	}
}
