package theme

// Preset is a built-in theme.
type Preset struct {
	// ID is what settings and theme files name it by, so it never changes.
	ID string
	// Name is what the user sees.
	Name string
	// Theme makes the theme anew on each call.
	Theme func() Theme
}

// DefaultID is the ID of Default's preset.
const DefaultID = "default"

var presets = []Preset{
	{DefaultID, "Default", Default},
	{"catppuccin-frappe", "Catppuccin Frappé", catppuccinFrappe},
	{"catppuccin-macchiato", "Catppuccin Macchiato", catppuccinMacchiato},
	{"catppuccin-mocha", "Catppuccin Mocha", catppuccinMocha},
	{"one-dark", "One Dark", oneDark},
	{"dracula", "Dracula", dracula},
	{"nord", "Nord", nord},
	{"gruvbox-dark", "Gruvbox", gruvboxDark},
	{"tokyo-night", "Tokyo Night", tokyoNight},
	{"rose-pine", "Rosé Pine", rosePine},
}

// Presets returns the built-in themes, Default first. The slice is shared:
// callers must not change it.
func Presets() []Preset { return presets }

// PresetByID returns the preset with id.
func PresetByID(id string) (Preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}
