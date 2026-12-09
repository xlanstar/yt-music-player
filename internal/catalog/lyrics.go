package catalog

import "sort"

// Lyrics are a song's words as YouTube Music shows them; none when Lines
// is empty.
type Lyrics struct {
	Lines []LyricLine
	// Source credits who wrote them down, as "Source: LyricFind"; may be
	// empty.
	Source string
	// IsTimed reports that every line has its Start and End.
	IsTimed bool
}

// LyricLine is a line of Lyrics; a blank Text parts verses, "♪" marks
// music without words.
type LyricLine struct {
	Text string
	// Start and End are seconds into the song, as api.State.Position;
	// zero when untimed.
	Start, End float64
}

// LineAt returns the index of the line sung at seconds into the song: the
// last to start by then, even past its End. It is -1 before the first
// line and for untimed lyrics.
func (l *Lyrics) LineAt(seconds float64) int {
	if !l.IsTimed {
		return -1
	}
	return sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].Start > seconds }) - 1
}
