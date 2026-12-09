package main

import (
	"strings"
	"testing"
	"yt-music-player/internal/auth"

	"github.com/egoist/mygo"
)

// What the sign-in window gets is what ytmd's sign-in reads.
func TestSignInCredentials(t *testing.T) {
	cookies := []mygo.Cookie{
		{Name: "SID", Value: "sid", Domain: ".youtube.com"},
		{Name: "SAPISID", Value: "sapisid/1", Domain: ".youtube.com"},
		{Name: "SID", Value: "other", Domain: "music.youtube.com"},
		{Name: "LOGIN_INFO", Value: "AFmmF2s:QUQ3", Domain: ".youtube.com"},
	}
	cfg := ytConfig{VisitorData: "CgtWaXNpdG9y", DataSyncID: "brand||user", SessionIndex: "0"}
	got := signInCredentials(cookies, cfg)
	c, err := auth.Parse(got)
	if err != nil {
		t.Fatalf("auth.Parse(%q): %v", got, err)
	}
	secret := c.Secret()
	for _, want := range []string{
		"Cookie: SID=sid; SAPISID=sapisid/1; LOGIN_INFO=AFmmF2s:QUQ3\n",
		"X-Goog-AuthUser: 0\n", "X-Goog-Visitor-Id: CgtWaXNpdG9y\n", "On-Behalf-Of-User: brand\n",
	} {
		if !strings.Contains(secret, want) {
			t.Errorf("credentials %q lack %q", secret, want)
		}
	}
	if c.OnBehalfOfUser() != "brand" {
		t.Errorf("on behalf of %q", c.OnBehalfOfUser())
	}
}

func TestOnBehalfOfUser(t *testing.T) {
	for in, want := range map[string]string{
		"page||user": "page", "user||": "user", "||user": "user", "user\n": "user", "": "",
	} {
		if got := onBehalfOfUser(in); got != want {
			t.Errorf("onBehalfOfUser(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsSignedIn(t *testing.T) {
	for _, tc := range []struct {
		cookies []mygo.Cookie
		want    bool
	}{
		{nil, false},
		{[]mygo.Cookie{{Name: "SID", Value: "x"}, {Name: "LOGIN_INFO", Value: "x"}}, false},
		{[]mygo.Cookie{{Name: "SAPISID", Value: ""}}, false},
		{[]mygo.Cookie{{Name: "SAPISID", Value: "x"}}, true},
		{[]mygo.Cookie{{Name: "__Secure-3PAPISID", Value: "x"}}, true},
	} {
		if got := isSignedIn(tc.cookies); got != tc.want {
			t.Errorf("isSignedIn(%v) = %v", tc.cookies, got)
		}
	}
}

// The window keeps Google's and YouTube's pages; the user's links to
// others go to the browser.
func TestIsGoogleURL(t *testing.T) {
	for url, want := range map[string]bool{
		"https://accounts.google.com/ServiceLogin":    true,
		"https://music.youtube.com/":                  true,
		"https://accounts.youtube.com/SetSID":         true,
		"https://www.google.com.tw/":                  true,
		"https://google.co.uk/":                       true,
		"https://www.google.de/":                      true,
		"https://ssl.gstatic.com/x.js":                true,
		"https://lh3.googleusercontent.com/a":         true,
		"http://accounts.google.com/":                 false,
		"https://google.evil.com/":                    false,
		"https://notgoogle.com/":                      false,
		"https://evil.com/?continue=youtube.com":      false,
		"https://accounts.google.com.evil.example/":   false,
		"https://support.google.com/accounts/answer/": true,
		"mailto:a@google.com":                         false,
		"https://youtube.com.evil.com/":               false,
	} {
		if got := isGoogleURL(url); got != want {
			t.Errorf("isGoogleURL(%q) = %v", url, got)
		}
	}
	if !isMusicURL("https://music.youtube.com/library") || isMusicURL("https://www.youtube.com/") {
		t.Error("isMusicURL")
	}
}
