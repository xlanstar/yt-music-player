package discord

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"yt-music-player/internal/leakcheck"

	"github.com/rs/zerolog"
)

func TestMain(m *testing.M) {
	// Only main sets the level: tests would otherwise print every failure
	// they provoke.
	zerolog.SetGlobalLevel(zerolog.Disabled)
	os.Exit(leakcheck.Run(m))
}

// sent is an activity Discord got, nil to show nothing.
type sent struct {
	at       time.Time
	activity *activityJSON
}

// fake is Discord over net.Pipe; tests touch it through do.
type fake struct {
	t         *testing.T
	mu        sync.Mutex
	isRunning bool
	// refusal, when set, answers the greeting.
	refusal string
	dials   int
	conn    net.Conn // Discord's end of the last connection
	appID   string
	sent    []sent
	pongs   []string
	isGone  bool // the player closed the last connection
}

// shown is a Presence over a running fake, closed with the test.
func shown(t *testing.T) (*Presence, *fake) {
	t.Helper()
	f := &fake{t: t, isRunning: true}
	p := start("42", f.dial)
	t.Cleanup(p.Close)
	return p, f
}

// do runs fn on f once all else is blocked.
func (f *fake) do(fn func()) {
	synctest.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fake) dial(context.Context) (conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dials++
	if !f.isRunning {
		return nil, errNotRunning
	}
	ours, theirs := net.Pipe()
	f.conn, f.isGone = theirs, false
	go f.serve(theirs)
	return ours, nil
}

func (f *fake) serve(c net.Conn) {
	defer func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.isGone = true
	}()
	for {
		in, err := readFrame(c)
		if err != nil {
			return
		}
		switch in.op {
		case opHandshake:
			var h handshake
			f.read(in.body, &h)
			f.mu.Lock()
			f.appID = h.ClientID
			refusal := f.refusal
			f.mu.Unlock()
			if refusal != "" {
				f.write(c, opClose, refusal)
				_ = c.Close()
				return
			}
			f.write(c, opFrame, `{"cmd":"DISPATCH","data":{"v":1,"user":{"id":"1"}},"evt":"READY","nonce":null}`)
		case opFrame:
			var cmd command
			f.read(in.body, &cmd)
			f.mu.Lock()
			f.sent = append(f.sent, sent{time.Now(), cmd.Args.Activity})
			f.mu.Unlock()
			f.write(c, opFrame, `{"cmd":"SET_ACTIVITY","data":null,"evt":null,"nonce":"`+cmd.Nonce+`"}`)
		case opPong:
			f.mu.Lock()
			f.pongs = append(f.pongs, string(in.body))
			f.mu.Unlock()
		}
	}
}

func (f *fake) read(body []byte, v any) {
	if err := json.Unmarshal(body, v); err != nil {
		f.t.Errorf("Discord got %q: %v", body, err)
	}
}

func (f *fake) write(c net.Conn, op uint32, body string) {
	if err := writeFrame(c, op, []byte(body)); err != nil {
		f.t.Errorf("Discord could not answer: %v", err)
	}
}

// titles are the songs sent, "" for none shown.
func (f *fake) titles() []string {
	var titles []string
	for _, s := range f.sent {
		title := ""
		if s.activity != nil {
			title = strings.TrimSuffix(s.activity.Details, "\u3164") // the tests' are one letter
		}
		titles = append(titles, title)
	}
	return titles
}

func (f *fake) want(titles ...string) {
	f.t.Helper()
	var got []string
	f.do(func() { got = f.titles() })
	if !slices.Equal(got, titles) {
		f.t.Fatalf("Discord got %q, want %q", got, titles)
	}
}

func (f *fake) wantDials(n int) {
	f.t.Helper()
	var got int
	f.do(func() { got = f.dials })
	if got != n {
		f.t.Fatalf("%d dials, want %d", got, n)
	}
}

func song(title string) Activity {
	return Activity{
		Title: title, Artist: "Ivy Calder", Album: "Night Swim",
		URL: "https://music.youtube.com/watch?v=x", Cover: "https://lh3.googleusercontent.com/x",
		Start: time.Now(), Duration: 213 * time.Second,
	}
}

func TestSetActivity(t *testing.T) {
	a := song("Paper Moons")
	a.Start = time.UnixMilli(1_700_000_000_500)
	pid := strconv.Itoa(os.Getpid())
	for _, tc := range []struct {
		name string
		a    *Activity
		want string
	}{
		{"song", &a, `{"cmd":"SET_ACTIVITY","args":{"pid":` + pid + `,"activity":{"type":2,"status_display_type":2,` +
			`"details":"Paper Moons","details_url":"https://music.youtube.com/watch?v=x","state":"Ivy Calder",` +
			`"timestamps":{"start":1700000000500,"end":1700000213500},` +
			`"assets":{"large_image":"https://lh3.googleusercontent.com/x","large_text":"Night Swim"}}},"nonce":"7"}`},
		{
			"bare", &Activity{Title: "Paper Moons", Start: a.Start},
			`{"cmd":"SET_ACTIVITY","args":{"pid":` + pid + `,"activity":{"type":2,"status_display_type":2,` +
				`"details":"Paper Moons","timestamps":{"start":1700000000500}}},"nonce":"7"}`,
		},
		{"none", nil, `{"cmd":"SET_ACTIVITY","args":{"pid":` + pid + `},"nonce":"7"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := setActivity(tc.a, "7")
			if err != nil || string(got) != tc.want {
				t.Errorf("got %s, %v, want %s", got, err, tc.want)
			}
		})
	}
}

// A run of skips sends the first and the last, minGap apart.
func TestGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		from := time.Now()
		p.Show(song("a"))
		f.want("a")
		f.do(func() {
			if f.appID != "42" {
				t.Errorf("greeted as %q", f.appID)
			}
		})
		for _, title := range []string{"b", "c", "d"} {
			time.Sleep(time.Second)
			p.Show(song(title))
			f.want("a")
		}
		time.Sleep(time.Second)
		f.want("a", "d")
		f.do(func() {
			if got := f.sent[1].at.Sub(from); got != minGap {
				t.Errorf("sent after %v, want %v", got, minGap)
			}
		})
		p.Clear()
		time.Sleep(minGap)
		f.want("a", "d", "")
		// Back within the gap to what shows: nothing to send.
		time.Sleep(minGap)
		p.Show(song("e"))
		p.Clear()
		time.Sleep(minGap)
		f.want("a", "d", "")
	})
}

// A playing song says the same at every change, but for a seek.
func TestSame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		a := song("a")
		p.Show(a)
		time.Sleep(time.Minute)
		a.Start = a.Start.Add(300 * time.Millisecond)
		p.Show(a)
		f.want("a")
		a.Start = a.Start.Add(30 * time.Second)
		p.Show(a)
		f.want("a", "a")
	})
}

// Without Discord, it looks for it at each new song, never by itself.
func TestNotRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		f.do(func() { f.isRunning = false })
		p.Show(song("a"))
		synctest.Wait()
		p.Clear()
		time.Sleep(24 * time.Hour)
		f.wantDials(1)
		f.do(func() { f.isRunning = true })
		p.Show(song("b"))
		f.want("b")
	})
}

func TestDiscordQuits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		p.Show(song("a"))
		f.want("a")
		f.do(func() { _ = f.conn.Close() })
		time.Sleep(24 * time.Hour)
		f.wantDials(1)
		p.Show(song("b"))
		f.want("a", "b")
	})
}

func TestRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		f.do(func() { f.refusal = `{"code":4000,"message":"Invalid Client ID"}` })
		p.Show(song("a"))
		time.Sleep(time.Hour)
		f.want()
		f.wantDials(1)
	})
}

func TestPing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		p.Show(song("a"))
		f.want("a")
		f.do(func() { f.write(f.conn, opPing, "{}") })
		f.do(func() {
			if !slices.Equal(f.pongs, []string{"{}"}) {
				t.Errorf("pongs %q", f.pongs)
			}
		})
	})
}

// Closing disconnects, also while Discord leaves the greeting unanswered.
func TestClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, f := shown(t)
		p.Show(song("a"))
		f.want("a")
		p.Close()
		f.do(func() {
			if !f.isGone {
				t.Error("still connected")
			}
		})
	})
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		p := start("42", func(context.Context) (conn, error) { return ours, nil })
		p.Show(song("a"))
		if _, err := readFrame(theirs); err != nil {
			t.Fatal(err)
		}
		p.Close()
		if _, err := readFrame(theirs); err == nil {
			t.Error("still connected")
		}
	})
}

// A Discord that hangs is given up on.
func TestHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		p := start("42", func(context.Context) (conn, error) { return ours, nil })
		defer p.Close()
		p.Show(song("a"))
		from := time.Now()
		_, _ = readFrame(theirs)
		_, _ = readFrame(theirs)
		if got := time.Since(from); got != ioTimeout {
			t.Errorf("given up on after %v, want %v", got, ioTimeout)
		}
	})
}

func TestReadFrameTooLong(t *testing.T) {
	if _, err := readFrame(strings.NewReader("\x01\x00\x00\x00\xff\xff\xff\x7f")); !errors.Is(err, errTooLong) {
		t.Errorf("read %v, want errTooLong", err)
	}
}

func TestFitText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"empty", "", ""},
		{"one letter", "I", "I\u3164"},
		{"one emoji", "🎵", "🎵"},
		{"longest", strings.Repeat("月", 128), strings.Repeat("月", 128)},
		{"too long", strings.Repeat("月", 129), strings.Repeat("月", 127) + "…"},
		{"emoji too long", strings.Repeat("🎵", 65), strings.Repeat("🎵", 63) + "…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fitText(tc.in); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
