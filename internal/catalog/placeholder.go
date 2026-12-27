package catalog

// Placeholder returns a fictional catalog for offline use. Every name in it
// is made up.
func Placeholder() *Catalog {
	library := placeholderPlaylists()
	c := New(placeholderSongs(), placeholderAlbums(), append(library, placeholderMixes()...))
	ids := make([]string, len(library))
	for i, playlist := range library {
		ids[i] = playlist.ID
	}
	c.SetLibrary(ids)
	return c
}

// placeholderLyrics are timed as YouTube Music times them, "♪" where
// there are no words. Original lines, not a real song's.
func placeholderLyrics() map[string]Lyrics {
	lines := []LyricLine{
		{"♪", 0, 14.2},
		{"Coins in my pocket, lights on the ceiling", 14.2, 18.6},
		{"We were the high score nobody was keeping", 18.6, 23.1},
		{"Neon on your face like a slow-motion sunrise", 23.1, 27.8},
		{"Every game over felt like a new life", 27.8, 32.4},
		{"So stay till the screen fades out", 33, 36.9},
		{"Stay till the city hums the sound", 36.9, 41},
		{"Of a midnight arcade", 41, 44.2},
		{"Where nobody grows old", 44.2, 49.5},
		{"♪", 49.5, 62},
		{"Pixels in the rain, we were brave in the glow", 62, 66.4},
		{"Press start again, I'm not ready to go", 66.4, 71},
		{"Tickets in a paper chain, prizes never won", 71, 75.5},
		{"Laughing at the claw machine until the morning sun", 75.5, 80.2},
		{"So stay till the screen fades out", 81, 84.9},
		{"Stay till the city hums the sound", 84.9, 89},
		{"Of a midnight arcade", 89, 92.2},
		{"Where nobody grows old", 92.2, 97.5},
		{"♪", 97.5, 118},
		{"And if the lights go down for good", 118, 122.6},
		{"I'll keep a quarter like I said I would", 122.6, 127.3},
		{"One more round, one more round", 127.3, 132},
		{"Before the power's out", 132, 140},
		{"♪", 140, 152},
		{"So stay till the screen fades out", 152, 155.9},
		{"Stay till the city hums the sound", 155.9, 160},
		{"Of a midnight arcade", 160, 163.2},
		{"Where nobody grows old", 163.2, 168.5},
		{"Stay till the screen fades out", 168.5, 172.4},
		{"Stay till the city hums the sound", 172.4, 176.5},
		{"Of a midnight arcade", 176.5, 179.7},
		{"Where nobody grows old", 179.7, 186},
	}
	return map[string]Lyrics{"midnight-arcade": {Lines: lines, Source: "Source: Placeholder", IsTimed: true}}
}

// placeholderMixes' Owner holds the subtitle shown under each, as on
// YouTube Music.
func placeholderMixes() []Playlist {
	return []Playlist{
		placeholderPlaylist("supermix", "My Supermix", "Lumen Drive, Ivy Calder, Orbit Kids and more", "velvet-static", false,
			"cold-coffee", "midnight-arcade", "paper-moons", "gravity-well", "radio-sunset", "northern-lines", "glass-garden"),
		placeholderPlaylist("discover", "Discover Mix", "New music picked from what you play", "blue-cassette", false,
			"rewind", "copperhead", "tape-hiss-lullaby", "ember", "glass-garden", "pale-blue-hour"),
		placeholderPlaylist("new-release", "New Release Mix", "Fresh drops from artists you follow", "saffron-hours", false,
			"golden-hour-drive", "glass-garden", "satellite-hearts", "weightless", "slow-burn-summer"),
		placeholderPlaylist("replay", "Replay Mix", "The songs you can't stop playing", "neon-tide", false,
			"midnight-arcade", "3-am-thoughts", "radio-sunset", "gravity-well", "static-bloom"),
	}
}

// placeholderHomeMoods are the first of placeholderMoods, as Home's chips.
func placeholderHomeMoods() []Mood {
	moods := placeholderMoods()[:7]
	for i := range moods {
		moods[i].Tint = Tint{}
	}
	return moods
}

func placeholderMoods() []Mood {
	return []Mood{
		{Name: "Chill", Tint: Tint{0.72, 0.12, 200}, ID: "mood-chill"},
		{Name: "Commute", Tint: Tint{0.75, 0.14, 80}, ID: "mood-commute"},
		{Name: "Energize", Tint: Tint{0.68, 0.2, 30}, ID: "mood-energize"},
		{Name: "Feel good", Tint: Tint{0.8, 0.15, 110}, ID: "mood-feel-good"},
		{Name: "Focus", Tint: Tint{0.65, 0.14, 260}, ID: "mood-focus"},
		{Name: "Party", Tint: Tint{0.65, 0.22, 350}, ID: "mood-party"},
		{Name: "Romance", Tint: Tint{0.7, 0.16, 10}, ID: "mood-romance"},
		{Name: "Sleep", Tint: Tint{0.55, 0.12, 290}, ID: "mood-sleep"},
		{Name: "Workout", Tint: Tint{0.7, 0.18, 50}, ID: "mood-workout"},
		{Name: "Indie", Tint: Tint{0.72, 0.13, 150}, ID: "genre-indie"},
		{Name: "Jazz", Tint: Tint{0.68, 0.12, 70}, ID: "genre-jazz"},
		{Name: "Electronic", Tint: Tint{0.7, 0.16, 300}, ID: "genre-electronic"},
	}
}

func placeholderTrending() []string {
	return []string{
		"3-am-thoughts", "midnight-arcade", "radio-sunset", "gravity-well",
		"ember", "paper-moons", "northern-lines", "static-bloom",
	}
}

// placeholderSubscribers are the artists' subscriber counts, by ID.
func placeholderSubscribers() map[string]string {
	return map[string]string{
		"lumen-drive": "1.2M", "ivy-calder": "845K", "orbit-kids": "312K", "the-velvet-hours": "97K",
		"fern-folly": "58K", "coastline": "2.4M", "mara-holt": "410K", "saffron": "760K",
		"nightjar": "129K", "kasette": "36K",
	}
}

// PlaceholderLikes returns the IDs of the placeholder user's liked songs.
func PlaceholderLikes() []string {
	return []string{"midnight-arcade", "gravity-well", "radio-sunset", "3-am-thoughts"}
}

func placeholderSongs() []Song {
	return []Song{
		{"midnight-arcade", "Midnight Arcade", "Lumen Drive", "lumen-drive", "Neon Tide", "neon-tide", 227, "neon-tide"},
		{"satellite-hearts", "Satellite Hearts", "Lumen Drive", "lumen-drive", "Neon Tide", "neon-tide", 245, "neon-tide"},
		{"paper-moons", "Paper Moons", "Ivy Calder", "ivy-calder", "Paper Moons", "paper-moons", 192, "paper-moons"},
		{"slow-burn-summer", "Slow Burn Summer", "Ivy Calder", "ivy-calder", "Paper Moons", "paper-moons", 214, "paper-moons"},
		{"gravity-well", "Gravity Well", "Orbit Kids", "orbit-kids", "Low Orbit", "low-orbit", 268, "low-orbit"},
		{"weightless", "Weightless", "Orbit Kids", "orbit-kids", "Low Orbit", "low-orbit", 201, "low-orbit"},
		{"cold-coffee", "Cold Coffee", "The Velvet Hours", "the-velvet-hours", "Velvet Static", "velvet-static", 176, "velvet-static"},
		{"static-bloom", "Static Bloom", "The Velvet Hours", "the-velvet-hours", "Velvet Static", "velvet-static", 233, "velvet-static"},
		{"glass-garden", "Glass Garden", "Fern & Folly", "fern-folly", "Glasshouse", "glasshouse", 208, "glasshouse"},
		{"radio-sunset", "Radio Sunset", "Coastline", "coastline", "Afterglow FM", "afterglow-fm", 239, "afterglow-fm"},
		{"northern-lines", "Northern Lines", "Mara Holt", "mara-holt", "Northbound", "northbound", 284, "northbound"},
		{"golden-hour-drive", "Golden Hour Drive", "Saffron", "saffron", "Saffron Hours", "saffron-hours", 197, "saffron-hours"},
		{"3-am-thoughts", "3 AM Thoughts", "Nightjar", "nightjar", "Small Hours", "small-hours", 221, "small-hours"},
		{"copperhead", "Copperhead", "Rust Belt Radio", "rust-belt-radio", "Copper Lines", "", 186, "copper-lines"},
		{"rewind", "Rewind", "Kasette", "kasette", "Blue Cassette", "blue-cassette", 204, "blue-cassette"},
		{"ember", "Ember", "Ash Wilder", "ash-wilder", "Ember & Ash", "", 252, "ember-ash"},
		{"pale-blue-hour", "Pale Blue Hour", "Mara Holt", "mara-holt", "Northbound", "northbound", 236, "northbound"},
		{"tape-hiss-lullaby", "Tape Hiss Lullaby", "Kasette", "kasette", "Blue Cassette", "blue-cassette", 189, "blue-cassette"},
	}
}

func placeholderAlbums() []Album {
	return []Album{
		{"neon-tide", "Neon Tide", "Lumen Drive", "lumen-drive", 2025, ReleaseAlbum, "neon-tide", "neon-tide"},
		{"paper-moons", "Paper Moons", "Ivy Calder", "ivy-calder", 2024, ReleaseAlbum, "paper-moons", "paper-moons"},
		{"low-orbit", "Low Orbit", "Orbit Kids", "orbit-kids", 2025, ReleaseEP, "low-orbit", "low-orbit"},
		{"velvet-static", "Velvet Static", "The Velvet Hours", "the-velvet-hours", 2023, ReleaseAlbum, "velvet-static", "velvet-static"},
		{"glasshouse", "Glasshouse", "Fern & Folly", "fern-folly", 2025, ReleaseSingle, "glasshouse", "glasshouse"},
		{"afterglow-fm", "Afterglow FM", "Coastline", "coastline", 2024, ReleaseAlbum, "afterglow-fm", "afterglow-fm"},
		{"northbound", "Northbound", "Mara Holt", "mara-holt", 2022, ReleaseAlbum, "northbound", "northbound"},
		{"saffron-hours", "Saffron Hours", "Saffron", "saffron", 2025, ReleaseEP, "saffron-hours", "saffron-hours"},
		{"small-hours", "Small Hours", "Nightjar", "nightjar", 2024, ReleaseAlbum, "small-hours", "small-hours"},
		{"blue-cassette", "Blue Cassette", "Kasette", "kasette", 2023, ReleaseAlbum, "blue-cassette", "blue-cassette"},
	}
}

func placeholderPlaylists() []Playlist {
	return []Playlist{
		placeholderPlaylist("late-night-drive", "Late Night Drive", "Lan", "neon-tide", true,
			"midnight-arcade", "radio-sunset", "golden-hour-drive", "rewind", "satellite-hearts", "3-am-thoughts", "pale-blue-hour"),
		placeholderPlaylist("deep-focus", "Deep Focus", "Lan", "low-orbit", true,
			"gravity-well", "weightless", "northern-lines", "pale-blue-hour", "tape-hiss-lullaby", "glass-garden"),
		placeholderPlaylist("sunday-slow", "Sunday Slow", "Lan", "glasshouse", true,
			"glass-garden", "paper-moons", "slow-burn-summer", "tape-hiss-lullaby", "cold-coffee"),
		placeholderPlaylist("gym-rotation", "Gym Rotation", "Lan", "ember-ash", true,
			"ember", "copperhead", "static-bloom", "satellite-hearts", "midnight-arcade"),
		placeholderPlaylist("rainy-window", "Rainy Window", "Lan", "small-hours", true,
			"3-am-thoughts", "cold-coffee", "northern-lines", "pale-blue-hour", "weightless"),
		placeholderPlaylist("summer-24", "Summer '24", "Lan", "afterglow-fm", true,
			"radio-sunset", "golden-hour-drive", "slow-burn-summer", "paper-moons", "rewind"),
		placeholderPlaylist("indie-discoveries", "Indie Discoveries", "YT Music", "copper-lines", false,
			"copperhead", "static-bloom", "gravity-well", "glass-garden", "ember", "paper-moons"),
	}
}

// placeholderPlaylist is a playlist of the placeholder's.
func placeholderPlaylist(id, name, owner string, art Art, editable bool, songs ...string) Playlist {
	return Playlist{ID: id, Name: name, Owner: owner, Art: art, Songs: songs, Editable: editable}
}
