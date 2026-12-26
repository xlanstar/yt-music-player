package discord

import (
	"testing"
	"time"
)

// sinkBytes keeps the compiler from optimizing measured calls away.
var sinkBytes []byte

func benchActivity() *Activity {
	return &Activity{
		Title: "Paper Moons", Artist: "Ivy Calder", Album: "Night Swim",
		URL: "https://music.youtube.com/watch?v=x", Cover: "https://lh3.googleusercontent.com/x",
		Start: time.UnixMilli(1_700_000_000_000), Duration: 213 * time.Second,
	}
}

func BenchmarkSetActivity(b *testing.B) {
	a := benchActivity()
	b.ReportAllocs()
	for b.Loop() {
		sinkBytes, _ = setActivity(a, "7")
	}
}

// BenchmarkShowSame is a volume change's cost while a song shows.
func BenchmarkShowSame(b *testing.B) {
	p, a := &Presence{wake: make(chan struct{}, 1)}, *benchActivity()
	p.Show(a)
	b.ReportAllocs()
	for b.Loop() {
		p.Show(a)
	}
}
