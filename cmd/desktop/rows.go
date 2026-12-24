package main

import (
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// A table's fixed columns, which its head and skeleton line up with.
const (
	numberColumn   = 28
	likeColumn     = 36
	queueColumn    = 36
	durationColumn = 48
	tableArt       = 40 // a table's cover
)

// tableGap is between a table's columns.
func tableGap() float32 { return th.Space(4) }

// tableCoverGap is between a table row's cover and title.
func tableCoverGap() float32 { return th.Space(3.5) }

// actionsColumn holds Like and the queue's button: one cell, not one each,
// as every table row builds it, empty or not.
func actionsColumn() float32 { return likeColumn + tableGap() + queueColumn }

type songRowOpts struct {
	index      int     // position shown in a table or ranked, from 0
	art        float32 // cover size, 0 for none
	albumWidth float32 // album column width, 0 for none
	// isInTable lays the row out in songList's columns.
	isInTable bool
	// isRanked leads with a chart position.
	isRanked   bool
	showsAlbum bool // "artist · album" under the title, not just the artist
	// hasActions shows Like, Add to queue and More on hover or focus; liked
	// songs keep Like.
	hasActions bool
	isCompact  bool // smaller type, for the narrow queue
	// isQueued: the row is the Queue page's, at index in play order.
	// Remove takes Add to queue's place, as Backspace and Delete do.
	isQueued bool
	// takesFocus gives the song button the keyboard focus.
	takesFocus bool
}

// songRow puts the song button's actions beside it, not inside:
// assistive technology reads a button as one leaf, hiding buttons nested
// in it. It reports whether the row has the keyboard focus.
func (a *app) songRow(c *ui.Context, s catalog.Song, opts songRowOpts) (isFocused bool) {
	isCurrent := s.ID == a.currentID()
	text := a.rowText(&s)
	row := ui.Row(c.Key(text.key)).Radius(th.Radius.Control).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	gap := th.Space(3.5)
	switch {
	case opts.isInTable:
		row.Height(th.Layout.Sized().Row).Padding(0, th.Space(3))
		gap = tableGap()
	case opts.isCompact:
		row.Padding(th.Space(1.75), th.Space(2))
		gap = th.Space(3)
	default:
		row.Padding(th.Space(2))
	}
	row.Gap(gap)
	// Focus inside counts as hover, so the actions built only then stay
	// reachable with Tab; their menu too, which goes with them.
	isFocused = row.FocusWithin()
	// Only rows with More keep a menu open; by row, as a song may show twice.
	var rowID uint64
	if opts.hasActions && !opts.isInTable {
		rowID = row.ID()
	}
	hovered := row.Hovered() || isFocused || a.rowMenuShows(rowID)
	switch {
	case hovered:
		row.Background(th.Color.RowHover)
	case isCurrent && opts.isInTable:
		row.Background(th.Color.RowCurrent)
	}
	// One menu for More and a right-click, built only while it shows.
	menu := func(m *ui.Menu) { a.songMenu(c, m, &s, opts, isFocused) }
	row.Children(func() {
		songButton := ui.ButtonBase(c.Key("song")).Grow(1).Shrink(1).MinWidth(0).AlignSelf(ui.Stretch).
			Gap(gap).Justify(ui.Start).Label(text.label)
		songButton.Children(func() { a.songButtonContents(c, s, text, opts, isCurrent, hovered, row) })
		songAccess(row, songButton, text, isCurrent)
		a.bindPlaying(row, opts)
		if opts.takesFocus {
			songButton.Focus()
		}
		if songButton.Clicked() {
			a.playSong(&s)
		}
		a.songActions(c, &s, opts, hovered, rowID, menu)
	})
	if opts.hasActions {
		row.PopoverMenu(menu)
	}
	// Clicks on the row's padding and duration miss the button.
	if row.Clicked() {
		a.playSong(&s)
	}
	if opts.isQueued && (row.Shortcut(0, ui.KeyBackspace) || row.Shortcut(0, ui.KeyDelete)) {
		a.dequeueFocused(c, opts.index, &s)
	}
	return isFocused
}

// songButtonContents is what a click on plays the song: its number or
// rank, cover, title and, where it has a column, album; row holds it.
func (a *app) songButtonContents(c *ui.Context, s catalog.Song, text *rowText, opts songRowOpts, isCurrent, hovered bool, row ui.Element) {
	switch {
	case opts.isInTable:
		a.trackNumber(c, opts.index, isCurrent, hovered)
		ui.Row(c).Grow(1).MinWidth(0).Gap(tableCoverGap()).AlignItems(ui.Center).Children(func() {
			if opts.art > 0 {
				coverArt(c, s.Art, opts.art, th.Radius.Thumb)
			}
			a.songTitle(c, s, text, opts, isCurrent, row)
		})
	default:
		if opts.isRanked {
			chartRank(c, opts.index)
		}
		if opts.art > 0 {
			a.thumb(c, s, opts.art, th.Radius.Thumb, hovered)
		}
		a.songTitle(c, s, text, opts, isCurrent, row)
	}
	if opts.albumWidth > 0 {
		ui.Text(c, s.Album).FontSize(th.Type.Detail).TextColor(th.Color.Muted).Width(opts.albumWidth).SingleLine()
	}
}

// songTitle is the song's title over its artist, and its album where
// shown; row holds it.
func (a *app) songTitle(c *ui.Context, s catalog.Song, text *rowText, opts songRowOpts, isCurrent bool, row ui.Element) {
	ty := &th.Type
	titleSize, subSize, gap := ty.Title, ty.Sub, th.Space(0.75)
	if opts.isCompact {
		titleSize, subSize, gap = ty.Label, ty.Small, th.Space(0.5)
	}
	ui.Column(c).Grow(1).MinWidth(0).Gap(gap).Children(func() {
		title := ui.Text(c, s.Title).FontSize(titleSize).FontWeight(600).SingleLine()
		if isCurrent {
			title.TextColor(th.Color.Accent)
		}
		switch {
		case !opts.showsAlbum || s.Album == "":
			a.artistName(c, &s, row).FontSize(subSize)
		case !row.Hovered() || strings.ContainsFunc(text.sub, isRTL):
			// Whole: cut in two, a right-to-left line would change its order.
			ui.Text(c, text.sub).FontSize(subSize).TextColor(th.Color.Muted).SingleLine()
		default:
			// The artist's link, then the album in the room it leaves.
			ui.Row(c).Children(func() {
				a.artistName(c, &s, row).FontSize(subSize)
				ui.Text(c, text.sub[len(s.Artist):]).FontSize(subSize).TextColor(th.Color.Muted).SingleLine().Grow(1)
			})
		}
	})
}

// songActions builds what follows the song button: Like, Add to queue (or
// Remove) and More where enabled, then the duration, which More replaces
// on hover outside tables. rowID is the row's Element.ID.
func (a *app) songActions(c *ui.Context, s *catalog.Song, opts songRowOpts, hovered bool, rowID uint64, menu func(*ui.Menu)) {
	like := func() {
		if opts.hasActions && (hovered || a.session.IsLiked(s.ID)) {
			a.likeButton(c, s.ID, btnCompact)
		}
	}
	if opts.isInTable {
		// Each button centered in its column's room, as the head lines up.
		pad := (likeColumn - btnCompact.box) / 2
		actions := ui.Row(c).Width(actionsColumn()).Padding(0, pad).Gap(tableGap() + 2*pad).AlignItems(ui.Center)
		actions.Children(func() {
			like()
			if opts.hasActions && hovered {
				a.queueButton(c, s, opts)
			}
		})
		ui.Text(c, songLength(s)).FontSize(th.Type.Detail).TextColor(th.Color.Muted).FontFeatures("tnum").
			Width(durationColumn).TextAlign(ui.End)
		return
	}
	like()
	if opts.hasActions && hovered {
		a.queueButton(c, s, opts)
		a.rowMoreButton(c, rowID, menu)
		return
	}
	size := th.Type.Sub
	if opts.isCompact {
		size = th.Type.Small
	}
	ui.Text(c, songLength(s)).FontSize(size).TextColor(th.Color.Faint).FontFeatures("tnum").
		Width(40).TextAlign(ui.End)
}

// songLength is blank for a song of unknown length, as an artist's top
// songs are.
func songLength(s *catalog.Song) string {
	if s.Seconds <= 0 {
		return ""
	}
	return clock(s.Seconds)
}

// queueButton adds s to the end of the queue or, on the Queue page, takes
// it out.
func (a *app) queueButton(c *ui.Context, s *catalog.Song, opts songRowOpts) {
	if opts.isQueued {
		if iconButton(c, "dequeue", icClose, locales.RemoveFromQueue(), btnCompact, iconOpts{keys: hints.remove}).Clicked() {
			a.dequeue(c, opts.index, s)
		}
		return
	}
	if iconButton(c, "enqueue", icListPlus, locales.AddToQueue(), btnCompact, iconOpts{}).Clicked() {
		a.enqueue(c, s)
	}
}

// rowMenu is the row whose More menu shows, by Element.ID at loc: the
// pointer on the menu leaves the row, whose hover-only More would go.
type rowMenu struct {
	loc string
	row uint64
	// built: the row was built this pass; one gone, as by a reload, forgets
	// the menu.
	built bool
	// open is each More button's PopoverMenuButtonOptions.Open in turn: a
	// bool of the button's own would move to the heap.
	open bool
}

func (a *app) rowMenuShows(rowID uint64) bool {
	return rowID != 0 && a.rowMenu.row == rowID && a.rowMenu.loc == a.router.Location()
}

// rowMoreButton opens menu, of the row rowID, below it.
func (a *app) rowMoreButton(c *ui.Context, rowID uint64, menu func(*ui.Menu)) {
	wasOpen := a.rowMenuShows(rowID)
	a.rowMenu.built = a.rowMenu.built || wasOpen
	a.rowMenu.open = wasOpen
	more := iconButton(c, "more", icMore, locales.More(), btnCompact, iconOpts{})
	place := endMenu
	// Only the pointer or the keys on it open the menu: Open costs the
	// button state, which every row hovered would make.
	if wasOpen || more.Hovered() || more.Focused() {
		place.Open = &a.rowMenu.open
	}
	more.PopoverMenuButton(menu, place)
	switch isOpen := a.rowMenu.open; {
	case isOpen && !wasOpen:
		a.rowMenu = rowMenu{loc: a.router.Location(), row: rowID, built: true}
	case !isOpen && wasOpen:
		a.rowMenu = rowMenu{}
	}
}

// endRowMenu forgets the row menu if no row built it this pass.
func (a *app) endRowMenu() {
	if !a.rowMenu.built {
		a.rowMenu = rowMenu{}
	}
	a.rowMenu.built = false
}

// songMenu is a song row's menu, its More button's and its right-click's.
// isFocused is the row's: Remove hands the focus on, as Backspace does,
// if the row had it as the menu opened.
func (a *app) songMenu(c *ui.Context, m *ui.Menu, s *catalog.Song, opts songRowOpts, isFocused bool) {
	icons := menuIcons()
	if m.Item(locales.PlayNext()).ID("next").Icon(icons.playNext).Chosen() {
		a.enqueueNext(c, s)
	}
	if !opts.isQueued && m.Item(locales.AddToQueue()).ID("enqueue").Icon(icons.enqueue).Chosen() {
		a.enqueue(c, s)
	}
	m.Separator()
	a.albumItem(m, s)
	a.artistItem(m, s)
	a.likeItem(m, s.ID)
	a.playlistMenu(m, s)
	if opts.isInTable && !opts.isQueued {
		a.removeFromPlaylistItem(m, s, opts.index)
	}
	if opts.isQueued {
		st := &a.page.queue
		st.menuShown = true
		if isFocused {
			// The pass the menu opens, before it takes the focus.
			st.menuFrom = s.ID
		}
		m.Separator()
		if m.Item(locales.RemoveFromQueue()).ID("dequeue").Icon(icons.remove).Danger().Chosen() {
			if st.menuFrom == s.ID {
				a.dequeueFocused(c, opts.index, s)
			} else {
				a.dequeue(c, opts.index, s)
			}
		}
	}
}

func (a *app) trackNumber(c *ui.Context, index int, isCurrent, hovered bool) {
	ui.Row(c).Width(numberColumn).Justify(ui.Center).Children(func() {
		switch {
		case hovered && isCurrent && a.isPlaying():
			ui.Icon(c, icPause).Size(14, 14).TextColor(th.Color.Text)
		case hovered:
			ui.Icon(c, icPlay).Size(14, 14).TextColor(th.Color.Text)
		case isCurrent:
			eqBars(c, a.eqDancing(), th.Color.Accent, 14)
		default:
			ui.Text(c, numeral(index+1)).FontSize(th.Type.Label).TextColor(th.Color.Muted).FontFeatures("tnum")
		}
	})
}

// chartRank is a song's position in a chart: no source reports a trend.
func chartRank(c *ui.Context, index int) {
	ui.Text(c, numeral(index+1)).FontSize(th.Type.Minor).FontWeight(700).TextColor(th.Color.Muted).FontFeatures("tnum").
		Width(26).TextAlign(ui.Center)
}
