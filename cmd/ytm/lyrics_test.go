package main

import (
	"testing"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
)

func timedLyrics() catalog.Lyrics {
	return catalog.Lyrics{
		Lines: []catalog.LyricLine{
			{Text: "Paper moons above the bay", Start: 12.5, End: 16.25},
			{Start: 16.25, End: 18},
			{Text: "♪", Start: 18, End: 30},
		},
		Source:  "Source: LyricFind",
		IsTimed: true,
	}
}

func TestLyricsJSON(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	d.status, d.lyrics = playingStatus(), timedLyrics()
	w := newWorld(d)
	if code := w.run(t, "lyrics", "--json"); code != exitOK {
		t.Fatalf("exit %d; stderr %q", code, w.stderr)
	}
	if got := d.last(t).Ref.ID; got != "dQw4w9WgXcQ" {
		t.Errorf("asked for song %q", got)
	}
	checkGolden(t, "lyrics.json", w.stdout.Bytes())
}

func TestLyrics(t *testing.T) {
	unavailable := "Lyrics aren't available for this song\n"
	idle := "Nothing is playing: the queue is empty.\n"
	for _, tc := range []struct {
		name           string
		args           []string
		status         api.Status
		lyrics         catalog.Lyrics
		code           int
		stdout, stderr string
	}{
		{
			name: "text", args: []string{"lyrics"}, status: playingStatus(), lyrics: timedLyrics(),
			stdout: "Paper moons above the bay\n\n♪\n\nSource: LyricFind\n",
		},
		{
			name: "no source", args: []string{"lyrics"}, status: playingStatus(),
			lyrics: catalog.Lyrics{Lines: []catalog.LyricLine{{Text: "Paper moons"}}},
			stdout: "Paper moons\n",
		},
		{
			name: "none", args: []string{"lyrics"}, status: playingStatus(),
			code: exitFailed, stderr: unavailable,
		},
		{
			name: "none, JSON", args: []string{"lyrics", "--json"}, status: playingStatus(), code: exitFailed,
			stdout: `{"songId":"dQw4w9WgXcQ","timed":false,"source":"","lines":[]}` + "\n",
			stderr: unavailable,
		},
		{name: "idle", args: []string{"lyrics"}, code: exitFailed, stderr: idle},
		{name: "idle, JSON", args: []string{"lyrics", "--json"}, code: exitFailed, stderr: idle},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDaemon("1.0.0", 7)
			d.status, d.lyrics = tc.status, tc.lyrics
			w := newWorld(d)
			if code := w.run(t, tc.args...); code != tc.code {
				t.Errorf("exit %d, want %d", code, tc.code)
			}
			if got := w.stdout.String(); got != tc.stdout {
				t.Errorf("stdout %q, want %q", got, tc.stdout)
			}
			if got := w.stderr.String(); got != tc.stderr {
				t.Errorf("stderr %q, want %q", got, tc.stderr)
			}
		})
	}
}

// TestLyricsStopped checks that stdout stays empty for scripts.
func TestLyricsStopped(t *testing.T) {
	w := newWorld(nil)
	if code := w.run(t, "lyrics", "--json"); code != exitStopped {
		t.Errorf("exit %d, want %d", code, exitStopped)
	}
	if got, want := w.stderr.String(), "The background player isn’t running.\n"; got != want || w.stdout.Len() > 0 {
		t.Errorf("stdout %q, stderr %q; want only %q on stderr", w.stdout, got, want)
	}
}
