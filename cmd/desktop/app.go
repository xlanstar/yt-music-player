package main

import (
	"cmp"
	"strconv"
	"time"
	"yt-music-player/internal/artwork"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/duration"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
	"yt-music-player/internal/notice"
	"yt-music-player/internal/quiet"
	"yt-music-player/internal/remote"
	"yt-music-player/internal/session"
	"yt-music-player/internal/settings"
	"yt-music-player/internal/theme"
	"yt-music-player/locales"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

const (
	tabQueue = iota
	tabLyrics
)

// app is the UI state.
type app struct {
	// cat is UI-thread only.
	cat *catalog.Catalog
	// client is ytmd: the loader's and session's Source, the Controller
	// of playback, and the Mirror of what plays. sup keeps it connected;
	// nil until connect.
	client   *remote.Client
	mirror   *remote.Mirror
	sup      *remote.Supervisor
	daemon   daemonState
	progress progress
	bar      barText
	router   *ui.Router

	updates poster
	// post is made once: a method value allocates.
	post    func(fn func())
	loader  *loader.Loader
	fetches fetchstate.Registry
	// art is nil until the first build.
	art *artwork.Loader

	search searchState
	panel  panelState
	full   fullViews
	// lyrics are the Lyrics tab's and Lyrics view's, each centered apart.
	lyrics  struct{ tab, view lyricsState }
	page    pageState
	seen    seenState
	rowMenu rowMenu

	// goTo, showLook and actions are made once: a func made per build
	// allocates.
	goTo     [len(navItems)]func()
	showLook func()
	actions  actions

	session     *session.Session
	signIn      signInState
	newPlaylist newPlaylistState
	// notices wait for a build to be told: the daemon's, the failed
	// controls' and switches', the settings' and the themes'.
	notices []notice.Notice
	startup startupState
	discord discordState
	memo    viewMemo

	theme, contrast theme.Theme
	look            lookState

	quiet quiet.GC

	paints paints
}

// paints are painters made once, reading what the last build set: a
// closure per build would allocate.
type paints struct {
	glow   ui.Color
	hero   cover
	glowFn func(*ui.Painter, ui.Rect)
	heroFn func(*ui.Painter, ui.Rect)
	// panel tints the panel, full a full view.
	panel, full songTint
}

// songTint paints an element in its song's color, alpha strong at the top
// and gone end of the way down, eased as songs change.
type songTint struct {
	color      ui.Color
	paint      func(*ui.Painter, ui.Rect)
	alpha, end float32
	// isPanel rounds it as the panels are.
	isPanel bool
}

func (t *songTint) draw(e ui.Element, key string, to ui.Color) {
	t.color = e.AnimateColor(key, to, ui.Smooth)
	if t.paint == nil {
		t.paint = func(p *ui.Painter, r ui.Rect) {
			var radius float32
			if t.isPanel {
				radius = th.Layout.PanelRadius
			}
			fade := ui.LinearGradient{From: t.color.Alpha(t.alpha), To: t.color.Alpha(0), Angle: 180, End: t.end, Oklab: true}
			p.FillGradient(r, fade, radius)
		}
	}
	e.Draw(t.paint)
}

type actions struct {
	togglePlay, next, prev, focusSearch, search, leaveFull, chooseMood func()
	// chooseChip is by choice, then option.
	chooseChip [len(layoutChoices)][]func()
}

// searchState's loc is the router location query last mirrored, and picked
// the suggestion the arrows are on, "" none.
type searchState struct {
	query, loc, picked string
	field              ui.Handle
	// isTaken puts the caret after a suggestion taken, in the next build.
	isTaken bool
}

type panelState struct {
	isShown bool
	tab     int
}

// pageState is what pages keep while another page shows.
type pageState struct {
	// mood is the ID of the one of Home's chosen, "" for all, and moodAt
	// its chip's index.
	mood   string
	moodAt int
	// section is Explore's to bring into view, 0 for none.
	section exploreSection
	library [len(libraryTabs)]ui.ListState
	queue   queueState
}

// seenState is what reconcile last acted on, so it acts once per change.
// hasSong tells that song is the daemon's: the song current as the app
// connects is not announced.
type seenState struct {
	loc, song, lang string
	page            fetchstate.Resource
	hasSong         bool
	health          remote.Health
}

// newApp starts with an empty catalog; ytmd has the queue.
func newApp(post func(func()), accountCache string) *app {
	return appWith(catalog.New(nil, nil, nil), post, accountCache)
}

// newDemoApp starts with the placeholder's music, which only a
// placeholder ytmd serves. Apart from newApp so that the release build,
// which calls it only behind the constant demo, links no placeholder
// catalog.
func newDemoApp(post func(func()), accountCache string) *app {
	cat := catalog.Placeholder()
	// The library and likes come from the session.
	cat.SetLibrary(nil)
	return appWith(cat, post, accountCache)
}

// appWith makes the app over cat. clientPost runs the remote Client's
// funcs on the UI thread; nil is a.post, which tests replace to run them
// apart from the app's own. The session keeps the library and likes in
// accountCache, "" none.
func appWith(cat *catalog.Catalog, clientPost func(func()), accountCache string) *app {
	r := ui.NewRouter(pathHome)
	// Pages draw over the panel's glow; a slide would paint an opaque
	// backdrop over it while they move.
	r.Transition = ui.TransitionFade
	a := &app{
		cat:    cat,
		router: r,
		panel:  panelState{isShown: true},
		paints: paints{
			panel: songTint{alpha: 0.35, end: 0.65, isPanel: true},
			full:  songTint{alpha: 0.45, end: 0.8},
		},
	}
	a.post = a.updates.post
	if clientPost == nil {
		clientPost = a.post
	}
	a.client = remote.NewClient(clientPost, a.daemonHandler())
	// Before syncLanguage, as the library may fetch before the first build.
	a.client.SetLanguage(i18n.Locale())
	a.mirror = a.client.Mirror()
	a.loader = loader.New(a.client, &a.fetches, cat, a.post)
	a.connectAccount(cat, clientPost, accountCache)
	for i := range navItems {
		path := navItems[i].path
		a.goTo[i] = func() {
			a.full.close()
			a.router.Push(path)
		}
	}
	a.page.queue.list.Reorder = a.reorder
	a.page.queue.list.MoveAnimation = &queueMotion
	a.showLook = a.openLook
	ctl := a.client
	a.actions = actions{
		togglePlay: ctl.Toggle, next: ctl.Next, prev: ctl.Prev,
		// The app has one window, which Focus finds without a Context.
		focusSearch: func() {
			a.full.close()
			a.search.field.Focus()
		},
		search: func() {
			a.searchFor(a.search.query)
			a.suggest(a.search.query)
		},
		leaveFull: a.full.leave, chooseMood: a.chooseMood,
	}
	for choice, lc := range layoutChoices {
		chooses := make([]func(), len(lc.chips))
		for option := range lc.chips {
			chooses[option] = func() { a.chooseChip(choice, option) }
		}
		a.actions.chooseChip[choice] = chooses
	}
	// An empty Dir saves nothing and never fails, until useSettings.
	a.look.saver = settings.NewSaver("", nil)
	a.setTheme(theme.Default())
	return a
}

func (a *app) view(c *ui.Context) {
	a.quiet.Note()
	a.applyTheme(c)
	a.useArt()
	c.Root().Background(th.Color.Base)
	a.shortcuts(c)
	// Before reconcile adds notices: a toast added in a pass shows in the
	// next one, consistently.
	toasts(c)
	a.reconcile(c)
	layout := &th.Layout
	isFull := a.full.isFull()
	// Hidden, the pages keep their state (scroll offsets, what is typed)
	// for when they show again.
	ui.Column(c).Fill().Hidden(isFull).Children(func() {
		if layout.PlayerBar == theme.Top && !isFull {
			a.playerBar(c)
		}
		a.body(c)
		if layout.PlayerBar == theme.Bottom && !isFull {
			a.playerBar(c)
		}
	})
	if isFull {
		a.fullScreen(c)
	}
	if layout.PlayerBar == theme.Bottom || isFull {
		// The top gutter sits above every panel, so it needs its own drag
		// area; a player bar on top drags the window itself.
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(layout.Gutter).DragWindow()
	}
	a.banner(c)
	a.appearanceSheet(c)
	a.newPlaylistSheet(c)
	a.endRowMenu()
}

// reconcile catches up with changes since the last pass, before anything
// builds. Its steps are independent of order.
func (a *app) reconcile(c *ui.Context) {
	a.syncLanguage()
	a.syncQuery()
	a.syncLoad()
	a.syncQueue()
	a.syncFull()
	a.syncLyrics(c)
	a.syncAccount(c)
	a.syncNotices(c)
	a.announceLink(c)
	a.syncPlayback(c)
	a.announceSong(c)
}

func (a *app) shortcuts(c *ui.Context) {
	c.OnShortcut(0, ui.KeySpace, a.actions.togglePlay)
	c.OnShortcut(ui.Cmd, ui.KeyRight, a.actions.next)
	c.OnShortcut(ui.Cmd, ui.KeyLeft, a.actions.prev)
	c.OnShortcut(ui.Cmd, ui.KeyK, a.actions.focusSearch)
	// So the sidebar's pages stay reachable in layouts that hide it.
	for i, fn := range a.goTo {
		c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), fn)
	}
	c.OnShortcut(ui.Cmd, ui.KeyComma, a.showLook)
	if a.full.isFull() {
		c.OnShortcut(0, ui.KeyEscape, a.actions.leaveFull)
	}
}

// announceSong tells screen readers of a new current song: a shortcut or
// a song ending changes it without moving focus.
func (a *app) announceSong(c *ui.Context) {
	if a.mirror.StateGen() == 0 {
		return
	}
	id := a.currentID()
	if id == a.seen.song && a.seen.hasSong {
		return
	}
	isFirst := !a.seen.hasSong
	a.seen.song, a.seen.hasSong = id, true
	if s := a.currentSong(); !isFirst && s.ID != "" {
		c.Announce(locales.NowPlayingSong(locales.SongByArtist(s.Title, s.Artist)))
	}
}

func (a *app) body(c *ui.Context) {
	layout := &th.Layout
	left, right := gutters()
	top, bottom := layout.Gutter, float32(0)
	if layout.PlayerBar == theme.Top {
		top, bottom = 0, layout.Gutter
	}
	body := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(top, right, bottom, left)
	shown := body.Animate("panel", boolToFloat(a.panelOpen()), 260*time.Millisecond)
	// A full view shows the panel itself; the pages' panel, not built,
	// comes back as new (its Up next tab at the top).
	hasPanel := !a.full.isFull()
	body.Children(func() {
		if layout.SidebarSide == theme.Left {
			a.sidebar(c)
		}
		if layout.PanelSide == theme.Left && hasPanel {
			a.panelSlot(c, shown)
		}
		a.mainPanel(c, shown)
		if layout.PanelSide == theme.Right && hasPanel {
			a.panelSlot(c, shown)
		}
		if layout.SidebarSide == theme.Right {
			a.sidebar(c)
		}
	})
}

// gutters is the body's padding: the sidebar has no fill and reaches the
// window's edge, while panels keep a gutter.
func gutters() (left, right float32) {
	layout := &th.Layout
	left, right = layout.Gutter, layout.Gutter
	switch layout.SidebarSide {
	case theme.Left:
		left = 0
	case theme.Right:
		right = 0
	}
	return left, right
}

// panelSlot slides the now-playing panel in from the window's edge as
// shown goes 0 to 1; the gutter to the main panel shows last.
func (a *app) panelSlot(c *ui.Context, shown float32) {
	if shown <= 0 {
		return
	}
	layout := &th.Layout
	width := (layout.Panel + layout.Gutter) * shown
	slot := ui.Row(c).Width(width).Shrink(0).AlignItems(ui.Stretch).ClipX()
	if layout.PanelSide == theme.Left {
		// A row overflows only past its end, so a left panel needs a
		// negative margin to slide out past the window's edge.
		slot.Children(func() {
			a.nowPlaying(c, min(0, width-layout.Panel))
			a.panelResizer(c)
		})
		return
	}
	slot.Justify(ui.End).Children(func() {
		a.nowPlaying(c, 0)
		a.panelResizer(c)
	})
}

// panelResizer is the gutter between the panel and the main panel, which
// the pointer drags to resize the panel; the width is saved once let go.
func (a *app) panelResizer(c *ui.Context) {
	layout := &th.Layout
	edge := ui.Box(c).Absolute().Top(0).Bottom(0).Width(max(layout.Gutter, th.Space(1.5))).
		Cursor(ui.CursorResizeEW)
	wider := float32(-1)
	if layout.PanelSide == theme.Left {
		edge.Right(0)
		wider = 1
	} else {
		edge.Left(0)
	}
	set := &a.look.set
	if dx, _, ok := edge.Dragged(); ok && dx != 0 {
		// Unclamped while held, so the edge stays under the pointer past
		// a bound; Resolve clamps what shows.
		set.PanelWidth = cmp.Or(set.PanelWidth, layout.Panel) + wider*dx
		a.applyLook()
	}
	if _, _, ok := edge.DragEnded(); ok {
		set.PanelWidth = layout.Panel
		a.look.saver.Save(*set)
	}
}

// titleBarRoom is the width the window controls take from the top of a
// region at side, less the covered fraction (0 to 1) of a region sliding
// over it. With the player bar on top, the controls sit over the bar, but
// in a full view, which hides it.
func (a *app) titleBarRoom(c *ui.Context, side theme.Side, covered float32) float32 {
	if th.Layout.PlayerBar == theme.Top && !a.full.isFull() {
		return 0
	}
	bar := c.TitleBar()
	room := bar.Right
	if side == theme.Left {
		room = bar.Left
	}
	return room * (1 - covered)
}

func contentWidth(c *ui.Context, panelShown float32) float32 {
	windowWidth, _ := c.Size()
	layout := &th.Layout
	var sidebar float32
	if layout.SidebarSide != theme.Hidden {
		sidebar = layout.Sidebar
	}
	left, right := gutters()
	return windowWidth - sidebar - left - right - (layout.Panel+layout.Gutter)*panelShown - 2*layout.Page
}

// panelHeight is the height of the panels: the window's, less the player
// bar and the body's gutter, or a full view's gutters.
func (a *app) panelHeight(c *ui.Context) float32 {
	_, windowHeight := c.Size()
	l := &th.Layout
	if a.full.isFull() {
		return windowHeight - 2*l.Gutter
	}
	return windowHeight - l.Player - l.Gutter
}

// panelShown reports whether the panel shows: beside Cover view while the
// window fits it, whatever the layout's side; beside the pages as the
// layout and the panel's toggle say.
func (a *app) panelShown(c *ui.Context) bool {
	switch a.full.shown {
	case fullPages:
		return a.panelOpen()
	case fullCover:
		w, _ := c.Size()
		return coverHasPanel(w)
	}
	return false
}

// panelOpen reports whether the panel opens beside the pages, as the
// layout and the panel's toggle say.
func (a *app) panelOpen() bool { return a.panel.isShown && th.Layout.PanelSide != theme.Hidden }

// panelSide is where the panel shows: a full view keeps it on the right.
func (a *app) panelSide() theme.Side {
	if a.full.isFull() {
		return theme.Right
	}
	return th.Layout.PanelSide
}

func (a *app) mainPanel(c *ui.Context, panelShown float32) {
	// Not clipped: a rounded clip around anything transformed (a pressed
	// pill) draws through a panel-sized mask texture. Pages scroll in
	// square clips, and panelCorners rounds them.
	panel := ui.Column(c).Grow(1).MinWidth(0).Radius(th.Layout.PanelRadius).Background(th.Color.Panel)
	pt := &a.paints
	pt.glow = panel.AnimateColor("glow", coverOf(a.glowArt()).from, ui.Smooth)
	if pt.glowFn == nil {
		pt.glowFn = func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(
				ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 380},
				ui.LinearGradient{From: pt.glow.Alpha(0.3), To: pt.glow.Alpha(0), Angle: 180, Oklab: true},
				th.Layout.PanelRadius,
			)
		}
	}
	panel.Draw(pt.glowFn)
	width := contentWidth(c, panelShown)
	panel.Children(func() {
		a.topBar(c, width, panelShown)
		a.pages(c, width)
		panelCorners(c)
	})
}

// panelCorners paints the window background over the main panel's bottom
// corners, outside its rounding, hiding what scrolls there (the top bar
// does not scroll). In every layout the window background lies beside
// them: the sidebar and player bar have no fill, panels keep a gutter.
func panelCorners(c *ui.Context) {
	radius := th.Layout.PanelRadius
	ui.Box(c).Absolute().Bottom(0).Size(radius, radius).Left(0).Draw(paintCorner[0])
	ui.Box(c).Absolute().Bottom(0).Size(radius, radius).Right(0).Draw(paintCorner[1])
}

var paintCorner = [2]func(*ui.Painter, ui.Rect){cornerPainter(false), cornerPainter(true)}

func cornerPainter(right bool) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		// Stroke the outline, grown by radius, of a larger panel with the
		// same corner at r: clipped to r, the stroke covers just what lies
		// outside the rounding.
		radius := th.Layout.PanelRadius
		size := 8 * radius
		x := r.X - radius
		if right {
			x = r.X - size
		}
		outline := ui.Rect{X: x, Y: r.Y - size, W: size + 2*radius, H: size + 2*radius}
		p.Clip(r, 0, func() { p.Stroke(outline, th.Color.Base, 2*radius, radius) })
	}
}

// clocks caches clock's results by second: every row shows its song's
// length in every build.
var clocks [60 * 60]string

// clock says seconds as the TUI and ytm do (duration.Clock).
func clock(seconds int) string {
	if seconds < 0 || seconds >= len(clocks) {
		return duration.Clock(float64(seconds))
	}
	if clocks[seconds] == "" {
		clocks[seconds] = duration.Clock(float64(seconds))
	}
	return clocks[seconds]
}

// numerals caches numeral's results: table rows show their position in
// every build, and strconv allocates past 99. Playlists hold up to 5000
// songs.
var numerals [5001]string

func numeral(n int) string {
	if n < 0 || n >= len(numerals) {
		return strconv.Itoa(n)
	}
	if numerals[n] == "" {
		numerals[n] = strconv.Itoa(n)
	}
	return numerals[n]
}

// totalLength starts with "· ": the meta line shows it after the owner.
func totalLength(songs []catalog.Song) string {
	return locales.CollectionLength(len(songs), duration.Minutes(catalog.TotalSeconds(songs)))
}

// syncLanguage has music come in the language shown and, once it changes,
// drops what is in the one before: the pages and library fetched, the memo,
// the player bar's strings and the themes' names.
func (a *app) syncLanguage() {
	lang := i18n.Locale()
	if lang == a.seen.lang {
		return
	}
	isFirst := a.seen.lang == ""
	a.seen.lang = lang
	a.client.SetLanguage(lang)
	if isFirst {
		return
	}
	a.loader.ForgetAll()
	a.session.Refetch()
	a.memo = viewMemo{}
	a.bar.seek, a.bar.from = kept[[2]int, string]{}, kept[string, string]{}
	if a.look.isOpen {
		a.themeOptions()
	}
}
