package main

import (
	"slices"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/duration"
	"yt-music-player/internal/remote"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// queueState is the Queue page's list and how it follows the current song.
type queueState struct {
	list ui.ListState
	// current and at are the current song and its row as the page last
	// saw them; current "" scrolls to it, as the page opens.
	current string
	at      int
	// focused is the song whose row had the focus as the list last built.
	focused string
	// focus is the song whose row takes the focus once Backspace or
	// Delete took the focused one out: the next, else the one before.
	focus string
	// menuFrom is the song whose row had the focus as its menu opened;
	// menuShown, whether a row's menu showed this pass.
	menuFrom  string
	menuShown bool
	// follows keeps the current song in view: from the page opening or a
	// row played, until the list is scrolled away or the focus moves.
	follows bool
	isShown bool
	// playing is the current song's row as the list last built it, which
	// followCurrent glides into view.
	playing ui.Handle
	// queue is the Mirror's queue as followCurrent last saw it, to tell
	// whether the current song's row moved.
	queue []string
}

// queueMotion glides the Queue's rows to their places and the list to the
// current song; short, as each of its frames builds the page.
var queueMotion = ui.Animation{Duration: 220 * time.Millisecond}

// queueKey is the Mirror's QueueGen and the catalog's Gen, for songs the
// daemon did not describe.
type queueKey struct{ queue, music uint64 }

// queuePage lists the whole queue in play order: a click plays a song
// (jumps to it), Backspace or Delete takes the focused one out, rows drag
// to another place. Rows read the Mirror's songs, never a copy: a queue
// runs into thousands.
func (a *app) queuePage(c *ui.Context, w float32) {
	queue := a.mirror.Queue()
	if len(queue) == 0 {
		scrollPage(c, func() { message(c, icQueue, locales.QueueEmpty(), locales.QueueEmptyHint(), 1, nil) })
		return
	}
	st := &a.page.queue
	if st.focus != "" && !slices.Contains(queue, st.focus) {
		// Taken out meanwhile, as by another front-end.
		st.focus = ""
	}
	meta := a.queueMeta()
	t := songTable{queue: queue, focus: st.focus, showAlbum: true, name: locales.Queue()}
	focused := a.songTable(c, &st.list, &t, w, th.Space(1), func() { a.queueHeader(c, meta) })
	if focused != "" && focused == st.focus {
		// Taken: Focus keeps it there while asked.
		st.focus = ""
	}
	if !st.menuShown {
		st.menuFrom = ""
	}
	st.menuShown = false
	// After the list, whose rows say where the focus is; it scrolls as
	// the frame lays out.
	a.followCurrent(c, focused)
}

func (a *app) queueHeader(c *ui.Context, meta string) {
	ui.Row(c).Padding(0, rowBleed).Gap(th.Space(4)).AlignItems(ui.End).Margin(0, 0, th.Space(6), 0).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(2)).Children(func() {
			heading(c, locales.Queue(), th.Type.Page, 1).SingleLine()
			ui.Text(c, meta).FontSize(th.Type.Label).TextColor(th.Color.Muted).SingleLine()
		})
		// Taking the pointer's moves, the buttons keep a press from
		// dragging the header.
		a.shuffleButton(c, btnChrome).Dragged()
		st := a.mirror.State()
		upNext := pillOpts{style: pillGhost, size: pillMedium, isDisabled: st.Index+1 >= len(a.mirror.Queue())}
		clearNext := pill(c, "clear-up-next", icListX, locales.ClearUpNext(), upNext)
		clearNext.Dragged()
		if clearNext.Clicked() {
			a.client.ClearUpNext()
		}
	})
}

// queueSong is the queue's song id; one the daemon did not describe shows
// its ID, as ytm does.
func (a *app) queueSong(id string) catalog.Song {
	if s, ok := a.song(id); ok {
		return s
	}
	return catalog.Song{ID: id, Title: id}
}

// queueMeta is the line under the Queue page's title, remade only as the
// queue or the catalog changes.
func (a *app) queueMeta() string {
	m := &a.memo.queue
	if m.stale(queueKey{a.mirror.QueueGen(), a.cat.Gen()}) {
		queue := a.mirror.Queue()
		seconds := 0
		for _, id := range queue {
			if s, ok := a.song(id); ok {
				seconds += s.Seconds
			}
		}
		m.v = locales.QueueLength(len(queue), duration.Minutes(seconds))
	}
	return m.v
}

// syncQueue readies the Queue page to show the current song each time the
// router comes to it, however it got there.
func (a *app) syncQueue() {
	st := &a.page.queue
	isShown := a.path() == pathQueue
	if isShown == st.isShown {
		return
	}
	st.isShown = isShown
	if isShown {
		st.current = ""
		return
	}
	// Not as it leaves, which would scroll the page fading out; a focus
	// it had not given would be taken on its return.
	st.focus = ""
}

// followCurrent keeps the current song in view as it, or its row,
// changes, as ytm's cursor follows it: from the page opening or the user
// playing a row, until they scroll it away or move the focus to another
// row. focused is the song whose row has the focus, "" for none.
func (a *app) followCurrent(c *ui.Context, focused string) {
	st := &a.page.queue
	s := a.mirror.State()
	if focused != st.focused {
		st.focused = focused
		if focused != "" {
			st.follows = focused == s.Current
		}
	}
	// The header is row 0.
	row := s.Index + 1
	moved := s.Index >= len(st.queue) || st.queue[s.Index] != s.Current
	st.queue = a.mirror.Queue()
	if s.Current == st.current && row == st.at {
		return
	}
	switch {
	case st.current == "":
		st.follows = true
		st.list.ScrollTo(row, ui.Center)
	case focused != "" && focused == s.Current:
		// The row focused, played.
		st.follows = true
		st.reveal(c, row, moved)
	case st.follows && st.focus == "":
		// Only as the current song changes: Visible asks for a build
		// whenever the rows shown change.
		first, last := st.list.Visible()
		if st.follows = st.at >= first && st.at <= last; st.follows {
			st.reveal(c, row, moved)
		}
	}
	st.current, st.at = s.Current, row
}

// reveal glides the list as little as shows the current song's row, at
// once when the list did not build it, as from far away, or when the row
// moved: gliding from its old place (MoveAnimation), it shows away from it.
func (st *queueState) reveal(c *ui.Context, row int, moved bool) {
	if e := c.Resolve(st.playing); e.Valid() && !moved {
		e.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &queueMotion})
		return
	}
	st.list.ScrollIntoView(row)
}

// bindPlaying binds the Queue page's row of the current song, at the
// place followCurrent reveals.
func (a *app) bindPlaying(row ui.Element, opts songRowOpts) {
	if opts.isQueued && opts.index == a.mirror.State().Index {
		row.Bind(&a.page.queue.playing)
	}
}

// reorder moves the song of the row dragged before row to, as
// ListState.Reorder passes them; row 0 is the header.
func (a *app) reorder(rows []int, to int) {
	queue := a.mirror.Queue()
	if len(rows) != 1 || rows[0] < 1 || rows[0] > len(queue) {
		return
	}
	from, to := rows[0]-1, min(max(to-1, 0), len(queue))
	before := ""
	if to < len(queue) {
		before = queue[to]
	}
	// Where it ends, for daemons before IDs: before to, once from is out
	// of the way.
	end := to
	if to > from {
		end--
	}
	a.client.Move(from, min(end, len(queue)-1), queue[from], before)
}

// enqueue adds s to the end of the queue and says whether it was there.
func (a *app) enqueue(c *ui.Context, s *catalog.Song) {
	a.tell(c, remote.QueuedNotice(a.mirror.Queue(), *s))
	a.client.Enqueue([]string{s.ID}, false, []catalog.Song{*s})
}

// enqueueAll adds a collection's songs to the end of the queue and says
// how many the daemon adds: it skips those queued.
func (a *app) enqueueAll(c *ui.Context, songs []catalog.Song) {
	if len(songs) == 0 {
		return
	}
	a.tell(c, remote.QueuedSongsNotice(a.mirror.Queue(), songs))
	ids := make([]string, len(songs))
	for i := range songs {
		ids[i] = songs[i].ID
	}
	a.client.Enqueue(ids, false, songs)
}

// enqueueNext plays s after the current song, moving it there if queued.
func (a *app) enqueueNext(c *ui.Context, s *catalog.Song) {
	a.tell(c, remote.QueuedNextNotice(a.currentID(), *s))
	a.client.Enqueue([]string{s.ID}, true, []catalog.Song{*s})
}

// enqueueAllNext plays a collection's songs after the current song, in
// their order, moving those queued.
func (a *app) enqueueAllNext(c *ui.Context, songs []catalog.Song) {
	if len(songs) == 0 {
		return
	}
	a.tell(c, remote.QueuedNextSongsNotice(a.currentID(), songs))
	ids := make([]string, len(songs))
	for i := range songs {
		ids[i] = songs[i].ID
	}
	a.client.Enqueue(ids, true, songs)
}

// dequeue takes s, at index in play order as the page shows it, out of
// the queue. ytmd goes by its ID: the queue may have changed since.
func (a *app) dequeue(c *ui.Context, index int, s *catalog.Song) {
	a.client.Remove(index, s.ID)
	a.tell(c, remote.RemovedNotice(*s))
}

// dequeueFocused takes the focused row's song out, as Backspace and
// Delete do; the next row takes the focus, at the end the one before.
func (a *app) dequeueFocused(c *ui.Context, index int, s *catalog.Song) {
	queue := a.mirror.Queue()
	next := index + 1
	if next >= len(queue) {
		next = index - 1
	}
	a.page.queue.focus = ""
	if next >= 0 && next < len(queue) {
		a.page.queue.focus = queue[next]
	}
	a.dequeue(c, index, s)
}
