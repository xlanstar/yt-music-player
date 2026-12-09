// Package runewidth stands in for github.com/mattn/go-runewidth (MIT,
// Yasuhiro Matsumoto: LICENSE) through go.mod's replace: upstream fills a
// 2.2 MB table on the first rune past U+02FF, a sixth of ytm's footprint.
// It has what the build uses, x/ansi's Condition and RuneWidth, over
// tables gen derives from upstream, rune by rune
// (docs/architecture.md#ytm-and-the-tui).
package runewidth

//go:generate sh -c "cd gen && go run . ../../../go.mod ../table_gen.go"

// Condition is how runes measure: EastAsianWidth makes East Asian
// Ambiguous ones wide. StrictEmojiNeutral must be true, as x/ansi sets it:
// the tables hold only those widths.
type Condition struct {
	EastAsianWidth     bool
	StrictEmojiNeutral bool
}

// RuneWidth returns the cells r takes, 0 for an invalid rune, as
// upstream's does.
func (c *Condition) RuneWidth(r rune) int {
	if uint32(r) > 0x10FFFF {
		return 0
	}
	at := int(widthIndex[r>>blockShift])<<(blockShift-1) | int(r&(1<<blockShift-1))>>1
	v := widthBlocks[at] >> (uint(r&1) * 4)
	if c.EastAsianWidth {
		v >>= 2
	}
	return int(v & 3)
}
