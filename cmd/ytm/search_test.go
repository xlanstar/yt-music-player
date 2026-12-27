package main

import (
	"slices"
	"testing"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
)

// foundMoons is what a search for "moons" finds, some of it unknown.
func foundMoons() catalog.Results {
	return catalog.Results{
		Songs: []catalog.Song{
			{ID: "dQw4w9WgXcQ", Title: "Paper Moons", Artist: "Ivy Calder", Album: "Night Swim", AlbumID: "MPREb_x", Seconds: 213},
			{ID: "9bZkp7q19f0", Title: "Two Moons"},
		},
		Albums: []catalog.Album{
			{ID: "MPREb_y", Title: "Moons", Artist: "Low Tide", Year: 2024},
			{ID: "MPREb_z", Title: "Moonset", Artist: "Low Tide"},
		},
		Artists: []catalog.Artist{{ID: "UCmoons", Name: "The Moons"}},
	}
}

func TestParseQuery(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		query  string
		asJSON bool
		ok     bool
	}{
		{[]string{"paper", "moons"}, "paper moons", false, true},
		{[]string{" paper moons "}, "paper moons", false, true},
		{[]string{"--json", "moons"}, "moons", true, true},
		{[]string{"moons", "--json"}, "moons", true, true},
		{[]string{"Ivy Calder", "-", "Paper Moons"}, "Ivy Calder - Paper Moons", false, true},
		{[]string{"--", "--json"}, "--json", false, true},
		{[]string{"--json", "--", "-1", "--", "x"}, "-1 -- x", true, true},
		{[]string{"-1"}, "", false, false},
		{[]string{"moons", "--yaml"}, "", false, false},
		{[]string{"--json"}, "", true, false},
		{[]string{"--", " "}, "", false, false},
		{nil, "", false, false},
	} {
		query, asJSON, ok := parseQuery(tc.args)
		if query != tc.query || asJSON != tc.asJSON || ok != tc.ok {
			t.Errorf("parseQuery(%q) = %q, %v, %v; want %q, %v, %v", tc.args, query, asJSON, ok, tc.query, tc.asJSON, tc.ok)
		}
	}
}

func TestSearchJSON(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	d.results = foundMoons()
	w := newWorld(d)
	if code := w.run(t, "search", "paper", "moons", "--json"); code != exitOK {
		t.Fatalf("exit %d; stderr %q", code, w.stderr)
	}
	if got := d.last(t).Query.Query; got != "paper moons" {
		t.Errorf("searched for %q", got)
	}
	checkGolden(t, "search.json", w.stdout.Bytes())
}

func TestSearchText(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	w := newWorld(d)
	for _, tc := range []struct {
		name    string
		results catalog.Results
		want    string
	}{
		{"all", foundMoons(), `Songs
  Paper Moons · Ivy Calder · 3:33
  Two Moons

Albums
  Moons · Low Tide · 2024
  Moonset · Low Tide

Artists
  The Moons
`},
		{"artists", catalog.Results{Artists: foundMoons().Artists}, "Artists\n  The Moons\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d.results = tc.results
			w.stdout.Reset()
			if code := w.run(t, "search", "moons"); code != exitOK {
				t.Fatalf("exit %d; stderr %q", code, w.stderr)
			}
			if got := w.stdout.String(); got != tc.want {
				t.Errorf("search:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestSearchNone(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		stdout string
	}{
		{[]string{"search", "moons"}, ""},
		{[]string{"search", "moons", "--json"}, `{"songs":[],"albums":[],"artists":[]}` + "\n"},
	} {
		w := newWorld(newDaemon("1.0.0", 7))
		if code := w.run(t, tc.args...); code != exitFailed {
			t.Errorf("%v: exit %d, want %d", tc.args, code, exitFailed)
		}
		if got := w.stdout.String(); got != tc.stdout {
			t.Errorf("%v: stdout %q, want %q", tc.args, got, tc.stdout)
		}
		if got, want := w.stderr.String(), "No results for “moons”\n"; got != want {
			t.Errorf("%v: stderr %q, want %q", tc.args, got, want)
		}
	}
}

// TestPlayFound checks that play with words plays the first song found
// alone, described, as enter on it in the TUI does.
func TestPlayFound(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	d.results = foundMoons()
	w := newWorld(d)
	if code := w.run(t, "play", "paper", "moons"); code != exitOK {
		t.Fatalf("exit %d; stderr %q", code, w.stderr)
	}
	if got, want := d.methods(), []api.Method{api.MethodSearch, api.MethodPlay}; !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	song := foundMoons().Songs[0]
	if got := d.last(t).IDs; !slices.Equal(got.IDs, []string{song.ID}) || !slices.Equal(got.Songs, []catalog.Song{song}) || got.Start != 0 {
		t.Errorf("played %+v", got)
	}
	if got, want := w.stdout.String(), "Now playing: Paper Moons by Ivy Calder\n"; got != want {
		t.Errorf("stdout %q, want %q", got, want)
	}
}

// TestPlayNotFound checks that playback stays as it is without a song.
func TestPlayNotFound(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	d.results = catalog.Results{Albums: foundMoons().Albums}
	w := newWorld(d)
	if code := w.run(t, "play", "moons"); code != exitFailed {
		t.Errorf("exit %d, want %d", code, exitFailed)
	}
	if got := d.methods(); !slices.Equal(got, []api.Method{api.MethodSearch}) {
		t.Errorf("calls %v, want only Search", got)
	}
	if got, want := w.stderr.String(), "No song found for “moons”\n"; got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestSearchFailed(t *testing.T) {
	for _, command := range []string{"search", "play"} {
		d := newDaemon("1.0.0", 7)
		d.answer = func(*api.Call) *api.Reply { return &api.Reply{Err: &api.Error{Code: api.CodeInternal}} }
		w := newWorld(d)
		if code := w.run(t, command, "moons"); code != exitFailed {
			t.Errorf("%s: exit %d, want %d", command, code, exitFailed)
		}
		want := "Couldn’t search for “moons”: the background player ran into a problem; its log is at " + w.env.paths.Log("ytmd") + "\n"
		if got := w.stderr.String(); got != want {
			t.Errorf("%s: stderr %q, want %q", command, got, want)
		}
	}
}
