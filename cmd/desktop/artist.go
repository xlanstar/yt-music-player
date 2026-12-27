package main

import (
	"strconv"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// artistView is what an artist's page shows, made once per page and
// catalog Gen.
type artistView struct {
	page catalog.ArtistPage
	// head is the artist as a collection of their top songs.
	head                     collection
	albums, singles, related []cardText
}

type artistKey struct {
	id    string
	music uint64 // the catalog's Gen
}

// artistPage is an artist's head, Play for their top songs, the songs, then
// shelves of their albums, singles and the artists their fans like.
func (a *app) artistPage(c *ui.Context, w float32, r *ui.Route, id string) {
	res := fetchstate.Resource{Kind: fetchstate.Artist, ID: id}
	switch f := a.fetches.Get(res); f.State {
	case fetchstate.Missing:
		notFound(c)
		return
	case fetchstate.Failed:
		r.Title(locales.Artist())
		loadFailed(c, locales.ArtistFailed(), f.Err, func() { a.loader.Retry(res) })
		return
	}
	v := a.artistView(id)
	if v == nil {
		r.Title(locales.Artist())
		collectionSkeleton(c, w, locales.Artist())
		return
	}
	r.Title(v.head.title)
	scrollPage(c, func() {
		ui.Column(c).Padding(th.Space(2), th.Layout.Page, th.Space(12)).Gap(th.Space(9)).Children(func() {
			ui.Column(c).Children(func() {
				collectionHead(c, w, v.head)
				a.collectionActions(c, v.head)
			})
			if len(v.page.Songs) > 0 {
				a.topSongs(c, v.page.Songs)
			}
			a.releaseShelf(c, "albums", locales.Albums(), v.page.Albums, v.albums)
			a.releaseShelf(c, "singles", locales.SinglesAndEPs(), v.page.Singles, v.singles)
			if len(v.page.Related) > 0 {
				a.artistShelf(c, "related", locales.FansAlsoLike(), v.page.Related, v.related)
			}
		})
	})
}

// artistView is nil until the artist's page is in the catalog.
func (a *app) artistView(id string) *artistView {
	m := &a.memo.artist
	if !m.stale(artistKey{id: id, music: a.cat.Gen()}) {
		return m.v
	}
	m.v = nil
	page, ok := a.cat.Artist(id)
	if !ok {
		return nil
	}
	v := &artistView{
		page: page,
		head: collection{
			kind: artistCollection, eyebrow: locales.Artist(), title: page.Artist.Name, art: page.Artist.Art,
			songs: page.Songs,
		},
		albums:  artistReleaseCards(page.Albums),
		singles: artistReleaseCards(page.Singles),
		related: artistCards(page.Related),
	}
	if page.Subscribers != "" {
		v.head.meta = locales.ArtistSubscribers(page.Subscribers)
	}
	m.v = v
	return v
}

func (a *app) topSongs(c *ui.Context, songs []catalog.Song) {
	ui.Column(c).Gap(th.Space(1.5)).Children(func() {
		heading(c, locales.TopSongs(), th.Type.Minor, 2).MarginBottom(th.Space(2))
		ui.Column(c).Margin(0, -th.Space(2)).FocusGroup(ui.Vertical).Children(func() {
			for _, s := range songs {
				a.songRow(c, s, songRowOpts{art: th.Layout.Sized().RowArt, showsAlbum: true, hasActions: true})
			}
		})
	})
}

func (a *app) releaseShelf(c *ui.Context, key, title string, albums []catalog.Album, cards []cardText) {
	if len(albums) == 0 {
		return
	}
	ui.Column(c).Children(func() {
		sectionHeader(c, nil, "", title, "")
		shelf(c, key, func() {
			size := th.Layout.Sized().SmallCard
			for i := range albums {
				al := &albums[i]
				if mediaCard(c, cards[i].key, al.Art, al.Title, cards[i].sub, cardOpts{size: size}).Clicked() {
					a.router.Push(albumPath(al.ID))
				}
			}
		})
	})
}

// artistShelf is a shelf of artists' round cards, each opening the
// artist's page.
func (a *app) artistShelf(c *ui.Context, key, title string, artists []catalog.Artist, cards []cardText) {
	ui.Column(c).Children(func() {
		sectionHeader(c, nil, "", title, "")
		shelf(c, key, func() {
			size := th.Layout.Sized().SmallCard
			for i := range artists {
				a.artistCard(c, &artists[i], cards[i], cardOpts{size: size})
			}
		})
	})
}

// artistCard opens the artist's page, when the artist's channel is known.
func (a *app) artistCard(c *ui.Context, ar *catalog.Artist, text cardText, opts cardOpts) {
	opts.isRound = true
	if mediaCard(c, text.key, ar.Art, ar.Name, text.sub, opts).Clicked() && ar.ID != "" {
		a.router.Push(artistPath(ar.ID))
	}
}

func artistReleaseCards(albums []catalog.Album) []cardText {
	cards := make([]cardText, len(albums))
	for i, al := range albums {
		cards[i] = cardText{key: al.ID, sub: artistReleaseLine(al)}
	}
	return cards
}

// artistReleaseLine is a release's line on its artist's page: its year,
// after its kind unless an album.
func artistReleaseLine(al catalog.Album) string {
	year := ""
	if al.Year > 0 {
		year = strconv.Itoa(al.Year)
	}
	switch {
	case al.Kind == catalog.ReleaseAlbum || al.Kind == "":
		return year
	case year == "":
		return albumKind(al.Kind)
	}
	return albumKind(al.Kind) + " · " + year
}

func artistCards(artists []catalog.Artist) []cardText {
	cards := make([]cardText, len(artists))
	for i, ar := range artists {
		cards[i] = cardText{key: ar.Key(), sub: locales.Artist()}
	}
	return cards
}
