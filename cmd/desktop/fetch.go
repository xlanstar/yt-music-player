package main

import (
	"net/url"
	"strings"
	"time"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"

	"github.com/egoist/mygo/ui"
)

var idRoutes = [...]struct {
	prefix string
	kind   fetchstate.Kind
}{
	{albumPrefix, fetchstate.Album},
	{playlistPrefix, fetchstate.Playlist},
	{artistPrefix, fetchstate.Artist},
	{moodPrefix, fetchstate.ExploreMood},
}

// resourceAt returns what a router location fetches, or the zero
// Resource. IDs come from the escaped path, as in Route.Param, so an
// escaped slash stays in the ID.
func resourceAt(loc string) fetchstate.Resource {
	u, err := url.Parse(loc)
	if err != nil {
		return fetchstate.Resource{}
	}
	path := u.EscapedPath()
	switch path {
	case pathHome, "/":
		return loader.HomeRes
	case pathExplore:
		return loader.ExploreRes
	}
	for _, route := range idRoutes {
		rest, ok := strings.CutPrefix(path, route.prefix)
		if !ok || rest == "" || strings.Contains(rest, "/") {
			continue
		}
		if id, err := url.PathUnescape(rest); err == nil {
			return fetchstate.Resource{Kind: route.kind, ID: id}
		}
	}
	return fetchstate.Resource{}
}

// syncLoad tells the loader what the location shows, however the router
// got there, and on Home which of its moods.
func (a *app) syncLoad() {
	loc := a.router.Location()
	isNew := loc != a.seen.loc
	res := a.seen.page
	if isNew {
		a.seen.loc, res = loc, resourceAt(loc)
	}
	if res == loader.HomeRes || res.Kind == fetchstate.HomeMood {
		res = a.homeRes()
	}
	if isNew || res != a.seen.page {
		a.seen.page = res
		a.loader.Show(res)
	}
	if isNew {
		query := ""
		if a.path() == pathSearch {
			query = strings.TrimSpace(a.searchQuery())
		}
		a.loader.Search(query)
	}
}

// syncLyrics fetches the lyrics of the song the Lyrics tab or Lyrics view
// shows; hidden, each places its lyrics afresh when it shows again: a
// Scroll built again keeps its offset (TrackScroll).
func (a *app) syncLyrics(c *ui.Context) {
	id := ""
	if a.lyricsShown(c) {
		id = a.currentID()
	}
	if !a.lyricsTabShown(c) {
		a.lyrics.tab.unplace()
	}
	if a.full.shown != fullLyrics {
		a.lyrics.view.unplace()
	}
	a.loader.ShowLyrics(id)
}

// lyricsShown reports whether the Lyrics tab or Lyrics view shows.
func (a *app) lyricsShown(c *ui.Context) bool {
	return a.lyricsTabShown(c) || a.full.shown == fullLyrics
}

// lyricsTabShown reports whether the panel shows the Lyrics tab.
func (a *app) lyricsTabShown(c *ui.Context) bool {
	return a.panelShown(c) && a.panel.tab == tabLyrics
}

// playPlaylist opens a playlist whose songs are not known yet (as from a
// feed), and plays it once fetched.
func (a *app) playPlaylist(id string) {
	if pl, ok := a.cat.Playlist(id); ok && len(pl.Songs) > 0 {
		a.playAll(pl.Songs)
		return
	}
	res := fetchstate.Resource{Kind: fetchstate.Playlist, ID: id}
	switch a.fetches.Get(res).State {
	case fetchstate.Idle, fetchstate.Loading, fetchstate.Failed:
		a.loader.OnLoad(res, func() {
			pl, _ := a.cat.Playlist(id)
			a.playAll(pl.Songs)
		})
	}
	a.router.Push(playlistPath(id))
}

// stopWork runs as the window closes: later results have nowhere to show.
// Pending settings still save, and the account's cache, a second at most.
func (a *app) stopWork() {
	a.loader.Stop()
	if a.art != nil {
		a.art.Close()
	}
	a.disconnect()
	a.session.Wait(time.Second)
	a.look.scan.Stop()
	a.look.saver.Wait()
}
