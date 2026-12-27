package main

import (
	"fmt"
	"slices"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/session"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

type collectionKind uint8

const (
	noCollection collectionKind = iota
	albumCollection
	playlistCollection
	likedMusicCollection // a playlist that says how likes fill it
	artistCollection     // an artist's top songs, under their round art
)

type collection struct {
	kind                        collectionKind
	eyebrow, title, owner, meta string
	// ownerPath is the owner's page, "" for none: an album's artist's.
	ownerPath string
	// ownerArt is an album's artist's picture, "" when unknown.
	ownerArt catalog.Art
	art      catalog.Art
	songs    []catalog.Song
	// saves is what Save to library saves, zero for none: Liked music and
	// the account's own playlists are in the library for good.
	saves fetchstate.Resource
}

func (a *app) likedCollection() collection {
	owner := a.session.Account().Name
	if owner == "" {
		owner = locales.You()
	}
	m := &a.memo.collection
	if m.stale(collectionKey{session.LikedRes, a.cat.Gen(), a.session.LikesGen(), owner}) {
		songs := a.session.LikedSongs()
		m.v = collection{
			kind: likedMusicCollection, eyebrow: locales.AutoPlaylist(), title: locales.LikedMusic(), owner: owner,
			meta: totalLength(songs), art: artLiked, songs: songs,
		}
	}
	return m.v
}

func (a *app) itemPage(c *ui.Context, w float32, r *ui.Route, res fetchstate.Resource) {
	label, failed := locales.Album(), locales.AlbumFailed()
	if res.Kind == fetchstate.Playlist {
		label, failed = locales.Playlist(), locales.PlaylistFailed()
	}
	f := a.fetches.Get(res)
	switch f.State {
	case fetchstate.Missing:
		notFound(c)
		return
	case fetchstate.Failed:
		r.Title(label)
		loadFailed(c, failed, f.Err, func() { a.loader.Retry(res) })
		return
	}
	col := a.cachedCollection(res)
	// Feeds list albums and playlists without their songs: don't show one as
	// empty while its songs load.
	isLoading := f.State == fetchstate.Idle || f.State == fetchstate.Loading
	if col.kind == noCollection || len(col.songs) == 0 && isLoading {
		r.Title(label)
		collectionSkeleton(c, w, label)
		return
	}
	r.Title(col.title)
	a.collectionPage(c, w, col)
}

// cachedCollection is noCollection when the catalog lacks res.
func (a *app) cachedCollection(res fetchstate.Resource) collection {
	m := &a.memo.collection
	if !m.stale(collectionKey{res: res, music: a.cat.Gen()}) {
		return m.v
	}
	m.v = collection{}
	if res.Kind == fetchstate.Album {
		if al, ok := a.cat.Album(res.ID); ok {
			songs := a.cat.AlbumTracks(al.ID)
			meta := totalLength(songs)
			if al.Year > 0 {
				meta = fmt.Sprintf("· %d %s", al.Year, meta)
			}
			m.v = collection{
				kind: albumCollection, eyebrow: albumKind(al.Kind), title: al.Title, owner: al.Artist,
				ownerArt: al.ArtistArt, meta: meta, art: al.Art, songs: songs, saves: res,
			}
			if al.ArtistID != "" {
				m.v.ownerPath = artistPath(al.ArtistID)
			}
		}
		return m.v
	}
	if pl, ok := a.cat.Playlist(res.ID); ok {
		songs := a.cat.SongsByID(pl.Songs)
		m.v = collection{
			kind: playlistCollection, eyebrow: locales.Playlist(), title: pl.Name, owner: pl.Owner,
			meta: totalLength(songs), art: pl.Art, songs: songs,
		}
		if !pl.Editable && pl.ID != catalog.LikedID {
			m.v.saves = res
		}
	}
	return m.v
}

// albumKind says an album's release type in the app's language.
func albumKind(k catalog.Release) string {
	switch k {
	case catalog.ReleaseAlbum:
		return locales.Album()
	case catalog.ReleaseEP:
		return locales.AlbumEP()
	case catalog.ReleaseSingle:
		return locales.AlbumSingle()
	}
	return string(k)
}

func (a *app) collectionPage(c *ui.Context, w float32, col collection) {
	ty := &th.Type
	// An album's art and title would repeat on every row.
	t := songTable{songs: col.songs, showAlbum: col.kind != albumCollection, name: col.title}
	a.songTable(c, nil, &t, w, th.Space(2), func() {
		ui.Column(c).Padding(0, rowBleed).Children(func() {
			collectionHead(c, w, col)
			a.collectionActions(c, col)
			if len(col.songs) == 0 {
				ui.Column(c).Padding(th.Space(12), 0).Gap(th.Space(1.5)).AlignItems(ui.Center).Children(func() {
					heading(c, locales.NothingHereYet(), ty.Minor, 2)
					if col.kind == likedMusicCollection {
						ui.Text(c, locales.LikedEmpty()).TextColor(th.Color.Muted)
					}
				})
			}
		})
	})
}

// collectionHead is a collection's art beside what it is, its title and
// the line under it: the owner, a link to their page if any, and meta.
func collectionHead(c *ui.Context, w float32, col collection) {
	ty := &th.Type
	radius := th.Radius.Large
	if col.kind == artistCollection {
		radius = th.Radius.Pill
	}
	ui.Row(c).Gap(th.Space(7)).AlignItems(ui.End).Children(func() {
		coverArt(c, col.art, collectionArt(w), radius).Shadow(0, 24, 60, -8, th.Color.Shadow.Alpha(0.6))
		ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(2.5)).Children(func() {
			eyebrow(c, col.eyebrow)
			heading(c, col.title, ty.Display, 1).MaxLines(2).LineHeight(1.05)
			ui.Row(c).Gap(th.Space(2)).AlignItems(ui.Center).MarginTop(th.Space(1)).Children(func() {
				if col.owner != "" {
					switch {
					case col.ownerArt != "":
						coverArt(c, col.ownerArt, ownerAvatar, th.Radius.Pill)
					case col.kind != albumCollection:
						ui.Avatar(c, col.owner, nil).Size(ownerAvatar, ownerAvatar)
					}
					var owner ui.Element
					if col.ownerPath != "" {
						owner = ui.Link(c, col.owner, col.ownerPath).TextColor(th.Color.Text)
					} else {
						owner = ui.Text(c, col.owner)
					}
					owner.FontSize(ty.Label).FontWeight(600).SingleLine()
				}
				ui.Text(c, col.meta).FontSize(ty.Label).TextColor(th.Color.Muted).SingleLine()
			})
		})
	})
}

// ownerAvatar is the side of the picture beside a collection's owner.
const ownerAvatar = 22

func collectionArt(w float32) float32 {
	if w < 640 {
		return 168
	}
	return 220
}

func collectionSkeleton(c *ui.Context, w float32, label string) {
	artSize := collectionArt(w)
	ui.Column(c).Grow(1).Padding(th.Space(2), th.Layout.Page, th.Space(12)).Children(func() {
		ui.Row(c).Gap(th.Space(7)).AlignItems(ui.End).Children(func() {
			bone(c, artSize, artSize, th.Radius.Large)
			ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(3.5)).Children(func() {
				eyebrow(c, label)
				bone(c, max(min(w-artSize-th.Space(7), 420), 120), 48, 10)
				bone(c, 220, 16, 8)
			})
		})
		ui.Row(c).Height(56).Margin(th.Space(7), 0, th.Space(3), 0).AlignItems(ui.Center).
			Children(func() { loadingStatus(c) })
		for range 6 {
			row := ui.Row(c).Height(th.Layout.Sized().Row).Padding(0, th.Space(3)).Gap(th.Space(4)).
				AlignItems(ui.Center)
			row.Children(func() {
				bone(c, numberColumn, 14, 7)
				boneLines(c, 200, 120)
				bone(c, 36, 12, 6)
			})
		}
	})
}

// collectionActions are Play, Shuffle, Add to queue and More, with Save to
// library for an album or another's playlist.
func (a *app) collectionActions(c *ui.Context, col collection) {
	songs := col.songs
	holdsCurrent := a.holdsCurrent(songs)
	row := ui.Row(c).Gap(th.Space(2.5)).AlignItems(ui.Center).Margin(th.Space(7), 0, th.Space(3), 0).
		FocusGroup(ui.Horizontal)
	isEmpty := len(songs) == 0
	row.Children(func() {
		icon, label := icPlay, locales.Play()
		if holdsCurrent && a.isPlaying() {
			icon, label = icPause, locales.Pause()
		}
		play := roundPlayButton(c, "play-all", icon, label, btnPlayAll, th.Color.Accent, th.Color.AccentText, isEmpty)
		if !isEmpty {
			play.Shadow(0, 8, 24, 0, th.Color.Accent.Alpha(0.35))
		}
		if play.Hovered() && !isEmpty {
			play.Background(th.Color.Accent.Mix(th.Color.Light, 0.08))
		}
		if play.Clicked() {
			if holdsCurrent {
				a.client.Toggle()
			} else {
				a.client.PlayAll(songIDs(songs), songs)
			}
		}
		ui.Box(c).Width(th.Space(1.5))
		a.shuffleButton(c, btnAction)
		enqueue := iconOpts{isDisabled: isEmpty}
		if iconButton(c, "enqueue", icListPlus, locales.AddToQueue(), btnAction, enqueue).Clicked() {
			a.enqueueAll(c, songs)
		}
		if col.saves != (fetchstate.Resource{}) {
			a.saveButton(c, col.saves)
		}
		more := iconButton(c, "more", icMore, locales.More(), btnAction, enqueue)
		more.PopoverMenuButton(func(m *ui.Menu) { a.collectionMenu(c, m, songs) })
	})
}

// saveButton's label stays Save to library, pressed while res is saved.
// Not knowing the library, it is disabled rather than say it lacks res.
func (a *app) saveButton(c *ui.Context, res fetchstate.Resource) {
	saved := a.isSaved(res)
	icon, opts := icPlus, iconOpts{isToggle: true, isChecked: saved}
	if saved {
		icon, opts.tip, opts.fg = icCheck, locales.RemoveFromLibrary(), th.Color.Accent
	}
	library := a.fetches.Get(session.LibraryRes).State
	opts.isDisabled = library != fetchstate.Loaded && library != fetchstate.SignedOut
	if iconButton(c, "save", icon, locales.SaveToLibrary(), btnAction, opts).Clicked() {
		a.session.SetSaved(res, !saved)
	}
}

// isSaved is memoized, as holdsCurrent is.
func (a *app) isSaved(res fetchstate.Resource) bool {
	m := &a.memo.saved
	if m.stale(savedKey{res: res, albums: keyOf(a.session.Library().Albums), music: a.cat.Gen()}) {
		m.v = a.session.IsSaved(res)
	}
	return m.v
}

// collectionMenu is an album's or playlist's More menu: its songs, all at
// once.
func (a *app) collectionMenu(c *ui.Context, m *ui.Menu, songs []catalog.Song) {
	icons := menuIcons()
	if m.Item(locales.PlayNext()).ID("next").Icon(icons.playNext).Chosen() {
		a.enqueueAllNext(c, songs)
	}
	if m.Item(locales.AddToQueue()).ID("enqueue").Icon(icons.enqueue).Chosen() {
		a.enqueueAll(c, songs)
	}
}

// holdsCurrent is memoized, as a scan of thousands of songs would run
// every frame.
func (a *app) holdsCurrent(songs []catalog.Song) bool {
	current := a.currentID()
	key := holdsKey{n: len(songs), current: current}
	if len(songs) > 0 {
		key.first = &songs[0]
	}
	m := &a.memo.holds
	if m.stale(key) {
		m.v = slices.ContainsFunc(songs, func(s catalog.Song) bool { return s.ID == current })
	}
	return m.v
}

// rowBleed is how far rows reach past the page padding, so their hover fill
// surrounds cover and text that align with the page.
const rowBleed = 12

// pageHeaderKey can never equal a song ID, a string, and MyGo hashes an
// int64 as it is: a struct key would go through reflection every frame.
const pageHeaderKey int64 = -1

// pageList is a page as one list, the header then count rows, building only
// those in view. Rows follow their items by key when key is set. The router
// keeps the scroll position unless state does. It returns the list, to name.
func pageList(
	c *ui.Context,
	state *ui.ListState,
	top float32,
	count int,
	key func(i int) any,
	header func(),
	row func(i int),
) ui.Element {
	list := ui.List(c, state, count+1).Grow(1).Padding(top, th.Layout.Page-rowBleed, th.Space(12)).
		ScrollbarInsets(0, 0, th.Layout.PanelRadius)
	if key != nil {
		list.ItemKey(func(i int) any {
			if i == 0 {
				return pageHeaderKey
			}
			return key(i - 1)
		})
	}
	return list.Rows(func(r ui.ListRow) {
		if r.Index == 0 {
			ui.Column(c).Children(header)
			return
		}
		row(r.Index - 1)
	})
}

func (a *app) songList(
	c *ui.Context,
	state *ui.ListState,
	songs []catalog.Song,
	showAlbum bool,
	w, top float32,
	header func(),
) {
	a.songTable(c, state, &songTable{songs: songs, showAlbum: showAlbum}, w, top, header)
}

// songTable is what a table of songs lists: songs, or the queue's IDs,
// whose rows read the Mirror's songs rather than a copy of thousands.
type songTable struct {
	songs []catalog.Song
	queue []string
	// focus is the song whose row takes the keyboard focus, "" none.
	focus     string
	showAlbum bool
	// name names the list for assistive technology, "" none.
	name string
}

func (t *songTable) len() int {
	if t.queue != nil {
		return len(t.queue)
	}
	return len(t.songs)
}

func (a *app) tableSong(t *songTable, i int) catalog.Song {
	if t.queue != nil {
		return a.queueSong(t.queue[i])
	}
	return t.songs[i]
}

// tableRows is what a songTable's closures share: one allocation a
// build, not one for each.
type tableRows struct {
	t       songTable
	opts    songRowOpts
	focused string
}

// songTable lists t under header and the table's head, and returns the
// song whose row has the keyboard focus, "" for none.
func (a *app) songTable(c *ui.Context, state *ui.ListState, t *songTable, w, top float32, header func()) string {
	r := tableRows{t: *t, opts: songRowOpts{isInTable: true, hasActions: true, isQueued: t.queue != nil}}
	if t.showAlbum {
		r.opts.art, r.opts.albumWidth = tableColumns(w)
	}
	n := t.len()
	key := func(i int) any {
		s := a.tableSong(&r.t, i)
		return a.rowText(&s).key
	}
	list := pageList(c, state, top, n, key, func() {
		head := ui.Column(c)
		if state != nil && state.Reorder != nil {
			// The header is row 0, which drags as rows do: taking the
			// pointer's moves, it keeps a press on its text, as its
			// buttons do theirs. Reorder must still ignore row 0.
			head.Dragged()
		}
		head.Children(func() {
			header()
			if n > 0 {
				tableHead(c, r.opts.albumWidth)
			}
		})
	}, func(i int) {
		s := a.tableSong(&r.t, i)
		r.opts.index = i
		r.opts.takesFocus = r.t.focus != "" && s.ID == r.t.focus
		if a.songRow(c, s, r.opts) {
			r.focused = s.ID
		}
	})
	list.Label(r.t.name)
	return r.focused
}

// titleMinWidth is the room a table keeps for its titles, which tableColumns
// takes from the album, then the cover.
const titleMinWidth = 96

// tableColumns sizes the cover and album of a table w wide, 0 for a column
// left out. Rows' padding and their bleed past the page ([rowBleed]) cancel,
// so w is the room of a row's cells.
func tableColumns(w float32) (art, album float32) {
	room := w - numberColumn - actionsColumn() - durationColumn - 3*tableGap() - titleMinWidth
	album = min(max(w*0.24, 120), 260)
	switch {
	case room >= tableArt+tableCoverGap()+album+tableGap():
		return tableArt, album
	case room >= tableArt+tableCoverGap():
		return tableArt, 0
	}
	return 0, 0
}

// tableHead names the columns; albumWidth is 0 for a table without Album.
func tableHead(c *ui.Context, albumWidth float32) {
	ui.Row(c).Height(36).Padding(0, th.Space(3)).Gap(th.Space(4)).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(th.Color.Line).MarginBottom(th.Space(2)).
		TextColor(th.Color.Faint).FontSize(th.Type.Small).FontWeight(600).Children(func() {
		ui.Text(c, "#").Width(numberColumn).TextAlign(ui.Center)
		ui.Text(c, locales.ColumnTitle()).LetterSpacing(1).Grow(1)
		if albumWidth > 0 {
			ui.Text(c, locales.ColumnAlbum()).LetterSpacing(1).Width(albumWidth)
		}
		ui.Box(c).Width(actionsColumn())
		ui.Row(c).Width(durationColumn).Justify(ui.End).Children(func() { ui.Icon(c, icClock).Size(15, 15) })
	})
}
