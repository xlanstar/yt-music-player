package tui

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
	"yt-music-player/internal/notice"
	"yt-music-player/internal/noticetext"
	"yt-music-player/internal/quiet"
	"yt-music-player/internal/remote"
	"yt-music-player/internal/session"
	"yt-music-player/locales"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The model's times and steps.
const (
	// seekStep is how far ← and → seek.
	seekStep = 5
	// volumeStep is how much + and - change the volume, of 1.
	volumeStep = 0.05
	// noticeFor is how long a notice shows in the status line.
	noticeFor = 5 * time.Second
	// tickSlack is how much sooner than the pending tick a new one must be
	// due: each State moves the position a little.
	tickSlack = 50 * time.Millisecond
)

// tab is one of the TUI's pages.
type tab uint8

const (
	tabQueue tab = iota
	tabLyrics
	tabSearch
	tabLibrary
	numTabs
)

// playback is the daemon's playback as the TUI reads it: remote.Mirror.
type playback interface {
	State() api.State
	StateGen() uint64
	Position(now time.Time) float64
	Queue() []string
	Song(id string) (catalog.Song, bool)
}

var _ playback = (*remote.Mirror)(nil)

// supervisor is what the TUI asks of remote.Supervisor.
type supervisor interface {
	Retry()
	Restart()
	Foreground()
}

var _ supervisor = (*remote.Supervisor)(nil)

// deps are what the model works with; all but ctl's and sup's methods
// belong to the UI thread, Update.
type deps struct {
	ctl     remote.Controller
	mirror  playback
	sup     supervisor
	session *session.Session
	loader  *loader.Loader
	cat     *catalog.Catalog
	fetches *fetchstate.Registry
	posts   *poster
	// now is the clock the progress reads.
	now func() time.Time
	// openDesktop opens the Desktop app; it may block, so it runs as a
	// tea.Cmd.
	openDesktop func() error
	// daemonLog is the path of ytmd's log, shown when it fails.
	daemonLog string
}

// opened is a collection open over a tab's list; its zero value is none.
type opened struct {
	kind itemKind // itemAlbum, itemPlaylist, itemArtist or itemLiked
	id   string
	// artist is the artist whose page an album opened from, which back
	// returns to.
	artist string
}

// resource is what the loader fetches for o, the zero Resource for Liked
// music, which the session fetches.
func (o opened) resource() fetchstate.Resource {
	switch o.kind {
	case itemAlbum:
		return fetchstate.Resource{Kind: fetchstate.Album, ID: o.id}
	case itemPlaylist:
		return fetchstate.Resource{Kind: fetchstate.Playlist, ID: o.id}
	case itemArtist:
		return fetchstate.Resource{Kind: fetchstate.Artist, ID: o.id}
	}
	return fetchstate.Resource{}
}

// model is the TUI's state, on the UI thread.
type model struct {
	deps

	width, height int
	link          remote.Link

	queue, search, library listState
	// opened is each tab's open collection, collection its list.
	opened     [numTabs]opened
	collection [numTabs]listState
	lyrics     lyricsState

	query     string
	suggested suggestState

	// lastClick is the last left click, to tell a double click.
	lastClick click
	// seek is the progress dragged, or let go and not yet answered.
	seek seeking

	// shown and searched are what the loader was last told.
	shown    fetchstate.Resource
	searched string

	// notice expires when clearNoticeMsg carries the matching noticeSeq.
	notice    string
	noticeSeq uint64
	// tickAt is when the pending tick is due, zero without one.
	tickAt time.Time

	probe  probe
	covers covers
	// quiet gives the heap back once Update rests.
	quiet quiet.GC

	// cells measures text as the renderer does.
	cells   cells
	memo    memo
	content string
	// scene is the last screen drawn, with its click targets; it keeps
	// its storage from frame to frame.
	scene scene

	tab    tab
	isHelp bool
	// isBlurred stays false for terminals that never report focus.
	isBlurred bool
	// queueFollows tracks the current song until the user moves the cursor.
	queueFollows bool
	isTyping     bool
	// isNoticeNew asks settle to schedule the notice's expiry.
	isNoticeNew bool
}

// tickMsg moves the progress or the lyrics on, unless a sooner tick than
// the one due at due took over.
type tickMsg struct{ due time.Time }

// clearNoticeMsg ends the notice seq.
type clearNoticeMsg struct{ seq uint64 }

// openedDesktopMsg is how opening the Desktop app went.
type openedDesktopMsg struct{ err error }

func newModel(d deps) *model {
	return &model{deps: d, cells: newCells(ansi.WcWidth), queueFollows: true}
}

// Init implements tea.Model: it asks the terminal how it shows images.
func (m *model) Init() tea.Cmd { return m.probe.start() }

// View implements tea.Model: the screen Update rendered last.
func (m *model) View() tea.View {
	v := tea.NewView(m.content)
	v.AltScreen = true
	v.ReportFocus = true
	// Cell motion reports motion only while a button is held: a drag of
	// the progress, not every move of the pointer.
	v.MouseMode = tea.MouseModeCellMotion
	if s := &m.scene; s.hasCursor {
		v.Cursor = tea.NewCursor(s.cursor.X, s.cursor.Y)
	}
	return v
}

// Update implements tea.Model.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case postedMsg:
		m.posts.run()
	case tea.ModeReportMsg:
		// The renderer measures text by the terminal's answer (mode
		// 2027), and so must every line.
		var ok bool
		if m.cells, ok = m.cells.afterReport(msg); !ok {
			return m, nil
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		cmd = m.probe.resized()
	case tea.FocusMsg:
		m.isBlurred = false
		m.sup.Foreground()
	case tea.BlurMsg:
		m.isBlurred = true
	case tickMsg:
		if !msg.due.Equal(m.tickAt) {
			return m, nil
		}
		m.tickAt = time.Time{}
	case clearNoticeMsg:
		if msg.seq != m.noticeSeq {
			return m, nil
		}
		m.notice = ""
	case openedDesktopMsg:
		if msg.err == nil {
			return m, nil
		}
		m.say(locales.CliFailed(locales.TuiOpenDesktopFailed(), m.why(msg.err)))
	case tea.PasteMsg:
		if !m.isTyping {
			return m, nil
		}
		m.typeText(msg.Content)
	case tea.KeyPressMsg:
		var ok bool
		if ok, cmd = m.key(msg); !ok {
			return m, nil
		}
	case tea.MouseClickMsg:
		var ok bool
		if ok, cmd = m.click(tea.Mouse(msg)); !ok {
			return m, nil
		}
	case tea.MouseMotionMsg:
		if msg.Button != tea.MouseLeft || !m.drag(msg.X) {
			return m, nil
		}
	case tea.MouseReleaseMsg:
		if !m.release() {
			return m, nil
		}
	case tea.MouseWheelMsg:
		if !m.wheel(msg.Button) {
			return m, nil
		}
	default:
		// The terminal's answers about images, or nothing.
		if !m.probe.reply(msg) {
			return m, nil
		}
	}
	return m, m.settle(cmd)
}

// settle follows what a message changed: it tells the session's notices,
// tells the loader what shows, schedules the next tick and the notice's
// end, and renders.
func (m *model) settle(cmd tea.Cmd) tea.Cmd {
	for _, n := range m.session.TakeNotices() {
		m.tell(n)
	}
	m.syncLoad()
	m.render()
	m.quiet.Note()
	cmds := []tea.Cmd{cmd, m.covers.commit()}
	if m.isNoticeNew {
		m.isNoticeNew = false
		seq := m.noticeSeq
		cmds = append(cmds, tea.Tick(noticeFor, func(time.Time) tea.Msg { return clearNoticeMsg{seq} }))
	}
	if wait, ok := m.untilTick(); ok {
		due := m.now().Add(wait)
		if m.tickAt.IsZero() || m.tickAt.Sub(due) > tickSlack {
			m.tickAt = due
			cmds = append(cmds, tea.Tick(wait, func(time.Time) tea.Msg { return tickMsg{due} }))
		}
	}
	return tea.Batch(cmds...)
}

// untilTick is how long until the screen moves on by itself: at the shown
// position's next second in a focused terminal, and as the next lyric
// line starts in any (docs/performance.md#the-tui); ok is false if never.
func (m *model) untilTick() (wait time.Duration, ok bool) {
	st := m.mirror.State()
	if !st.Playing || st.Waiting || st.Current == "" {
		return 0, false
	}
	pos := m.mirror.Position(m.now())
	seconds, ok := m.untilNextLyric(pos)
	if !m.isBlurred {
		_, frac := math.Modf(pos)
		if second := 1 - frac; !ok || second < seconds {
			seconds, ok = second, true
		}
	}
	// A little past it, so it has come when the tick does.
	return time.Duration(seconds*float64(time.Second)) + 10*time.Millisecond, ok
}

// syncLoad tells the loader what the shown tab shows: the collection open
// over it, the lyrics' song, the search page's query.
func (m *model) syncLoad() {
	song := ""
	if m.tab == tabLyrics {
		song = m.mirror.State().Current
	}
	m.loader.ShowLyrics(song)
	if res := m.opened[m.tab].resource(); res != m.shown {
		m.shown = res
		m.loader.Show(res)
	}
	query := ""
	if m.tab == tabSearch && m.opened[tabSearch].kind == 0 {
		query = strings.TrimSpace(m.query)
	}
	if query != m.searched {
		m.searched = query
		m.loader.Search(query)
	}
}

// tell shows n in the status line: every notice, the session's and
// remote's, goes through here.
func (m *model) tell(n notice.Notice) {
	title, detail := noticetext.Render(n)
	if detail != "" {
		title = locales.Announcement(title, detail)
	}
	m.say(title)
}

// say shows text in the status line for a while.
func (m *model) say(text string) {
	m.notice = text
	m.noticeSeq++
	m.isNoticeNew = true
}

// setLink keeps the connection's health; a new connection fetches again
// what failed meanwhile.
func (m *model) setLink(l remote.Link) {
	isNew := l.Connection != m.link.Connection
	m.link = l
	if isNew {
		m.loader.RetryFailed()
		m.session.RetryFailed()
	}
}

// key handles a key press; ok is false for keys that do nothing, which
// leave the screen as it is.
func (m *model) key(k tea.KeyPressMsg) (ok bool, cmd tea.Cmd) {
	if k.Code == 0 && k.Text == "" {
		// Windows sends a lone Ctrl as NUL.
		return false, nil
	}
	s := k.String()
	if s == "ctrl+c" {
		return true, tea.Quit
	}
	if m.isTyping {
		return m.typeKey(k, s), nil
	}
	if ok, cmd := m.playbackKey(s); ok {
		return true, cmd
	}
	if m.isHelp {
		switch s {
		case "?", "esc", "backspace":
			m.isHelp = false
			return true, nil
		}
		return false, nil
	}
	return m.browseKey(s)
}

// playbackKey handles the keys that work on every page.
func (m *model) playbackKey(s string) (ok bool, cmd tea.Cmd) {
	switch s {
	case "q":
		return true, tea.Quit
	case "?":
		m.isHelp = !m.isHelp
	case "space":
		m.ctl.Toggle()
	case "n":
		m.ctl.Next()
	case "p":
		m.ctl.Prev()
	case "left":
		m.seekBy(-seekStep)
	case "right":
		m.seekBy(seekStep)
	case "+", "=":
		m.volumeBy(volumeStep)
	case "-", "_":
		m.volumeBy(-volumeStep)
	case "s":
		m.ctl.ToggleShuffle()
	case "r":
		m.ctl.CycleRepeat()
	case "R":
		return m.retryDaemon(), nil
	case "o":
		if !m.isSignedOut() {
			return false, nil
		}
		return true, m.openDesktopCmd()
	default:
		return false, nil
	}
	return true, nil
}

// browseKey handles the keys of the pages.
func (m *model) browseKey(s string) (ok bool, cmd tea.Cmd) {
	switch s {
	case "tab":
		m.tab = (m.tab + 1) % numTabs
	case "shift+tab":
		m.tab = (m.tab + numTabs - 1) % numTabs
	case "/":
		m.tab = tabSearch
		m.opened[tabSearch] = opened{}
		m.isTyping = true
	case "L":
		m.tab = tabLyrics
	case "up":
		m.moveBy(-1)
	case "down":
		m.moveBy(1)
	case "pgup":
		m.moveBy(-m.pageRows())
	case "pgdown":
		m.moveBy(m.pageRows())
	case "home":
		m.moveBy(math.MinInt / 2)
	case "end":
		m.moveBy(math.MaxInt / 2)
	case "enter":
		return m.activate(), nil
	case "a":
		return m.enqueue(), nil
	case "l":
		return m.like(), nil
	case "backspace":
		if m.tab == tabQueue && m.opened[tabQueue].kind == 0 {
			return m.remove(), nil
		}
		return m.back(), nil
	case "esc":
		return m.back(), nil
	default:
		return false, nil
	}
	return true, nil
}

// typeKey edits the search query, which takes every key while typing.
func (m *model) typeKey(k tea.KeyPressMsg, s string) bool {
	switch s {
	case "up":
		return m.pickSuggestion(-1)
	case "down":
		return m.pickSuggestion(1)
	case "esc", "enter":
		shown := m.suggestions()
		if at := slices.Index(shown, m.suggested.picked); s == "enter" && at >= 0 {
			m.takeSuggestion(shown[at])
			return true
		}
		if s == "esc" && len(shown) > 0 {
			// It closes the suggestions alone.
			m.suggest("")
		} else {
			m.stopTyping()
		}
	case "backspace":
		if m.query == "" {
			return false
		}
		r := []rune(m.query)
		m.query = string(r[:len(r)-1])
		m.suggest(m.query)
	case "ctrl+u":
		m.query = ""
		m.suggest("")
	default:
		if k.Text == "" {
			return false
		}
		m.typeText(k.Text)
		return true
	}
	m.search = listState{}
	return true
}

// stopTyping leaves the input, whose suggestions close.
func (m *model) stopTyping() {
	m.isTyping = false
	m.suggest("")
}

// typeText adds text, typed or pasted, to the query, on one line.
func (m *model) typeText(text string) {
	text = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, text)
	m.query += text
	m.search = listState{}
	m.suggest(m.query)
}

func (m *model) seekBy(seconds float64) {
	st := m.mirror.State()
	if st.Current == "" {
		return
	}
	pos := m.position(st) + seconds
	if st.Duration > 0 {
		pos = min(pos, st.Duration)
	}
	m.ctl.Seek(max(pos, 0))
}

func (m *model) volumeBy(step float64) {
	v := m.mirror.State().Volume + step
	// Whole steps, so that 0 and 1 are reached.
	v = math.Round(v/volumeStep) * volumeStep
	m.ctl.SetVolume(min(max(v, 0), 1))
}

// retryDaemon connects again, or restarts a daemon that does not answer.
func (m *model) retryDaemon() bool {
	switch m.link.Health {
	case remote.Connected:
		return false
	case remote.Unresponsive:
		m.sup.Restart()
	default:
		m.sup.Retry()
	}
	return true
}

// openDesktopCmd opens the Desktop app, off the UI thread.
func (m *model) openDesktopCmd() tea.Cmd {
	open := m.openDesktop
	return func() tea.Msg { return openedDesktopMsg{err: open()} }
}

// isSignedOut reports that the daemon says no one is signed in.
func (m *model) isSignedOut() bool {
	return m.fetches.Get(session.AccountRes).State == fetchstate.SignedOut
}

// pageRows is how far PgUp and PgDn move: the body's lines but one.
func (m *model) pageRows() int {
	return max(layout(m.layoutIn()).body.Dy()-1, 1)
}

// moveBy moves the shown list's cursor by delta items, over headings.
func (m *model) moveBy(delta int) {
	p := m.page()
	if p.list == nil || p.n == 0 {
		return
	}
	switch p.list {
	case &m.queue:
		m.queueFollows = false
	case &m.lyrics.list:
		m.lyrics.awayAt = m.now()
	}
	p.list.moveBy(delta, p.n, p.selectable)
}

// activate plays the selected song or collection, or from the selected
// lyric line, opens the selected album or playlist, or retries what
// failed.
func (m *model) activate() bool {
	p := m.page()
	return m.activateOn(&p)
}

// activateOn activates what p, the shown page, selects.
func (m *model) activateOn(p *page) bool {
	if p.retry != nil {
		p.retry()
		return true
	}
	it, ok := p.selected()
	if !ok {
		return false
	}
	switch it.kind {
	case itemSong:
		m.ctl.Play([]string{it.song.ID}, 0, []catalog.Song{it.song})
		if p.list == &m.queue {
			m.queueFollows = true
		}
	case itemPlayAll:
		songs := p.songs()
		m.ctl.PlayAll(songIDs(songs), songs)
	case itemAlbum:
		o := opened{kind: itemAlbum, id: it.album.ID}
		if from := m.opened[m.tab]; from.kind == itemArtist {
			o.artist = from.id
		}
		m.open(o)
	case itemArtist:
		if it.artist.ID == "" {
			return false
		}
		m.open(opened{kind: itemArtist, id: it.artist.ID})
	case itemPlaylist:
		m.open(opened{kind: itemPlaylist, id: it.playlist.ID})
	case itemLiked:
		m.open(opened{kind: itemLiked})
	case itemLyric:
		return m.playLyric(p.list.cursor)
	default:
		return false
	}
	return true
}

func (m *model) open(o opened) {
	m.opened[m.tab] = o
	m.collection[m.tab] = listState{}
}

// enqueue adds the selected song, or the collection's songs, to the end
// of the queue, and says how many the daemon adds: it skips those queued.
func (m *model) enqueue() bool {
	p := m.page()
	it, ok := p.selected()
	if !ok {
		return false
	}
	switch it.kind {
	case itemSong:
		m.tell(remote.QueuedNotice(m.mirror.Queue(), it.song))
		m.ctl.Enqueue([]string{it.song.ID}, false, []catalog.Song{it.song})
	case itemPlayAll:
		songs := p.songs()
		m.tell(remote.QueuedSongsNotice(m.mirror.Queue(), songs))
		m.ctl.Enqueue(songIDs(songs), false, songs)
	default:
		return false
	}
	return true
}

// remove takes the queue's selected song out of the queue; the cursor
// stays, on the song after it.
func (m *model) remove() bool {
	p := m.page()
	it, ok := p.selected()
	if !ok || p.list != &m.queue || it.kind != itemSong {
		return false
	}
	m.ctl.Remove(min(max(p.list.cursor, 0), p.n-1), it.song.ID)
	m.tell(remote.RemovedNotice(it.song))
	return true
}

// like likes or unlikes the selected song; on the lyrics and a page
// without a list, the current one.
func (m *model) like() bool {
	id := m.mirror.State().Current
	p := m.page()
	if it, ok := p.selected(); ok && it.kind != itemLyric {
		if it.kind != itemSong {
			return false
		}
		id = it.song.ID
	}
	if id == "" {
		return false
	}
	m.session.SetLiked(id, !m.session.IsLiked(id))
	return true
}

// back closes the open collection, or goes back to the artist an album
// opened from; the lyrics go back to the line sung.
func (m *model) back() bool {
	o := m.opened[m.tab]
	switch {
	case m.tab == tabLyrics:
		return m.followLyrics()
	case o.kind == 0:
		return false
	case o.artist != "":
		m.open(opened{kind: itemArtist, id: o.artist})
	default:
		m.opened[m.tab] = opened{}
	}
	return true
}

func songIDs(songs []catalog.Song) []string {
	ids := make([]string, len(songs))
	for i, s := range songs {
		ids[i] = s.ID
	}
	return ids
}

// why says err in the user's words. Only an unforeseen error is said as
// it is.
func (m *model) why(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, api.ErrDisconnected):
		return locales.CliWhyDisconnected()
	case errors.Is(err, context.DeadlineExceeded):
		return locales.CliWhyTimeout()
	case errors.Is(err, context.Canceled):
		return locales.CliWhyCanceled()
	case errors.Is(err, catalog.ErrSignedOut):
		return locales.CliWhySignedOut()
	case errors.Is(err, api.ErrInternal):
		return locales.CliWhyDaemonFailed(m.daemonLog)
	}
	return err.Error()
}
