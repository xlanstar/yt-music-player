package discord

import (
	"testing"
	"yt-music-player/internal/budget"
)

func TestBudgetSetActivity(t *testing.T) {
	a := benchActivity()
	// 5 allocs today: the activity, its assets, and the JSON.
	budget.Allocs(t, 6, 100, func() { sinkBytes, _ = setActivity(a, "7") })
}

func TestBudgetShowSame(t *testing.T) {
	p, a := &Presence{wake: make(chan struct{}, 1)}, *benchActivity()
	p.Show(a)
	// 0 allocs today.
	budget.Allocs(t, 0, 100, func() { p.Show(a) })
}
