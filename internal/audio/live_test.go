//go:build audiolive

package audio

// Live check of the engine on the system's output, with sound and network:
// `go test -tags audiolive -run Live -v ./internal/audio/`. AUDIO_LIVE_URL
// picks the stream; else yt-dlp resolves AUDIO_LIVE_ID (a YouTube video ID)
// to its Opus format and headers.

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
)

type liveEngine struct {
	Engine
	ev chan Event
}

func newLive(t *testing.T) *liveEngine {
	t.Helper()
	events := make(chan Event, 64)
	e, err := New(func(e Event) { events <- e }, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return &liveEngine{e, events}
}

// wait fails on StreamFailed or timeout.
func (l *liveEngine) wait(t *testing.T, k Kind, d time.Duration) {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case e := <-l.ev:
			t.Logf("event %d (load %d) at %.2fs", e.Kind, e.Load, l.Position())
			if e.Kind == k {
				return
			}
			if e.Kind == StreamFailed {
				t.Fatalf("failed: %v", e.Err)
			}
		case <-timeout:
			t.Fatalf("no event %d in %v", k, d)
		}
	}
}

func TestLiveBadURL(t *testing.T) {
	l := newLive(t)
	l.Load(Media{URL: "https://127.0.0.1:9/nothing.webm"}, 0)
	l.Play()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case e := <-l.ev:
			if e.Kind == StreamFailed {
				t.Logf("failed as expected: %v", e.Err)
				return
			}
		case <-timeout:
			t.Fatal("no failure")
		}
	}
}

func liveStream(t *testing.T) Media {
	if u := os.Getenv("AUDIO_LIVE_URL"); u != "" {
		return Media{URL: u}
	}
	id := os.Getenv("AUDIO_LIVE_ID")
	if id == "" {
		id = "jNQXAC9IVRw" // "Me at the zoo", 19 s
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "yt-dlp", "-j", "-f", "251", "--", id).Output()
	if err != nil {
		t.Skipf("yt-dlp: %v", err)
	}
	var v struct {
		URL         string            `json:"url"`
		Duration    float64           `json:"duration"`
		HTTPHeaders map[string]string `json:"http_headers"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	for k, value := range v.HTTPHeaders {
		header.Set(k, value)
	}
	return Media{URL: v.URL, Seconds: v.Duration, Header: header}
}

func TestLiveStream(t *testing.T) {
	s := liveStream(t)
	l := newLive(t)
	l.SetVolume(0.3)
	l.SetInfo(Info{Title: "Live check", Artist: "yt-music-player", Seconds: s.Seconds})
	start := time.Now()
	l.Load(s, 2)
	l.Play()
	l.wait(t, StreamReady, 20*time.Second)
	t.Logf("ready after %v, duration %.2f (stream says %.2f)", time.Since(start), l.Duration(), s.Seconds)
	if s.Seconds > 0 && math.Abs(l.Duration()-s.Seconds) > 1.5 {
		t.Errorf("duration %v, want about %v", l.Duration(), s.Seconds)
	}
	time.Sleep(3 * time.Second)
	if err := mygoaudio.Err(); err != nil {
		t.Logf("no audio output, played unheard: %v", err)
	}
	if p := l.Position(); p < 3.5 || p > 5.5 {
		t.Errorf("3 s after starting at 2, at %v", p)
	}
	l.Seek(10)
	if p := l.Position(); math.Abs(p-10) > 0.05 {
		t.Errorf("right after seeking to 10, at %v", p)
	}
	time.Sleep(time.Second)
	if p := l.Position(); p < 10.3 || p > 11.5 {
		t.Errorf("a second after seeking to 10, at %v", p)
	}
	l.Pause()
	time.Sleep(300 * time.Millisecond) // what the output holds plays out (LatencyPlayback)
	p := l.Position()
	time.Sleep(time.Second)
	if q := l.Position(); q != p {
		t.Errorf("paused, moved from %v to %v", p, q)
	}
	l.Seek(l.Duration() - 2)
	l.Play()
	start = time.Now()
	l.wait(t, StreamEnded, 10*time.Second)
	if d := time.Since(start); d < 1500*time.Millisecond || d > 3500*time.Millisecond {
		t.Errorf("ended %v after seeking 2 s from the end", d)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("heap in use %.1f MB", float64(m.HeapInuse)/(1<<20))
}

// TestLiveGap measures the silence heard between a song's end and the next
// song's first sample, the next loaded as the song ends, as playback does,
// prepared ahead or not: from googlevideo, and from a loopback server
// answering each request after a delay, as a slow network does.
func TestLiveGap(t *testing.T) {
	mygoaudio.SetLatency(mygoaudio.LatencyPlayback)
	tone := readFixture(t, toneFixtures[1])
	for _, prepared := range []bool{false, true} {
		name := "loaded"
		if prepared {
			name = "prepared"
		}
		t.Run(name, func(t *testing.T) {
			for _, delay := range []time.Duration{0, 200 * time.Millisecond, 400 * time.Millisecond} {
				t.Run("loopback "+delay.String(), func(t *testing.T) {
					srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						time.Sleep(delay)
						http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(tone))
					}))
					defer srv.Close()
					for range 3 {
						measureGap(t, srv.Client(), Media{URL: srv.URL + "/a"}, Media{URL: srv.URL + "/b"}, prepared)
					}
				})
			}
			t.Run("googlevideo", func(t *testing.T) {
				s := liveStream(t)
				for range 3 {
					measureGap(t, http.DefaultClient, s, s, prepared)
				}
			})
		})
	}
}

// measureGap plays a's last 2 s, then b.
func measureGap(t *testing.T, client *http.Client, a, b Media, prepared bool) {
	t.Helper()
	events := make(chan Event, 64)
	outs := make(chan output, 4)
	e := newEngine(func(ev Event) { events <- ev }, client, func(d mygoaudio.Decoder) output {
		o := newMyGoOutput(d)
		outs <- o
		return o
	})
	defer e.Close()
	e.SetVolume(0)
	waitEvent := func(k Kind) {
		t.Helper()
		for {
			select {
			case ev := <-events:
				if ev.Kind == StreamFailed {
					t.Fatalf("failed: %v", ev.Err)
				}
				if ev.Kind == k {
					return
				}
			case <-time.After(30 * time.Second):
				t.Fatalf("no event %d", k)
			}
		}
	}
	e.Load(a, 0)
	waitEvent(StreamReady)
	first := <-outs
	e.Seek(first.Duration().Seconds() - 2)
	e.Play()
	var second output
	if prepared {
		e.Prepare(b)
		second = <-outs
	}
	waitEvent(StreamEnded)
	loaded := time.Now()
	e.Load(b, 0)
	e.Play()
	// The first is heard to its end once its position stops moving.
	var firstEnd, secondStart, ready time.Time
	last := first.Position()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Microsecond) {
		now := time.Now()
		if p := first.Position(); p != last {
			last, firstEnd = p, now
		}
		select {
		case second = <-outs:
		case ev := <-events:
			if ev.Kind == StreamReady {
				ready = now
			}
		default:
		}
		if secondStart.IsZero() && second != nil && second.Position() > 0 {
			secondStart = now
		}
		if !secondStart.IsZero() && now.Sub(firstEnd) > 500*time.Millisecond {
			break
		}
	}
	if firstEnd.IsZero() || secondStart.IsZero() {
		t.Fatal("the end or the next song's start went unheard")
	}
	gap := secondStart.Sub(firstEnd)
	t.Logf("gap heard %v; ready %v after the Load", gap.Round(100*time.Microsecond), ready.Sub(loaded).Round(100*time.Microsecond))
	// Two output buffers, as the heard clock moves a buffer at a time.
	if prepared && gap > 22*time.Millisecond {
		t.Errorf("prepared, a gap of %v", gap)
	}
}
