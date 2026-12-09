package main

import "testing"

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
