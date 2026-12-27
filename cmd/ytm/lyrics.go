package main

import (
	"context"
	"io"
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/locales"
)

// lyricsCommand is `ytm lyrics [--json]`: the current song's lyrics.
func (e *env) lyricsCommand(ctx context.Context, args []string) int {
	asJSON := len(args) == 1 && args[0] == "--json"
	if len(args) > 0 && !asJSON {
		return e.usage("lyrics")
	}
	what := locales.LyricsFailed()
	c, code := e.openRunning(ctx, what, e.stderr)
	if code != exitOK {
		return code
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	s, err := c.Status(ctx)
	if err != nil {
		return e.fail(what, err)
	}
	if s.Length == 0 {
		writeLine(e.stderr, locales.CliQueueEmpty())
		return exitFailed
	}
	lyrics, err := c.Lyrics(ctx, s.State.Current)
	if err != nil {
		return e.fail(what, err)
	}
	if asJSON {
		if err := writeJSON(e.stdout, lyricsOf(s.State.Current, &lyrics)); err != nil {
			return e.fail(what, err)
		}
	}
	if len(lyrics.Lines) == 0 {
		writeLine(e.stderr, locales.LyricsUnavailable())
		return exitFailed
	}
	if !asJSON {
		_, _ = io.WriteString(e.stdout, lyricsText(&lyrics))
	}
	return exitOK
}

// The JSON of `ytm lyrics --json` (docs/cli.md#lyrics---json), held by
// testdata/lyrics.json.
type (
	lyricsJSON struct {
		SongID string          `json:"songId"`
		Timed  bool            `json:"timed"`
		Source string          `json:"source"`
		Lines  []lyricLineJSON `json:"lines"`
	}
	lyricLineJSON struct {
		Text  string  `json:"text"`
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	}
)

// lyricsOf returns song songID's lyrics as JSON.
func lyricsOf(songID string, l *catalog.Lyrics) lyricsJSON {
	j := lyricsJSON{SongID: songID, Timed: l.IsTimed, Source: l.Source, Lines: make([]lyricLineJSON, len(l.Lines))}
	for i, line := range l.Lines {
		j.Lines[i] = lyricLineJSON{Text: line.Text, Start: line.Start, End: line.End}
	}
	return j
}

// lyricsText is l's lines, then who wrote them down.
func lyricsText(l *catalog.Lyrics) string {
	var b strings.Builder
	for _, line := range l.Lines {
		b.WriteString(line.Text)
		b.WriteByte('\n')
	}
	if l.Source != "" {
		b.WriteByte('\n')
		b.WriteString(l.Source)
		b.WriteByte('\n')
	}
	return b.String()
}
