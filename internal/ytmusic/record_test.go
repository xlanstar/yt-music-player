package ytmusic

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"yt-music-player/internal/auth"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/innertube"
)

var update = flag.Bool("update", false, "record testdata from the live API: go test . -run Record -update -v")

// TestRecord is the only test that touches the network, and doubles as
// a live smoke test: it logs what YouTube Music returned. Each subtest
// (-run Record/feeds) records alone and keeps the other fixtures.
func TestRecord(t *testing.T) {
	if !*update {
		t.Skip("records from the live API; run with -update")
	}
	rec := &recorder{next: http.DefaultTransport}
	api := innertube.New()
	api.GL = "US" // Region changes results; pin it so that re-recordings compare.
	api.HTTP = &http.Client{Transport: rec, Timeout: 30 * time.Second}
	c := New(api, nil)

	t.Run("catalog", func(t *testing.T) {
		rec.start("catalog")
		recordCatalog(t, rec, c)
	})
	t.Run("feeds", func(t *testing.T) {
		rec.start("feeds")
		recordFeeds(t, rec, c)
	})
	t.Run("moods", func(t *testing.T) {
		rec.start("moods")
		recordMoods(t, rec, c)
	})
	t.Run("lyrics", func(t *testing.T) {
		rec.start("lyrics")
		recordLyrics(t, rec, c)
	})
	t.Run("artist", func(t *testing.T) {
		rec.start("artist")
		recordArtist(t, rec, c)
	})
	t.Run("suggestions", func(t *testing.T) {
		rec.start("suggestions")
		recordSuggestions(t, rec, c)
	})
	t.Run("languages", func(t *testing.T) {
		rec.start("languages")
		recordLanguages(t, rec, c)
	})
	t.Run("library", recordLibrary)
}

// recordLibrary smoke-tests the signed-in calls live with YTM_COOKIE's
// account. It writes no fixtures, as no trimming reliably removes personal
// data (testdata/signed_in is hand-written). It logs only counts and shapes,
// never names, the user's own IDs or the cookie, and changes nothing (no Like).
func recordLibrary(t *testing.T) {
	cookie := os.Getenv("YTM_COOKIE")
	if cookie == "" {
		t.Skip("set YTM_COOKIE to a signed-in music.youtube.com Cookie header")
	}
	ctx := t.Context()
	counter := &countingTransport{next: http.DefaultTransport}
	api := innertube.New()
	api.HTTP = &http.Client{Transport: counter, Timeout: 30 * time.Second}
	c := New(api, &auth.MemoryStore{})
	acct, err := c.SignIn(ctx, cookie)
	if err != nil {
		t.Fatal(err) // Errors never hold the cookie.
	}
	t.Logf("account: name %v, handle %v, photo %v", acct.Name != "", acct.Handle != "", acct.Photo != "")

	// What the library pages look like, for whoever updates the fixtures.
	for _, id := range []string{libraryPlaylists, libraryAlbums, libraryArtists, librarySongs} {
		var data []byte
		err := c.api.Call(ctx, "browse", map[string]any{"browseId": id}, func(r io.Reader) (err error) {
			data, err = io.ReadAll(r)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		resp, err := decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		var raw any
		_ = json.Unmarshal(data, &raw)
		first, _ := nav(raw, "contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer",
			"content", "sectionListRenderer", "contents", 0).(map[string]any)
		var renderer string
		for k := range first {
			renderer = k
		}
		page := libraryContents(resp)
		rows := page.rows()
		paging := "none"
		switch {
		case page.next() != "":
			paging = "nextContinuationData"
		case continuation(rows) != "":
			paging = "continuationItemRenderer"
		}
		var kinds []string
		for _, row := range rows[:min(3, len(rows))] {
			switch {
			case row.ListItem != nil:
				kinds = append(kinds, "musicResponsiveListItemRenderer")
			case row.Card != nil:
				kinds = append(kinds, "musicTwoRowItemRenderer")
			case row.Continuation != nil:
				kinds = append(kinds, "continuationItemRenderer")
			default:
				kinds = append(kinds, "other")
			}
		}
		t.Logf("%s: first section %s, %d rows on page 1 (%v…), paging %s", id, renderer, len(rows), kinds, paging)
		if id == libraryPlaylists {
			var auto []string
			for _, row := range rows {
				it, ok := parseItem(row)
				pid := it.Playlist.ID
				if !ok || strings.HasPrefix(pid, "PL") || strings.HasPrefix(pid, "OLAK") {
					continue
				}
				if len(pid) > 4 {
					pid = pid[:4] + "…"
				}
				auto = append(auto, pid)
			}
			t.Logf("  playlists not made by users (PL…) or albums (OLAK…): %v", auto)
		}
	}

	counter.n.Store(0)
	lib, err := c.Library(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("library: %d playlists, %d albums, %d artists, %d songs in %d requests",
		len(lib.Playlists), len(lib.Albums), len(lib.Artists), len(lib.Songs), counter.n.Load())
	// Whether the cards' menus still tell the account's own playlists
	// (ownMenu), and their pages agree (playlistPage).
	var editable, pagesAgree int
	for _, pl := range lib.Playlists {
		if !pl.Editable {
			continue
		}
		editable++
		if page, _, err := c.Playlist(ctx, pl.ID); err == nil && page.Editable && len(page.EntryIDs) == len(page.Songs) {
			pagesAgree++
		}
	}
	t.Logf("  editable playlists: %d, whose pages say so with every entry: %d", editable, pagesAgree)
	for i, s := range lib.Songs {
		if s.ID == "" || s.Title == "" || s.Seconds == 0 {
			t.Errorf("song %d lacks fields: ID %v, title %v, seconds %v", i, s.ID != "", s.Title != "", s.Seconds != 0)
		}
	}
	for i, a := range lib.Artists {
		if a.ID == "" || a.Name == "" {
			t.Errorf("artist %d lacks fields", i)
		}
	}
	for i, al := range lib.Albums {
		if al.ID == "" || al.Title == "" || al.Artist == "" {
			t.Errorf("album %d lacks fields: title %v, artist %v", i, al.Title != "", al.Artist != "")
		}
	}

	pl, songs, err := c.Playlist(ctx, catalog.LikedID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("liked music: name %q, owner set %v, %d songs", pl.Name, pl.Owner != "", len(songs))
	// How much the songs ytmd keeps repeat (account.shareStrings), and
	// overlap the library's.
	distinct := func(field func(catalog.Song) string) int {
		seen := map[string]bool{}
		for _, s := range songs {
			seen[field(s)] = true
		}
		return len(seen)
	}
	inLibrary := map[string]bool{}
	for _, s := range lib.Songs {
		inLibrary[s.ID] = true
	}
	both := 0
	for _, s := range songs {
		if inLibrary[s.ID] {
			both++
		}
	}
	t.Logf("  distinct: %d artists, %d albums, %d covers; %d of them among the library's %d songs",
		distinct(func(s catalog.Song) string { return s.Artist }), distinct(func(s catalog.Song) string { return s.AlbumID }),
		distinct(func(s catalog.Song) string { return string(s.Art) }), both, len(lib.Songs))
	home, err := c.Home(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("home signed in: %d shelves", len(home.Shelves))
}

// countingTransport counts requests and keeps nothing of them.
type countingTransport struct {
	next http.RoundTripper
	n    atomic.Int32
}

func (c *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return c.next.RoundTrip(req)
}

func recordCatalog(t *testing.T, rec *recorder, c *Client) {
	ctx := t.Context()
	res, err := c.Search(ctx, searchQuery)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("search %q: %d songs, %d albums", searchQuery, len(res.Songs), len(res.Albums))
	for _, s := range res.Songs[:min(3, len(res.Songs))] {
		t.Logf("  song %+v", s)
	}
	for _, al := range res.Albums[:min(3, len(res.Albums))] {
		t.Logf("  album %+v", al)
	}
	al, tracks, err := c.Album(ctx, albumID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("album %+v: %d tracks, first %+v", al, len(tracks), tracks[0])
	pl, songs, err := c.Playlist(ctx, playlistID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("playlist %q by %q: %d songs, last %+v", pl.Name, pl.Owner, len(songs), songs[len(songs)-1])
	if _, _, err := c.Playlist(ctx, missingPlaylistID); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("missing playlist: err = %v, want ErrNotFound", err)
	}

	rec.write(t)

	// Trimming must keep everything the parsers read.
	fc := fixtureClient(t)
	res2, err := fc.Search(ctx, searchQuery)
	if err != nil || !reflect.DeepEqual(res, res2) {
		t.Errorf("search from fixtures differs (err %v)", err)
	}
	al2, tracks2, err := fc.Album(ctx, albumID)
	if err != nil || al2 != al || !slices.Equal(tracks, tracks2) {
		t.Errorf("album from fixtures differs (err %v)", err)
	}
	pl2, songs2, err := fc.Playlist(ctx, playlistID)
	if err != nil || !reflect.DeepEqual(pl, pl2) || !slices.Equal(songs, songs2) {
		t.Errorf("playlist from fixtures differs (err %v)", err)
	}
}

// recordArtist records the artist page and the artist search, which the
// catalog's Search reads too.
func recordArtist(t *testing.T, rec *recorder, c *Client) {
	ctx := t.Context()
	resp, err := c.search(ctx, searchQuery, paramsArtists)
	if err != nil {
		t.Fatal(err)
	}
	artists := parseRows(searchRows(resp), parseArtist)
	t.Logf("search %q: %d artists, first %+v", searchQuery, len(artists), artists[0])
	page, err := c.Artist(ctx, artistID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("artist %+v, %q subscribers: %d songs, %d albums, %d singles, %d related",
		page.Artist, page.Subscribers, len(page.Songs), len(page.Albums), len(page.Singles), len(page.Related))
	if len(page.Songs) > 0 {
		t.Logf("  first song %+v", page.Songs[0])
	}

	rec.write(t)

	fc := fixtureClient(t)
	page2, err := fc.Artist(ctx, artistID)
	if err != nil || !reflect.DeepEqual(page, page2) {
		t.Errorf("artist from fixtures differs (err %v)", err)
	}
	resp2, err := fc.search(ctx, searchQuery, paramsArtists)
	if err != nil || !slices.Equal(artists, parseRows(searchRows(resp2), parseArtist)) {
		t.Errorf("artist search from fixtures differs (err %v)", err)
	}
}

func recordSuggestions(t *testing.T, rec *recorder, c *Client) {
	got, err := c.SearchSuggestions(t.Context(), typedText)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%q: %q", typedText, got)
	rec.write(t)
	if fixed, err := fixtureClient(t).SearchSuggestions(t.Context(), typedText); err != nil || !slices.Equal(got, fixed) {
		t.Errorf("suggestions from fixtures differ (err %v)", err)
	}
}

func recordFeeds(t *testing.T, rec *recorder, c *Client) {
	ctx := t.Context()
	home, err := c.Home(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("home: %d shelves", len(home.Shelves))
	for _, s := range home.Shelves {
		kinds := map[catalog.ItemKind]int{}
		for _, item := range s.Items {
			kinds[item.Kind]++
		}
		t.Logf("  %q (strapline %q): %d items, by kind (song album playlist artist) %v; first %+v",
			s.Title, s.Strapline, len(s.Items), kinds, s.Items[0])
	}
	ex, err := c.Explore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("explore: %d new releases, %d trending, %d moods", len(ex.NewReleases), len(ex.Trending), len(ex.Moods))
	for _, al := range ex.NewReleases[:min(3, len(ex.NewReleases))] {
		t.Logf("  new %+v", al)
	}
	for i, s := range ex.Trending[:min(3, len(ex.Trending))] {
		t.Logf("  #%d %+v", i+1, s)
	}
	for _, m := range ex.Moods[:min(5, len(ex.Moods))] {
		t.Logf("  mood %+v", m)
	}
	// Explore reaches the charts only when it lacks a chart; record them
	// anyway, so the fallback is tested.
	chart, err := c.chart(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("charts fallback: %d songs, first %+v", len(chart), chart[0])

	rec.write(t)

	fc := fixtureClient(t)
	home2, err := fc.Home(ctx)
	if err != nil || !reflect.DeepEqual(home, home2) {
		t.Errorf("home from fixtures differs (err %v)", err)
	}
	ex2, err := fc.Explore(ctx)
	if err != nil || !reflect.DeepEqual(ex, ex2) {
		t.Errorf("explore from fixtures differs (err %v)", err)
	}
	chart2, err := fc.chart(ctx)
	if err != nil || !slices.Equal(chart, chart2) {
		t.Errorf("charts from fixtures differ (err %v)", err)
	}
}

// recordMoods records a mood of each page, the first the fixtures of the
// home feed and Explore list, so that these stay as they are.
func recordMoods(t *testing.T, rec *recorder, c *Client) {
	ctx := t.Context()
	got := map[catalog.MoodPage][]catalog.Shelf{}
	ids := fixtureMoods(t)
	for _, page := range []catalog.MoodPage{catalog.MoodHome, catalog.MoodExplore} {
		shelves, err := c.Mood(ctx, page, ids[page].ID)
		if err != nil {
			t.Fatal(err)
		}
		got[page] = shelves
		t.Logf("mood %+v: %d shelves", ids[page], len(shelves))
		for _, s := range shelves {
			t.Logf("  %q (strapline %q): %d items, first %+v", s.Title, s.Strapline, len(s.Items), s.Items[0])
		}
	}
	rec.write(t)
	fc := fixtureClient(t)
	for page, want := range got {
		for i := range want {
			want[i].Items = want[i].Items[:min(len(want[i].Items), fixtureCards)]
		}
		if shelves, err := fc.Mood(ctx, page, ids[page].ID); err != nil || !reflect.DeepEqual(shelves, want) {
			t.Errorf("mood %q from fixtures differs (err %v)", ids[page].Name, err)
		}
	}
}

// recordLanguages records an artist's page and a search in each language,
// outside the index, whose requests don't tell the language.
func recordLanguages(t *testing.T, rec *recorder, c *Client) {
	for lang, hl := range hostLanguages {
		rec.start("languages")
		ctx := catalog.WithLanguage(t.Context(), lang)
		if _, err := c.Search(ctx, searchQuery); err != nil {
			t.Fatal(err)
		}
		page, err := c.Artist(ctx, artistID)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %+v: %d songs, %d albums, %d singles, %d related",
			lang, page.Artist, len(page.Songs), len(page.Albums), len(page.Singles), len(page.Related))
		if err := os.MkdirAll(filepath.Join("testdata", languagesDir, hl), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, r := range rec.log {
			writeFixture(t, filepath.Join(languagesDir, hl, r.File), r.response, trimLanguage)
		}
	}
}

func recordLyrics(t *testing.T, rec *recorder, c *Client) {
	ctx := t.Context()
	got := map[string]catalog.Lyrics{}
	for id, name := range lyricsFixtures {
		lyrics, err := c.Lyrics(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		got[id] = lyrics
		t.Logf("%s lyrics: %d lines, timed %v, %q", name, len(lyrics.Lines), lyrics.IsTimed, lyrics.Source)
		if len(lyrics.Lines) > 1 {
			t.Logf("  second line %+v", lyrics.Lines[1])
		}
	}
	rec.write(t)

	// The web client's page, which the parser falls back to.
	var browseID string
	for _, l := range rec.log {
		if l.File == "lyrics_static.json" {
			browseID, _ = l.Body["browseId"].(string)
		}
	}
	web := innertube.New()
	web.GL = "US"
	err := web.Call(ctx, "browse", map[string]any{"browseId": browseID}, func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		writeFixture(t, lyricsDescriptionFile, data, trimLyrics)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	fc := fixtureClient(t)
	for id, want := range got {
		want.Lines = want.Lines[:min(len(want.Lines), fixtureLyricLines)]
		if lyrics, err := fc.Lyrics(ctx, id); err != nil || !reflect.DeepEqual(lyrics, want) {
			t.Errorf("%s lyrics from fixtures differ (err %v)", lyricsFixtures[id], err)
		}
	}
}

type recorder struct {
	next http.RoundTripper
	mu   sync.Mutex
	// phase names the subtest recording, which tells apart requests that
	// look alike, like the continuations of a playlist and of home.
	phase         string
	continuations int
	// song is the lyrics' song whose next page came last.
	song string
	log  []recorded
}

func (r *recorder) start(phase string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.phase, r.continuations, r.log = phase, 0, nil
}

type recorded struct {
	exchange
	response []byte
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	reqBody, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(reqBody))
	resp, err := r.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	respBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(respBody))

	var body map[string]any
	if err := json.Unmarshal(reqBody, &body); err != nil {
		return nil, err
	}
	delete(body, "context")
	endpoint := strings.TrimPrefix(req.URL.Path, "/youtubei/v1/")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.log = append(r.log, recorded{exchange{endpoint, body, r.fixtureName(body)}, respBody})
	return resp, nil
}

func (r *recorder) fixtureName(body map[string]any) string {
	id, _ := body["browseId"].(string)
	switch {
	case body["input"] != nil:
		return "search_suggestions.json"
	case body["videoId"] != nil:
		r.song, _ = body["videoId"].(string)
		return "lyrics_next_" + lyricsFixtures[r.song] + ".json"
	case strings.HasPrefix(id, "MPLY"):
		return "lyrics_" + lyricsFixtures[r.song] + ".json"
	case body["params"] == paramsSongs:
		return "search_songs.json"
	case body["params"] == paramsAlbums:
		return "search_albums.json"
	case body["params"] == paramsArtists:
		return "search_artists.json"
	case body["continuation"] != nil && r.phase == "moods":
		r.continuations++
		return fmt.Sprintf("mood_home_continuation_%d.json", r.continuations)
	case id == "FEmusic_moods_and_genres_category":
		return "mood.json"
	case id == "FEmusic_home" && body["params"] != nil:
		return "mood_home.json"
	case body["continuation"] != nil && r.phase == "feeds":
		r.continuations++
		return fmt.Sprintf("home_continuation_%d.json", r.continuations)
	case body["continuation"] != nil:
		return "playlist_continuation.json"
	case id == "FEmusic_home":
		return "home.json"
	case id == "FEmusic_explore":
		return "explore.json"
	case id == "FEmusic_moods_and_genres":
		return "moods_and_genres.json"
	case id == "FEmusic_charts":
		return "charts.json"
	case id == "VL"+missingPlaylistID:
		return "not_found.json"
	case strings.HasPrefix(id, "MPRE"):
		return "album.json"
	case strings.HasPrefix(id, "UC"):
		return "artist.json"
	case r.phase == "feeds":
		return "chart_playlist.json"
	default:
		return "playlist.json"
	}
}

// write saves the phase's responses minified and trimmed, to stay far
// below the pre-commit hook's 1 MB limit, and indexes them, replacing
// older recordings.
func (r *recorder) write(t *testing.T) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	byFile := map[string]exchange{}
	if data, err := os.ReadFile(filepath.Join("testdata", indexFile)); err == nil {
		var old []exchange
		if err := json.Unmarshal(data, &old); err != nil {
			t.Fatal(err)
		}
		for _, ex := range old {
			byFile[ex.File] = ex
		}
	}
	trimmer := trimPage
	switch r.phase {
	case "lyrics":
		trimmer = trimLyrics
	case "artist":
		trimmer = trimArtist
	case "moods":
		trimmer = trimMood
	}
	for _, rec := range r.log {
		writeFixture(t, rec.File, rec.response, trimmer)
		byFile[rec.File] = rec.exchange
	}
	index := slices.Collect(maps.Values(byFile))
	slices.SortFunc(index, func(a, b exchange) int { return cmp.Compare(a.File, b.File) })
	data, err := json.Marshal(index, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("testdata", indexFile), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeFixture saves a response minified and trimmed.
func writeFixture(t *testing.T, file string, response []byte, trim func(any) any) {
	t.Helper()
	var v any
	if err := json.Unmarshal(response, &v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	// Sorted keys, so that re-recording the same response changes nothing.
	data, err := json.Marshal(trim(v), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 512<<10 {
		t.Errorf("%s is %d KB; trim more", file, len(data)>>10)
	}
	if err := os.WriteFile(filepath.Join("testdata", file), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// dropped are keys no parser reads; tracking, accessibility, menus,
// buttons and descriptions make up most of a page. responseContext stays:
// home continuations need its visitorData.
var dropped = map[string]bool{
	"trackingParams": true, "clickTrackingParams": true, "loggingContext": true,
	"serviceTrackingParams": true, "responseId": true, "maxAgeSeconds": true, "maxAgeStoreSeconds": true,
	"frameworkUpdates": true, "microformat": true, "background": true, "accessibility": true,
	"accessibilityData": true, "accessibilityPlayData": true, "accessibilityPauseData": true,
	"menu": true, "buttons": true, "description": true, "multiSelectCheckbox": true, "playerParams": true,
	"shelfDivider": true, "displayPriority": true, "badges": true,
	"subtitleBadges": true, "contentsMultiSelectable": true, "itemHeight": true, "flexColumnDisplayStyle": true,
	"thumbnailCrop": true, "thumbnailScale": true, "playIcon": true, "pauseIcon": true, "playingIcon": true,
	"iconColor": true, "backgroundColor": true, "activeBackgroundColor": true, "loadingIndicatorColor": true,
	"iconLoadingColor": true, "activeScaleFactor": true, "buttonSize": true, "rippleTarget": true,
	"contentPosition": true, "displayStyle": true, "rendererContext": true,
}

// lyricsDropped keeps description, the web client's lyrics, and drops
// responseContext, whose visitorData no parser of lyrics needs, and the
// mobile client's experiments (context) and logging IDs (properties).
var lyricsDropped = func() map[string]bool {
	drop := maps.Clone(dropped)
	delete(drop, "description")
	for _, k := range []string{"responseContext", "context", "properties", "loggingDirectives"} {
		drop[k] = true
	}
	return drop
}()

// fixtureLyricLines is how many lines of a song the fixtures keep: enough
// to parse, a blank one too, and too few to publish its lyrics.
const fixtureLyricLines = 6

func trimPage(v any) any { return trim(v, dropped) }

// artistSections are the sections of an artist page the fixture keeps:
// the parsed ones, and two of Videos, which the parser skips.
var artistSections = map[string]bool{
	"Top songs": true, "Albums": true, "Singles & EPs": true, "Fans might also like": true, skippedTitle: true,
}

const skippedTitle = "Videos"

// trimArtist trims a page, and an artist page to artistSections; other
// pages, as the artist search, pass whole.
func trimArtist(v any) any {
	v = trimPage(v)
	path := []any{"contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer"}
	list, _ := nav(v, path...).(map[string]any)
	sections, _ := list["contents"].([]any)
	var kept []any
	for _, sec := range sections {
		title := ""
		for _, key := range [][]any{
			{"musicShelfRenderer", "title", "runs", 0, "text"},
			{"musicCarouselShelfRenderer", "header", "musicCarouselShelfBasicHeaderRenderer", "title", "runs", 0, "text"},
		} {
			if s, ok := nav(sec, key...).(string); ok {
				title = s
			}
		}
		if !artistSections[title] {
			continue
		}
		if title == skippedTitle {
			carousel, _ := nav(sec, "musicCarouselShelfRenderer").(map[string]any)
			cards, _ := carousel["contents"].([]any)
			carousel["contents"] = cards[:min(len(cards), 2)]
		}
		kept = append(kept, sec)
	}
	if list != nil {
		list["contents"] = kept
	}
	return v
}

// fixtureCards is how many cards of a shelf a mood's fixtures keep: its
// shelves hold up to some 50.
const fixtureCards = 12

func trimMood(v any) any {
	v = trimPage(v)
	for _, sec := range sectionsOf(v) {
		if carousel, ok := nav(sec, "musicCarouselShelfRenderer").(map[string]any); ok {
			cards, _ := carousel["contents"].([]any)
			carousel["contents"] = cards[:min(len(cards), fixtureCards)]
		}
	}
	return v
}

// fixtureRows is how many rows of a shelf a language's fixtures keep.
const fixtureRows = 8

func trimLanguage(v any) any {
	v = trimPage(v)
	shortenShelves(v)
	return v
}

func shortenShelves(v any) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			shelf, isShelf := child.(map[string]any)
			if rows, ok := shelf["contents"].([]any); ok && isShelf &&
				(k == "musicShelfRenderer" || k == "musicCarouselShelfRenderer") {
				shelf["contents"] = rows[:min(len(rows), fixtureRows)]
			}
			shortenShelves(child)
		}
	case []any:
		for _, child := range v {
			shortenShelves(child)
		}
	}
}

// sectionsOf are the sections of a page of one column.
func sectionsOf(v any) []any {
	path := []any{"contents", "singleColumnBrowseResultsRenderer", "tabs", 0, "tabRenderer", "content", "sectionListRenderer", "contents"}
	sections, _ := nav(v, path...).([]any)
	return sections
}

func trimLyrics(v any) any {
	v = trim(v, lyricsDropped)
	shortenLyrics(v)
	return v
}

func shortenLyrics(v any) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			switch k {
			case "timedLyricsData":
				if lines, ok := child.([]any); ok {
					v[k] = lines[:min(len(lines), fixtureLyricLines)]
				}
			case "description":
				runs, _ := nav(child, "runs").([]any)
				for _, r := range runs {
					if run, ok := r.(map[string]any); ok {
						text, _ := run["text"].(string)
						lines := strings.Split(text, "\n")
						run["text"] = strings.Join(lines[:min(len(lines), fixtureLyricLines)], "\n")
					}
				}
			default:
				shortenLyrics(child)
			}
		}
	case []any:
		for _, child := range v {
			shortenLyrics(child)
		}
	}
}

func trim(v any, drop map[string]bool) any {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			if drop[k] {
				delete(v, k)
				continue
			}
			v[k] = trim(child, drop)
		}
	case []any:
		for i, child := range v {
			v[i] = trim(child, drop)
		}
	}
	return v
}
