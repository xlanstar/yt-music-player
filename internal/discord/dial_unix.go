//go:build !windows

package discord

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
)

// maxSockets is how many Discords (stable, PTB, Canary) number their
// sockets, from 0.
const maxSockets = 10

func dial(ctx context.Context) (conn, error) {
	var d net.Dialer
	for _, dir := range socketDirs(runtime.GOOS, os.Getenv) {
		for n := range maxSockets {
			c, err := d.DialContext(ctx, "unix", filepath.Join(dir, "discord-ipc-"+strconv.Itoa(n)))
			if err == nil {
				return c, nil
			}
		}
	}
	return nil, errNotRunning
}

// socketDirs are where Discord puts its socket: in the first of these
// variables that its own environment sets, which may not be ours; Flatpak
// and Snap, on Linux, in a folder of their own there.
func socketDirs(goos string, getenv func(string) string) []string {
	var dirs []string
	add := func(dir string) {
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, base := range []string{getenv("XDG_RUNTIME_DIR"), getenv("TMPDIR"), getenv("TMP"), getenv("TEMP"), "/tmp"} {
		if base == "" {
			continue
		}
		base = filepath.Clean(base)
		add(base)
		if goos == "linux" {
			add(filepath.Join(base, "app", "com.discordapp.Discord"))
			add(filepath.Join(base, "snap.discord"))
		}
	}
	return dirs
}
