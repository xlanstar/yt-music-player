package tui

// The styles use the terminal's own sixteen colors, so they follow its
// theme, light or dark; Bubble Tea drops what a terminal cannot show.
// Escapes rather than Lip Gloss, whose init detects the terminal for every
// command of ytm (docs/performance.md#ytm-commands).
var (
	styleBold     = sgr("1")
	styleMuted    = sgr("90")
	styleAccent   = sgr("91")
	styleAccentB  = sgr("1;91")
	styleSelected = sgr("7")
	styleWarn     = sgr("1;33")
	styleKey      = sgr("1;36")
	styleHeading  = sgr("1;90")
)

// The icons and the pieces of rules and lines. Their widths come from the
// frame's cells, never assumed one cell: ▶, ♥, ━ and ─ are East Asian
// Ambiguous.
const (
	iconPlaying = "▶"
	iconPaused  = "❙❙"
	iconWaiting = "…"
	iconPlayAll = "▶"
	iconLiked   = "♥"
	// iconCurrent marks the current song's row.
	iconCurrent = "♪"
	iconWarn    = "!"
	// cursorMark is the selected row's cursor, which shows without
	// colors too.
	cursorMark = "▸"
	// ruleThin rules lines off; ruleThick marks the shown tab and the
	// progress made.
	ruleThin  = "─"
	ruleThick = "━"
	// separator goes between the parts of a line: an artist, a year.
	separator = " · "
	// ellipsis ends text cut to fit.
	ellipsis = "…"
)

// paint is a style as the escape sequences around its text. Text painted
// is one line, without styles of its own.
type paint struct{ pre, post string }

// sgr is the paint of attrs, SGR parameters.
func sgr(attrs string) paint {
	return paint{pre: "\x1b[" + attrs + "m", post: "\x1b[m"}
}

// Render returns text in the paint's style.
func (p paint) Render(text string) string {
	if text == "" {
		return ""
	}
	return p.pre + text + p.post
}
