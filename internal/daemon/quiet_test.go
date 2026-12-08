package daemon

import (
	"path/filepath"
	"runtime/metrics"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// forcedGCs counts the GCs runtime.GC and debug.FreeOSMemory ran.
func forcedGCs() uint64 {
	s := [1]metrics.Sample{{Name: "/gc/cycles/forced:gc-cycles"}}
	metrics.Read(s[:])
	return s[0].Value.Uint64()
}

// A stream released paused frees the heap a quiet stretch later, with a
// GC more for MyGo's cleanup, though the loop allocated next to nothing.
func TestReleaseFreesTheHeap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, Options{Seed: songs(2)})
		h.do(h.svc.quiet.Start)
		h.do(h.svc.player.Resume)
		h.ready()
		h.do(h.svc.player.Pause)
		// The pause's own free, 3 s on, comes and goes.
		time.Sleep(time.Minute)
		synctest.Wait()
		if !slices.Contains(h.calls(), "release") {
			t.Fatal("not released a minute into the pause")
		}
		from := forcedGCs()
		time.Sleep(3*time.Second + time.Millisecond)
		synctest.Wait()
		if got := forcedGCs() - from; got != 2 {
			t.Errorf("%d GCs forced after the release, want 2", got)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if got := forcedGCs() - from; got != 2 {
			t.Errorf("%d GCs forced an hour paused, want 2", got)
		}
	})
}

// Paused, with a front-end connected, ytmd wakes nothing once its one-shot
// timers (the save, the stream's and the heap's release) have fired.
func TestPausedWakesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, Options{Seed: songs(2), State: filepath.Join(t.TempDir(), "state.json")})
		h.connect(true)
		h.do(h.svc.quiet.Start)
		h.do(h.svc.player.Resume)
		h.ready()
		h.do(h.svc.player.Pause)
		time.Sleep(time.Hour)
		synctest.Wait()
		from := h.clock.nowReads()
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		if n := h.clock.nowReads() - from; n != 0 {
			t.Errorf("the loop ran %d times a day paused, want none", n)
		}
	})
}
