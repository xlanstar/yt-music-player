package tui

import (
	"image"
	"slices"
	"strings"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
	"yt-music-player/locales"

	"github.com/charmbracelet/x/ansi"
)

// lyricsResume is how long the cursor stays where the user moved it while
// the song plays, before it follows the line sung again.
const lyricsResume = 5 * time.Second

// lyricsState is what the Lyrics tab keeps between renders.
type lyricsState struct {
	// list is over rows; untimed lyrics show no cursor, only its scroll.
	list listState
	// rows are the lines wrapped for key.
	rows []lyricRow
	key  lyricsKey
	// awayAt is when the user last moved the cursor, zero while it
	// follows the line sung.
	awayAt time.Time
}

// lyricsKey is what rows are made of: the lyrics, by their first line,
// and the cells they wrap to.
type lyricsKey struct {
	first  *catalog.LyricLine
	width  int
	method ansi.Method
}

// lyricRow is a row of the lyrics: a line, or a part of one wrapped.
type lyricRow struct {
	text  string
	width int
	// line is the line's index, and first its first row's.
	line, first int
	// isPlayable: the song plays from the line's start.
	isPlayable bool
	isCredit   bool
}

// firstRow is the index of line's first row.
func (l *lyricsState) firstRow(line int) int {
	i, _ := slices.BinarySearchFunc(l.rows, line, func(r lyricRow, line int) int { return r.line - line })
	return i
}

// lyricsShown reports the Lyrics tab in view.
func (m *model) lyricsShown() bool { return m.tab == tabLyrics && !m.isHelp }

// lyricsPage shows the current song's lyrics, or why there are none.
func (m *model) lyricsPage() page {
	id := m.mirror.State().Current
	if id == "" {
		return page{title: locales.TuiNothingPlaying()}
	}
	lyrics := m.cat.Lyrics(id)
	if len(lyrics.Lines) > 0 {
		rows := m.lyricRows(&lyrics)
		return page{list: &m.lyrics.list, n: len(rows), at: func(i int) item {
			if lyrics.IsTimed && (!rows[i].isPlayable || rows[i].first != i) {
				return item{kind: itemHeading}
			}
			return item{kind: itemLyric}
		}}
	}
	switch f := m.fetches.Get(loader.LyricsRes(id)); f.State {
	case fetchstate.Idle, fetchstate.Loading:
		return page{title: locales.Loading()}
	case fetchstate.Failed:
		return page{
			title: locales.LyricsFailed(), detail: m.why(f.Err), hint: keyHint("enter", locales.Retry()),
			retry: m.loader.RetryLyrics,
		}
	}
	return page{title: locales.LyricsUnavailable()}
}

// lyricRows wraps lyrics to the screen, once for each lyrics and width:
// the cursor keeps its line, and starts over with new lyrics.
func (m *model) lyricRows(lyrics *catalog.Lyrics) []lyricRow {
	l, c := &m.lyrics, &m.cells
	key := lyricsKey{first: &lyrics.Lines[0], width: m.width, method: c.method}
	if key == l.key {
		return l.rows
	}
	line := 0
	if key.first == l.key.first {
		line = l.rows[min(l.list.cursor, len(l.rows)-1)].line
	} else {
		l.awayAt = time.Time{}
	}
	n := max(m.width-2*(padX+c.cursor), 1)
	rows := make([]lyricRow, 0, len(lyrics.Lines)+2)
	for i := range lyrics.Lines {
		text := lyrics.Lines[i].Text
		first := len(rows)
		for part := range strings.SplitSeq(c.wrap(text, n), "\n") {
			part = strings.TrimSpace(part)
			rows = append(rows, lyricRow{
				text: part, width: c.width(part), line: i, first: first, isPlayable: lyrics.IsTimed && text != "",
			})
		}
	}
	if lyrics.Source != "" {
		credit, w := c.fitted(lyrics.Source, n)
		blank := lyricRow{line: len(lyrics.Lines), first: len(rows), isCredit: true}
		rows = append(rows, blank, lyricRow{text: credit, width: w, line: blank.line, first: blank.first, isCredit: true})
	}
	l.key, l.rows = key, rows
	l.list = listState{cursor: l.firstRow(line)}
	return rows
}

// placeLyrics scrolls the lyrics to show in rows lines, and returns the
// line sung, -1 for none: the cursor is in the middle, on the line sung
// unless the user moved it away; untimed lyrics scroll with it.
func (m *model) placeLyrics(rows int) (sung int) {
	st, l := m.mirror.State(), &m.lyrics
	lyrics := m.cat.Lyrics(st.Current)
	rows = max(rows, 1)
	last := max(len(l.rows)-rows, 0)
	if !lyrics.IsTimed {
		l.list.cursor = min(l.list.cursor, last)
		l.list.offset = l.list.cursor
		return -1
	}
	sung = lyrics.LineAt(m.position(st))
	if st.Playing && m.now().Sub(l.awayAt) >= lyricsResume {
		l.awayAt = time.Time{}
	}
	if l.awayAt.IsZero() {
		l.list.cursor = l.firstRow(max(sung, 0))
	}
	l.list.offset = min(max(l.list.cursor-(rows-1)/2, 0), last)
	return sung
}

// followLyrics brings the cursor back to the line sung, reporting whether
// it was away.
func (m *model) followLyrics() bool {
	wasAway := !m.lyrics.awayAt.IsZero()
	m.lyrics.awayAt = time.Time{}
	return wasAway
}

// playLyric plays the song from the line of row i.
func (m *model) playLyric(i int) bool {
	rows := m.lyrics.rows
	st := m.mirror.State()
	lines := m.cat.Lyrics(st.Current).Lines
	if i >= len(rows) || !rows[i].isPlayable || rows[i].line >= len(lines) {
		return false
	}
	m.seekTo(st.Current, lines[rows[i].line].Start)
	m.followLyrics()
	return true
}

// untilNextLyric is how long after pos seconds into the song the next
// line starts, in seconds, while the lyrics show; ok is false if none is
// to.
func (m *model) untilNextLyric(pos float64) (seconds float64, ok bool) {
	if !m.lyricsShown() {
		return 0, false
	}
	lyrics := m.cat.Lyrics(m.mirror.State().Current)
	next := lyrics.LineAt(pos) + 1
	if !lyrics.IsTimed || next >= len(lyrics.Lines) {
		return 0, false
	}
	return lyrics.Lines[next].Start - pos, true
}

// drawLyrics draws in g the rows of the lyrics it shows, each centered:
// the line sung marked, those before it dim, the cursor's as a selected
// row while the user has it away.
func (m *model) drawLyrics(g region, sung int) {
	l, c := &m.lyrics, &m.cells
	w, height := g.size()
	selected := -1
	if !l.awayAt.IsZero() {
		selected = l.rows[l.list.cursor].line
	}
	for y := range min(height, len(l.rows)-l.list.offset) {
		i := l.list.offset + y
		r := &l.rows[i]
		if r.isPlayable {
			g.hit(image.Rect(0, y, w, y+1), hit{kind: hitRow, i: r.first, list: &l.list})
		}
		x := max((w-r.width)/2, padX+c.cursor)
		style := paint{}
		switch {
		case r.isPlayable && r.line == selected:
			m.drawSelectedLyric(g, x, y, r, i == r.first)
			continue
		case r.isPlayable && r.line == sung:
			style = styleAccentB
			if i == r.first {
				g.text(x-c.cursor, y, cursorMark, style)
			}
		case r.isCredit || r.line < sung:
			style = styleMuted
		}
		g.putText(x, y, r.text, r.width, style)
	}
}

// drawSelectedLyric draws r, its text from cell x, on row y of g as
// drawRow does a selected row.
func (m *model) drawSelectedLyric(g region, x, y int, r *lyricRow, isMarked bool) {
	w, _ := g.size()
	var b strings.Builder
	writeSpaces(&b, padX)
	if isMarked {
		b.WriteString(cursorMark)
		b.WriteByte(' ')
	} else {
		writeSpaces(&b, m.cells.cursor)
	}
	writeSpaces(&b, x-padX-m.cells.cursor)
	b.WriteString(r.text)
	writeSpaces(&b, w-x-r.width)
	g.putText(0, y, b.String(), max(w, x+r.width), styleSelected)
}
