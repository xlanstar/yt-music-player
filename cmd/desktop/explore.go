package main

import (
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// exploreSection is one of Explore's sections, 0 none.
type exploreSection uint8

const (
	_ exploreSection = iota
	exploreReleases
	exploreCharts
	exploreMoods
)

func (a *app) explorePage(c *ui.Context, w float32) {
	ui.Column(c).Padding(th.Space(1), th.Layout.Page, th.Space(12)).Gap(th.Space(10)).Children(func() {
		e := a.loader.Explore()
		f := a.feedState(loader.ExploreRes)
		isEmpty := len(e.Moods) == 0 && len(e.NewReleases) == 0 && len(e.Trending) == 0
		ui.Column(c).Gap(th.Space(4.5)).Children(func() {
			heading(c, locales.NavExplore(), th.Type.Page, 1)
			if f.State == fetchstate.Loading || f.State == fetchstate.Loaded && !isEmpty {
				a.exploreTiles(c, e, f.State == fetchstate.Loading)
			}
		})
		switch {
		case f.State == fetchstate.Failed:
			loadFailed(c, locales.ExploreFailed(), f.Err, func() { a.loader.Retry(loader.ExploreRes) })
		case f.State == fetchstate.Loading:
			exploreSkeleton(c, w)
		case isEmpty:
			message(c, icCompass, locales.ExploreEmptyTitle(), locales.ExploreEmptyDetail(), 2, nil)
		default:
			a.exploreSections(c, w, e)
		}
	})
}

// exploreTiles lead to e's sections, those with something in them.
func (a *app) exploreTiles(c *ui.Context, e *catalog.Explore, isLoading bool) {
	col := &th.Color
	ui.Row(c).Gap(th.Space(3.5)).FocusGroup(ui.Horizontal).Children(func() {
		for _, tile := range [...]struct {
			target  *navTarget
			tint    ui.Color
			section exploreSection
			count   int
		}{
			{&releasesTile, col.Releases, exploreReleases, len(e.NewReleases)},
			{&chartsTile, col.Charts, exploreCharts, len(e.Trending)},
			{&moodsTile, col.Moods, exploreMoods, len(e.Moods)},
		} {
			switch {
			case isLoading:
				ui.Box(c).Grow(1).Basis(0).Height(tileHeight).Radius(th.Radius.Large).Background(col.Raised)
			case tile.count > 0 && exploreTile(c, tile.target, tile.tint).Clicked():
				a.page.section = tile.section
			}
		}
	})
}

// section is a section of Explore, which its tile brings into view and
// gives the focus, for Tab to go on from; Tab itself passes over it.
func (a *app) section(c *ui.Context, s exploreSection, title string, content func()) {
	col := ui.Column(c).Role(ui.RoleRegion).Label(title).TabStop(false).FocusRing(false)
	if a.page.section == s {
		a.page.section = 0
		col.Focus(ui.FocusOptions{PreventScroll: true})
		col.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart, Animation: &ui.Smooth})
	}
	col.Children(content)
}

func (a *app) exploreSections(c *ui.Context, w float32, e *catalog.Explore) {
	size := th.Layout.Sized()
	if len(e.Moods) > 0 {
		a.section(c, exploreMoods, locales.MoodsAndGenres(), func() {
			sectionHeader(c, nil, "", locales.MoodsAndGenres(), "")
			keys := a.moodKeys()
			grid := ui.Grid(c).Columns(moodColumns(w)).Gap(th.Space(3)).FocusGroup(ui.Horizontal | ui.Vertical)
			grid.Children(func() {
				for i := range e.Moods {
					if moodTile(c, keys[i], &e.Moods[i]).Clicked() {
						a.router.Push(moodPath(&e.Moods[i]))
					}
				}
			})
		})
	}
	if len(e.NewReleases) > 0 {
		a.section(c, exploreReleases, locales.NewAlbumsAndSingles(), func() {
			sectionHeader(c, nil, "", locales.NewAlbumsAndSingles(), "")
			cards := a.releaseCards()
			shelf(c, "new", func() {
				for i, al := range e.NewReleases {
					a.feedCard(c, &catalog.Item{Kind: catalog.ItemAlbum, Album: al}, cards[i], cardOpts{size: size.SmallCard})
				}
			})
		})
	}
	if len(e.Trending) > 0 {
		a.section(c, exploreCharts, locales.Trending(), func() {
			sectionHeader(c, nil, locales.ThisWeek(), locales.Trending(), "")
			grid := ui.Grid(c).Columns(trendingColumns(w)).GapX(th.Space(6)).GapY(th.Space(0.5)).
				Margin(0, -th.Space(2)).FocusGroup(ui.Horizontal | ui.Vertical)
			grid.Children(func() {
				for rank, s := range e.Trending {
					a.songRow(c, s, songRowOpts{isRanked: true, index: rank, art: size.RowArt})
				}
			})
		})
	}
}

func (a *app) releaseCards() []cardText {
	releases := a.loader.Explore().NewReleases
	if len(releases) == 0 {
		return nil
	}
	m := &a.memo.releases
	if m.stale(feedKey{&releases[0], len(releases)}) {
		m.v = make([]cardText, len(releases))
		for i, al := range releases {
			m.v[i] = cardText{key: al.ID, sub: cardSub(catalog.Item{Kind: catalog.ItemAlbum, Album: al})}
		}
	}
	return m.v
}

func (a *app) moodKeys() []any {
	moods := a.loader.Explore().Moods
	m := &a.memo.moods
	if m.stale(keyOf(moods)) {
		m.v = make([]any, len(moods))
		for i, mood := range moods {
			m.v[i] = mood.Key()
		}
	}
	return m.v
}

func moodColumns(w float32) int     { return columnsFor(w, 190, 2, 6) }
func trendingColumns(w float32) int { return columnsFor(w, 380, 1, 2) }

func exploreSkeleton(c *ui.Context, w float32) {
	size := th.Layout.Sized()
	loadingStatus(c).MarginBottom(-th.Space(6))
	ui.Column(c).Gap(th.Space(4)).Children(func() {
		bone(c, 200, 22, 8)
		cols := moodColumns(w)
		ui.Grid(c).Columns(cols).Gap(th.Space(3)).Children(func() {
			for range cols * 2 {
				bone(c, 0, 52, th.Radius.Control)
			}
		})
	})
	cardsSkeleton(c, w, size.SmallCard)
	ui.Column(c).Gap(th.Space(4)).Children(func() {
		bone(c, 160, 22, 8)
		ui.Grid(c).Columns(trendingColumns(w)).GapX(th.Space(6)).GapY(th.Space(4.5)).Children(func() {
			for range 8 {
				ui.Row(c).Gap(th.Space(3.5)).AlignItems(ui.Center).Children(func() {
					bone(c, 36, 18, 6)
					bone(c, size.RowArt, size.RowArt, th.Radius.Thumb)
					boneLines(c, 160, 110)
				})
			}
		})
	})
}

var (
	releasesTile = navTarget{key: "New releases", label: locales.NewReleases, icon: icDisc}
	chartsTile   = navTarget{key: "Charts", label: locales.Charts, icon: icTrending}
	moodsTile    = navTarget{key: "Moods & genres", label: locales.MoodsAndGenres, icon: icGrid}
)

const tileHeight = 76

func exploreTile(c *ui.Context, t *navTarget, tint ui.Color) ui.Element {
	icon, label := t.icon, t.label()
	tile := ui.ButtonBase(c.Key(t.key)).Grow(1).Basis(0).Height(tileHeight).Padding(0, th.Space(4.5)).Gap(th.Space(3.5)).
		Radius(th.Radius.Large).AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).KeepFocus()
	raise(tile)
	tile.Transition(colorFade).Children(func() {
		ui.Box(c).Size(42, 42).Radius(th.Radius.Card).Center().Background(tint.Alpha(0.16)).Children(func() {
			ui.Icon(c, icon).Size(20, 20).TextColor(tint)
		})
		ui.Text(c, label).FontSize(th.Type.Tile).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
	})
	return tile
}

func moodTile(c *ui.Context, key any, m *catalog.Mood) ui.Element {
	tile := ui.ButtonBase(c.Key(key)).Height(52).Padding(0, th.Space(4.5)).Radius(th.Radius.Control).
		AlignItems(ui.Center).Justify(ui.Start).Clip().Cursor(ui.CursorPointer).KeepFocus()
	raise(tile)
	tile.Children(func() {
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(5).Background(oklch(m.Tint.L, m.Tint.C, m.Tint.H))
		ui.Text(c, m.Name).FontSize(th.Type.Title).FontWeight(600).SingleLine()
	})
	return tile
}
