package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"yt-music-player/internal/api"
	"yt-music-player/locales"
)

// cookie is credentials no output nor log may hold.
const cookie = "SID=s3cr3t-sid-value; SAPISID=s3cr3t-sapisid; __Secure-3PAPISID=s3cr3t-3p"

func TestLoginPiped(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	w := newWorld(d)
	cache := withAccountCache(t, w)
	w.env.stdin = strings.NewReader(cookie + "\n")
	if code := w.run(t, "login"); code != exitOK {
		t.Fatalf("exit %d; stderr %q", code, w.stderr)
	}
	call := d.last(t)
	if call.Method != api.MethodSignIn || call.SignIn.Credentials != cookie+"\n" {
		t.Errorf("sent %v", call.Method)
	}
	if got, want := w.stdout.String(), "Signed in as Lan\n"; got != want {
		t.Errorf("stdout %q, want %q", got, want)
	}
	if w.stderr.Len() > 0 {
		t.Errorf("stderr %q: no steps for a pipe", w.stderr)
	}
	cacheGone(t, cache)
}

func TestLoginLimit(t *testing.T) {
	t.Run("at", func(t *testing.T) {
		d := newDaemon("1.0.0", 7)
		w := newWorld(d)
		w.env.stdin = strings.NewReader(strings.Repeat("a", maxCredentials))
		if code := w.run(t, "login"); code != exitOK {
			t.Fatalf("exit %d; stderr %q", code, w.stderr)
		}
		if got := len(d.last(t).SignIn.Credentials); got != maxCredentials {
			t.Errorf("sent %d bytes", got)
		}
	})
	t.Run("over", func(t *testing.T) {
		logged := logAtDebug(t)
		input := strings.Repeat("a", maxCredentials-len(cookie)) + cookie + "x"
		w := newWorld(nil, newDaemon("1.0.0", 7))
		w.env.stdin = strings.NewReader(input)
		if code := w.run(t, "login"); code != exitFailed {
			t.Errorf("exit %d, want %d", code, exitFailed)
		}
		if w.dialer.spawned() != 0 {
			t.Error("connected for input refused")
		}
		if !strings.Contains(w.stderr.String(), "64 KiB") {
			t.Errorf("stderr %q", w.stderr)
		}
		noCookie(t, w, logged())
	})
	t.Run("empty", func(t *testing.T) {
		w := newWorld(nil, newDaemon("1.0.0", 7))
		w.env.stdin = strings.NewReader(" \n")
		if code := w.run(t, "login"); code != exitFailed {
			t.Errorf("exit %d, want %d", code, exitFailed)
		}
		if w.dialer.spawned() != 0 {
			t.Error("connected without input")
		}
	})
}

// TestLoginInvalid checks the refused credentials: told in the user's
// words, and nowhere in the output or the log.
func TestLoginInvalid(t *testing.T) {
	logged := logAtDebug(t)
	d := newDaemon("1.0.0", 7)
	d.answer = func(c *api.Call) *api.Reply {
		if c.Method != api.MethodSignIn {
			return nil
		}
		return &api.Reply{Err: &api.Error{Code: api.CodeInvalidCredentials, Detail: "no SAPISID cookie"}}
	}
	w := newWorld(d)
	cache := withAccountCache(t, w)
	w.env.stdin = strings.NewReader(cookie)
	if code := w.run(t, "login"); code != exitFailed {
		t.Errorf("exit %d, want %d", code, exitFailed)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Errorf("a refused sign-in removed the cache: %v", err)
	}
	for _, want := range []string{locales.CliLoginInvalid(), "no SAPISID cookie"} {
		if !strings.Contains(w.stderr.String(), want) {
			t.Errorf("stderr %q lacks %q", w.stderr, want)
		}
	}
	if !strings.Contains(logged(), "sign-in refused") {
		t.Errorf("log %q", logged())
	}
	noCookie(t, w, logged())
}

// TestLoginWindow checks a sign-in from a terminal: the Desktop's
// sign-in window gets the credentials, which nothing shows.
func TestLoginWindow(t *testing.T) {
	logged := logAtDebug(t)
	d := newDaemon("1.0.0", 7)
	w := newWorld(d)
	cache := withAccountCache(t, w)
	w.env.isTerminal = func() bool { return true }
	w.env.signInWindow = func(_ context.Context, started func()) (string, error) {
		started()
		return cookie, nil
	}
	if code := w.run(t, "login"); code != exitOK {
		t.Fatalf("exit %d; stderr %q", code, w.stderr)
	}
	if got := d.last(t).SignIn.Credentials; got != cookie {
		t.Errorf("sent %d bytes, want the window's", len(got))
	}
	if !strings.Contains(w.stderr.String(), locales.CliLoginWindow()) {
		t.Errorf("stderr %q", w.stderr)
	}
	cacheGone(t, cache)
	noCookie(t, w, logged())
}

func TestLoginWindowFails(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errWindowClosed, locales.CliWhyCanceled()},
		{errNoDesktop, locales.CliLoginNoDesktop()},
		{errWindowFailed, ""},
	} {
		w := newWorld(nil, newDaemon("1.0.0", 7))
		w.env.isTerminal = func() bool { return true }
		w.env.signInWindow = func(context.Context, func()) (string, error) { return "", tc.err }
		if code := w.run(t, "login"); code != exitFailed {
			t.Errorf("%v: exit %d, want %d", tc.err, code, exitFailed)
		}
		if w.dialer.spawned() != 0 {
			t.Errorf("%v: connected without credentials", tc.err)
		}
		if !strings.Contains(w.stderr.String(), tc.want) || tc.want == "" && w.stderr.Len() > 0 {
			t.Errorf("%v: stderr %q, want %q", tc.err, w.stderr, tc.want)
		}
	}
}

// fakeDesktopEnv makes the test binary a Desktop run with --sign-in,
// which writes the variable's value and exits; "fail" fails.
const fakeDesktopEnv = "YTM_FAKE_DESKTOP"

func fakeDesktop(out string) int {
	if len(os.Args) != 2 || os.Args[1] != signInArg {
		fmt.Fprintf(os.Stderr, "args %q\n", os.Args[1:])
		return 2
	}
	if out == "fail" {
		fmt.Fprintln(os.Stderr, "no web view")
		return 1
	}
	fmt.Print(out)
	return 0
}

// runSignInWindow reads the window's credentials from its stdout, and
// tells its closing and its failures apart.
func TestRunSignInWindow(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(desktopEnv, exe)
	for _, tc := range []struct {
		out, want, stderr string
		err               error
	}{
		{out: cookie, want: cookie},
		{out: "", err: errWindowClosed},
		{out: "fail", stderr: "no web view\n", err: errWindowFailed},
	} {
		t.Setenv(fakeDesktopEnv, tc.out)
		var stderr bytes.Buffer
		started := 0
		got, err := runSignInWindow(t.Context(), &stderr, func() { started++ })
		if got != tc.want || !errors.Is(err, tc.err) || started != 1 {
			t.Errorf("%q: got %q, %v, started %d times", tc.out, got, err, started)
		}
		if stderr.String() != tc.stderr {
			t.Errorf("%q: stderr %q, want %q", tc.out, stderr.String(), tc.stderr)
		}
	}
}

func TestDesktopBeside(t *testing.T) {
	dir := filepath.Join("opt", "app")
	for goos, want := range map[string]string{
		"darwin":  filepath.Join("opt", "MacOS", "YT Music Player"),
		"windows": filepath.Join(dir, "YT Music Player.exe"),
		"linux":   filepath.Join(dir, "yt-music-player"),
	} {
		if got := desktopBeside(dir, goos); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

// noCookie fails t when the cookie, or a part of it, is in w's output or
// logged.
func noCookie(t *testing.T, w *world, logged string) {
	t.Helper()
	for name, text := range map[string]string{"stdout": w.stdout.String(), "stderr": w.stderr.String(), "log": logged} {
		if strings.Contains(text, "s3cr3t") {
			t.Errorf("%s holds the cookie: %q", name, text)
		}
	}
}

func TestReadAll(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		err  error
	}{
		{"SID=a\n", "SID=a\n", nil},
		{"12345678", "12345678", nil},
		{"123456789", "", errTooLong},
		{"\n\t", "", errNoInput},
	} {
		got, err := readAll(strings.NewReader(tc.in), 8)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("readAll(%q) = %q, %v; want %q, %v", tc.in, got, err, tc.want, tc.err)
		}
	}
}

func TestLogout(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	w := newWorld(d)
	cache := withAccountCache(t, w)
	if code := w.run(t, "logout"); code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if got, want := w.stdout.String(), locales.NoticeSignedOut()+"\n"; got != want {
		t.Errorf("stdout %q, want %q", got, want)
	}
	cacheGone(t, cache)
}

// withAccountCache gives w a front-ends' cache of the library and likes,
// in a TempDir, and returns its path.
func withAccountCache(t *testing.T, w *world) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "account.json")
	if err := os.WriteFile(path, []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	w.env.paths.AccountCache = path
	return path
}

// cacheGone fails t unless the cache at path was removed: the account it
// kept is no longer signed in.
func cacheGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the account's cache stayed: %v", err)
	}
}
