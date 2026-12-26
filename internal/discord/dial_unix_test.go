//go:build !windows

package discord

import (
	"slices"
	"testing"
)

func TestSocketDirs(t *testing.T) {
	env := map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000", "TMPDIR": "/var/T/", "TEMP": "/tmp"}
	getenv := func(name string) string { return env[name] }
	for _, tc := range []struct {
		goos string
		want []string
	}{
		{"darwin", []string{"/run/user/1000", "/var/T", "/tmp"}},
		{"linux", []string{
			"/run/user/1000", "/run/user/1000/app/com.discordapp.Discord", "/run/user/1000/snap.discord",
			"/var/T", "/var/T/app/com.discordapp.Discord", "/var/T/snap.discord",
			"/tmp", "/tmp/app/com.discordapp.Discord", "/tmp/snap.discord",
		}},
	} {
		if got := socketDirs(tc.goos, getenv); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.goos, got, tc.want)
		}
	}
}
