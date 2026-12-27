package main

import (
	"context"
	"io"
	"strconv"
	"strings"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/duration"
	"yt-music-player/locales"
)

// searchCommand is `ytm search <words...> [--json]`.
func (e *env) searchCommand(ctx context.Context, args []string) int {
	query, asJSON, ok := parseQuery(args)
	if !ok {
		return e.usage("search")
	}
	what := locales.SearchFailed(query)
	c, ok := e.open(ctx, what)
	if !ok {
		return exitFailed
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	found, err := c.Search(ctx, query)
	if err != nil {
		return e.fail(what, err)
	}
	if asJSON {
		if err := writeJSON(e.stdout, searchOf(&found)); err != nil {
			return e.fail(what, err)
		}
	}
	if found.IsEmpty() {
		writeLine(e.stderr, locales.SearchNone(query))
		return exitFailed
	}
	if !asJSON {
		_, _ = io.WriteString(e.stdout, searchText(&found))
	}
	return exitOK
}

// playCommand is `ytm play [words...]`: it resumes, or plays the first
// song found.
func (e *env) playCommand(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return e.call(ctx, api.Call{Method: api.MethodResume})
	}
	query, asJSON, ok := parseQuery(args)
	if !ok || asJSON {
		return e.usage("play")
	}
	what := locales.SearchFailed(query)
	c, ok := e.open(ctx, what)
	if !ok {
		return exitFailed
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	found, err := c.Search(ctx, query)
	if err != nil {
		return e.fail(what, err)
	}
	if len(found.Songs) == 0 {
		writeLine(e.stderr, locales.CliNoSong(query))
		return exitFailed
	}
	song := &found.Songs[0]
	play := &api.IDsArgs{IDs: []string{song.ID}, Songs: found.Songs[:1]}
	if code := e.callOn(ctx, c, api.Call{Method: api.MethodPlay, IDs: play}); code != exitOK {
		return code
	}
	writeLine(e.stdout, locales.NowPlayingSong(songName(song)))
	return exitOK
}

// parseQuery joins the words of args. One starting with "-" is an option,
// but for "-" alone, as in "Artist - Title", and those after "--"; ok is
// false for an option other than --json, or without words.
func parseQuery(args []string) (query string, asJSON, ok bool) {
	words := make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		switch {
		case arg == "--json":
			asJSON = true
		case len(arg) > 1 && arg[0] == '-':
			return "", false, false
		default:
			words = append(words, arg)
		}
	}
	query = strings.TrimSpace(strings.Join(words, " "))
	return query, asJSON, query != ""
}

// The JSON of `ytm search --json` (docs/cli.md#search---json), held by
// testdata/search.json.
type (
	searchJSON struct {
		Songs   []foundSongJSON   `json:"songs"`
		Albums  []foundAlbumJSON  `json:"albums"`
		Artists []foundArtistJSON `json:"artists"`
	}
	foundSongJSON struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Artist  string `json:"artist"`
		Album   string `json:"album"`
		Seconds int    `json:"seconds"`
	}
	foundAlbumJSON struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Artist string `json:"artist"`
		Year   int    `json:"year"`
	}
	foundArtistJSON struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
)

// searchOf returns r as JSON.
func searchOf(r *catalog.Results) searchJSON {
	j := searchJSON{
		Songs:   make([]foundSongJSON, len(r.Songs)),
		Albums:  make([]foundAlbumJSON, len(r.Albums)),
		Artists: make([]foundArtistJSON, len(r.Artists)),
	}
	for i := range r.Songs {
		s := &r.Songs[i]
		j.Songs[i] = foundSongJSON{ID: s.ID, Title: s.Title, Artist: s.Artist, Album: s.Album, Seconds: s.Seconds}
	}
	for i := range r.Albums {
		a := &r.Albums[i]
		j.Albums[i] = foundAlbumJSON{ID: a.ID, Title: a.Title, Artist: a.Artist, Year: a.Year}
	}
	for i, a := range r.Artists {
		j.Artists[i] = foundArtistJSON{ID: a.ID, Name: a.Name}
	}
	return j
}

// searchText says r a line each, under headings.
func searchText(r *catalog.Results) string {
	var b strings.Builder
	heading := func(s string) {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(s)
		b.WriteByte('\n')
	}
	if len(r.Songs) > 0 {
		heading(locales.Songs())
	}
	for i := range r.Songs {
		s := &r.Songs[i]
		length := ""
		if s.Seconds > 0 {
			length = duration.Clock(float64(s.Seconds))
		}
		writeFound(&b, s.Title, s.Artist, length)
	}
	if len(r.Albums) > 0 {
		heading(locales.Albums())
	}
	for i := range r.Albums {
		a := &r.Albums[i]
		year := ""
		if a.Year > 0 {
			year = strconv.Itoa(a.Year)
		}
		writeFound(&b, a.Title, a.Artist, year)
	}
	if len(r.Artists) > 0 {
		heading(locales.Artists())
	}
	for _, a := range r.Artists {
		writeFound(&b, a.Name)
	}
	return b.String()
}

// writeFound writes a line of name and the details known.
func writeFound(b *strings.Builder, name string, details ...string) {
	b.WriteString("  ")
	b.WriteString(name)
	for _, d := range details {
		if d != "" {
			b.WriteString(" · ")
			b.WriteString(d)
		}
	}
	b.WriteByte('\n')
}
