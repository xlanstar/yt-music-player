package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

var (
	// errNoDesktop: no Desktop beside ytm to sign in with.
	errNoDesktop = errors.New("ytm: no YT Music Player to sign in with")
	// errWindowFailed: the Desktop could not show the window, and said why.
	errWindowFailed = errors.New("ytm: the sign-in window failed")
)

// The Desktop's executable, as `mygo build` names it after mygo.json's
// name and, on Linux, its slug; signInArg is its sign-in mode
// (cmd/desktop, runSignIn).
const (
	desktopName  = "YT Music Player"
	desktopSlug  = "yt-music-player"
	desktopEnv   = "YT_DESKTOP_PATH"
	signInArg    = "--sign-in"
	maxSignInLog = 4 << 10
)

// runSignInWindow runs the Desktop's sign-in window and returns the
// credentials it writes, through a pipe only the two processes hold.
// started runs once the Desktop does.
func runSignInWindow(ctx context.Context, stderr io.Writer, started func()) (string, error) {
	path, err := findDesktop()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, signInArg) //nolint:gosec // G204: the Desktop installed beside ytm
	// MyGo's own logging goes there too: told only when the window failed.
	var why bytes.Buffer
	cmd.Stderr = &limitWriter{w: &why, n: maxSignInLog}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("ytm: the sign-in window: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("ytm: the sign-in window: %w", err)
	}
	started()
	credentials, readErr := readAll(out, maxCredentials)
	if readErr != nil && !errors.Is(readErr, errNoInput) {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case readErr != nil && !errors.Is(readErr, errNoInput):
		return "", readErr
	case waitErr != nil && why.Len() > 0:
		_, _ = why.WriteTo(stderr)
		return "", fmt.Errorf("%w: %w", errWindowFailed, waitErr)
	case waitErr != nil:
		return "", fmt.Errorf("ytm: the sign-in window: %w", waitErr)
	case readErr != nil:
		return "", errWindowClosed
	}
	return credentials, nil
}

// findDesktop returns the Desktop's path: $YT_DESKTOP_PATH, else the one
// shipped with this ytm.
func findDesktop() (string, error) {
	if path := os.Getenv(desktopEnv); path != "" {
		return path, nil
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", errNoDesktop, err)
	}
	path := desktopBeside(filepath.Dir(exe), runtime.GOOS)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", errNoDesktop
	}
	return path, nil
}

// desktopBeside is where the Desktop ships beside a ytm in dir
// (docs/release.md#the-helpers).
func desktopBeside(dir, goos string) string {
	switch goos {
	case "darwin":
		// ytm is in Contents/Resources.
		return filepath.Join(dir, "..", "MacOS", desktopName)
	case "windows":
		return filepath.Join(dir, desktopName+".exe")
	}
	return filepath.Join(dir, desktopSlug)
}

// limitWriter keeps the first n bytes written to w and drops the rest.
type limitWriter struct {
	w io.Writer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		kept := p[:min(len(p), l.n)]
		l.n -= len(kept)
		if _, err := l.w.Write(kept); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}
