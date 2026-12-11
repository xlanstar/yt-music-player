package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// String names v in tests' names and messages.
func (v fullView) String() string { return [fullViewCount]string{"pages", "cover", "lyrics"}[v] }

// A view entered again from one entered from it shows again, leaving the
// views between: entered anew, it would lead back to itself.
func TestFullViewsEnterAgain(t *testing.T) {
	var v fullViews
	v.enter(fullCover, false)
	v.enter(fullLyrics, false)
	v.enter(fullCover, false)
	if v.shown != fullCover || v.back[fullCover] != fullPages {
		t.Fatalf("shows %v, back to %v", v.shown, v.back[fullCover])
	}
	v.leave()
	if v.shown != fullPages {
		t.Errorf("left, %v shows", v.shown)
	}
}

// Esc leaves a full view from its controls too: a button whose tooltip
// shows, which would take it, the seek bar, a queue row, a lyric line.
func TestFullViewEscFromControls(t *testing.T) {
	for _, tc := range []struct {
		name, control string
		view          fullView
	}{
		{"seek bar", "Seek", fullCover},
		{"button", "Shuffle", fullCover},
		{"queue row", "Satellite Hearts by Lumen Drive", fullCover},
		{"lyric line", "♪", fullLyrics},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := idleApp(t)
			tt := newTester(a)
			frames(tt, 2)
			a.enterFull(tc.view, false)
			settleLoads(t, tt, a, ytmdOf(a).q)
			tabTo(t, tt, tc.control)
			// Past the tooltip's delay.
			tt.Advance(2 * time.Second)
			tt.Key(0, ui.KeyEscape)
			frames(tt, 2)
			if a.full.shown != fullPages {
				t.Errorf("Esc on %q left %v shown", tc.control, a.full.shown)
			}
		})
	}
}

// The background of Cover view and Lyrics view takes the song's color as
// songs change, then draws no more frames.
func TestFullTintEases(t *testing.T) {
	for _, view := range []fullView{fullCover, fullLyrics} {
		t.Run(view.String(), func(t *testing.T) { fullTintEases(t, view) })
	}
}

func fullTintEases(t *testing.T, view fullView) {
	a, q := testApp(t)
	s := showApp(t, a, q)
	tt := s.tt
	a.enterFull(view, false)
	settleLoads(t, tt, a, q)
	settleMotion(t, tt)
	from := a.paints.full.color
	// The queue's next song of another cover.
	a.client.Next()
	a.client.Next()
	settled(t, a)
	s.builds = 0
	tt.Frame()
	to := coverOf(a.currentSong().Art).from
	if from == to {
		t.Fatalf("the song's color is the last one's, %v", to)
	}
	tt.Advance(frameTime)
	if mid := a.paints.full.color; mid == from || mid == to {
		t.Errorf("a frame in, the tint at %v, from %v to %v", mid, from, to)
	}
	settleMotion(t, tt)
	if a.paints.full.color != to {
		t.Errorf("settled, the tint at %v, want %v", a.paints.full.color, to)
	}
	// ui.Smooth's spring settling: 66 today.
	if s.builds > 66 {
		t.Errorf("%d frames for a song's tint", s.builds)
	}
	tt.Advance(10 * time.Second)
	if tt.FramePending() {
		t.Error("frames asked for after the tint settled")
	}
}
