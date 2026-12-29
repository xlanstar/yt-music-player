package theme

import "github.com/egoist/mygo/ui"

// palette is a published color scheme, laid out on the player's tokens.
// Its colors are used as published, where Derive would darken the
// surfaces; docs/theme.md#presets says from where.
type palette struct {
	base, panel, raised, hover, pressed ui.Color
	text, muted, faint                  ui.Color
	accent, green, red, cyan, yellow    ui.Color
}

// theme fills in what palettes do not name with Default's.
func (p *palette) theme() Theme {
	t := Default()
	c := &t.Color
	c.Base, c.Panel, c.Raised, c.Hover, c.Pressed = p.base, p.panel, p.raised, p.hover, p.pressed
	c.Text, c.Muted = p.text, p.muted
	c.Inverse, c.InverseText = p.raised, p.text
	t.setAccent(p.accent, p.base)
	c.Rise, c.Releases, c.Moods = p.green, p.cyan, p.yellow
	// Some palettes' quietest text and reds, which errors are written in,
	// are too dark to read on the raised surface.
	c.Faint, _ = lighten(p.faint, legible, p.base, p.panel, p.raised)
	c.Error, _ = lighten(p.red, legible, p.base, p.panel, p.raised)
	c.Fall = c.Error
	c.CoverFrom, c.CoverTo, c.CoverInk = p.pressed, p.raised, p.muted
	t.Contrast.Muted, t.Contrast.Faint = p.text, p.muted
	return t.SRGB()
}

func catppuccinFrappe() Theme {
	return (&palette{
		base:    ui.Hex("#292C3C"), // Mantle
		panel:   ui.Hex("#303446"), // Base
		raised:  ui.Hex("#414559"), // Surface 0
		hover:   ui.Hex("#51576D"), // Surface 1
		pressed: ui.Hex("#626880"), // Surface 2
		text:    ui.Hex("#C6D0F5"),
		muted:   ui.Hex("#B5BFE2"), // Subtext 1
		faint:   ui.Hex("#A5ADCE"), // Subtext 0
		accent:  ui.Hex("#CA9EE6"), // Mauve
		green:   ui.Hex("#A6D189"),
		red:     ui.Hex("#E78284"),
		cyan:    ui.Hex("#85C1DC"), // Sapphire
		yellow:  ui.Hex("#E5C890"),
	}).theme()
}

func catppuccinMacchiato() Theme {
	return (&palette{
		base:    ui.Hex("#1E2030"), // Mantle
		panel:   ui.Hex("#24273A"), // Base
		raised:  ui.Hex("#363A4F"), // Surface 0
		hover:   ui.Hex("#494D64"), // Surface 1
		pressed: ui.Hex("#5B6078"), // Surface 2
		text:    ui.Hex("#CAD3F5"),
		muted:   ui.Hex("#B8C0E0"), // Subtext 1
		faint:   ui.Hex("#A5ADCB"), // Subtext 0
		accent:  ui.Hex("#C6A0F6"), // Mauve
		green:   ui.Hex("#A6DA95"),
		red:     ui.Hex("#ED8796"),
		cyan:    ui.Hex("#7DC4E4"), // Sapphire
		yellow:  ui.Hex("#EED49F"),
	}).theme()
}

func catppuccinMocha() Theme {
	return (&palette{
		base:    ui.Hex("#181825"), // Mantle
		panel:   ui.Hex("#1E1E2E"), // Base
		raised:  ui.Hex("#313244"), // Surface 0
		hover:   ui.Hex("#45475A"), // Surface 1
		pressed: ui.Hex("#585B70"), // Surface 2
		text:    ui.Hex("#CDD6F4"),
		muted:   ui.Hex("#BAC2DE"), // Subtext 1
		faint:   ui.Hex("#A6ADC8"), // Subtext 0
		accent:  ui.Hex("#CBA6F7"), // Mauve
		green:   ui.Hex("#A6E3A1"),
		red:     ui.Hex("#F38BA8"),
		cyan:    ui.Hex("#74C7EC"), // Sapphire
		yellow:  ui.Hex("#F9E2AF"),
	}).theme()
}

// oneDark is Atom's, whose sources give HSL and lighten or darken it.
func oneDark() Theme {
	return (&palette{
		base:    ui.Hex("#21252B"), // level-3-color
		panel:   ui.Hex("#282C34"), // syntax-bg
		raised:  ui.Hex("#2F333D"), // level-3-color-hover
		hover:   ui.Hex("#353B45"), // level-1-color
		pressed: ui.Hex("#3E4451"), // syntax-selection-color
		text:    ui.Hex("#D7DAE0"), // text-color-highlight
		muted:   ui.Hex("#ABB2BF"), // mono-1
		faint:   ui.Hex("#9DA5B4"), // ui-fg
		accent:  ui.Hex("#61AFEF"), // hue-2
		green:   ui.Hex("#98C379"), // hue-4
		red:     ui.Hex("#E06C75"), // hue-5
		cyan:    ui.Hex("#56B6C2"), // hue-1
		yellow:  ui.Hex("#E5C07B"), // hue-6-2
	}).theme()
}

// dracula mixes the shades between Foreground and Comment, which is too
// dark for text that must be read.
func dracula() Theme {
	foreground, comment, selection := ui.Hex("#F8F8F2"), ui.Hex("#6272A4"), ui.Hex("#44475A")
	return (&palette{
		base:    ui.Hex("#21222C"), // Background Dark
		panel:   ui.Hex("#282A36"), // Background
		raised:  ui.Hex("#343746"), // Background Light
		hover:   selection,
		pressed: selection.Mix(comment, 0.35),
		text:    foreground,
		muted:   comment.Mix(foreground, 0.6),
		faint:   comment.Mix(foreground, 0.4),
		accent:  ui.Hex("#BD93F9"), // Purple
		green:   ui.Hex("#50FA7B"),
		red:     ui.Hex("#FF5555"),
		cyan:    ui.Hex("#8BE9FD"),
		yellow:  ui.Hex("#F1FA8C"),
	}).theme()
}

// nord darkens nord0, its darkest, for the window behind the panels.
func nord() Theme {
	nord0, nord3, nord4 := ui.Hex("#2E3440"), ui.Hex("#4C566A"), ui.Hex("#D8DEE9")
	return (&palette{
		base:    nord0.Mix(black, 0.15),
		panel:   nord0,
		raised:  ui.Hex("#3B4252"), // nord1
		hover:   ui.Hex("#434C5E"), // nord2
		pressed: nord3,
		text:    ui.Hex("#ECEFF4"), // nord6
		muted:   nord4,
		faint:   nord4.Mix(nord3, 0.2),
		accent:  ui.Hex("#88C0D0"), // nord8
		green:   ui.Hex("#A3BE8C"), // nord14
		red:     ui.Hex("#BF616A"), // nord11
		cyan:    ui.Hex("#81A1C1"), // nord9
		yellow:  ui.Hex("#EBCB8B"), // nord13
	}).theme()
}

func gruvboxDark() Theme {
	return (&palette{
		base:    ui.Hex("#1D2021"), // dark0_hard
		panel:   ui.Hex("#282828"), // dark0
		raised:  ui.Hex("#3C3836"), // dark1
		hover:   ui.Hex("#504945"), // dark2
		pressed: ui.Hex("#665C54"), // dark3
		text:    ui.Hex("#EBDBB2"), // light1
		muted:   ui.Hex("#D5C4A1"), // light2
		faint:   ui.Hex("#BDAE93"), // light3
		accent:  ui.Hex("#FE8019"), // bright_orange
		green:   ui.Hex("#B8BB26"), // bright_green
		red:     ui.Hex("#FB4934"), // bright_red
		cyan:    ui.Hex("#83A598"), // bright_blue
		yellow:  ui.Hex("#FABD2F"), // bright_yellow
	}).theme()
}

func tokyoNight() Theme {
	return (&palette{
		base:    ui.Hex("#16161E"), // bg_dark
		panel:   ui.Hex("#1A1B26"), // bg
		raised:  ui.Hex("#292E42"), // bg_highlight
		hover:   ui.Hex("#3B4261"), // fg_gutter
		pressed: ui.Hex("#414868"), // terminal_black
		text:    ui.Hex("#C0CAF5"), // fg
		muted:   ui.Hex("#A9B1D6"), // fg_dark
		faint:   ui.Hex("#9AA5CE"), // the original's Markdown text
		accent:  ui.Hex("#7AA2F7"), // blue
		green:   ui.Hex("#9ECE6A"),
		red:     ui.Hex("#F7768E"),
		cyan:    ui.Hex("#7DCFFF"),
		yellow:  ui.Hex("#E0AF68"),
	}).theme()
}

// rosePine has no green: Foam marks additions in its ports.
func rosePine() Theme {
	text, subtle := ui.Hex("#E0DEF4"), ui.Hex("#908CAA")
	return (&palette{
		base:    ui.Hex("#191724"),
		panel:   ui.Hex("#1F1D2E"), // Surface
		raised:  ui.Hex("#26233A"), // Overlay
		hover:   ui.Hex("#403D52"), // Highlight Med
		pressed: ui.Hex("#524F67"), // Highlight High
		text:    text,
		muted:   subtle.Mix(text, 0.35),
		faint:   subtle,
		accent:  ui.Hex("#EBBCBA"), // Rose
		green:   ui.Hex("#9CCFD8"), // Foam
		red:     ui.Hex("#EB6F92"), // Love
		cyan:    ui.Hex("#C4A7E7"), // Iris
		yellow:  ui.Hex("#F6C177"), // Gold
	}).theme()
}
