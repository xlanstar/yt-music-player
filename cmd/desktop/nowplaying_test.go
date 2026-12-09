package main

import (
	"testing"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
)

// The panel's More goes to the current song's album.
func TestNowPlayingMenuGoesToAlbum(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	frames(tt, 2)
	s := a.currentSong()
	if s.AlbumID == "" {
		t.Fatalf("current song %+v has no album", s)
	}
	click(t, tt, "More")
	like := "Like"
	if a.session.IsLiked(s.ID) {
		like = "Unlike"
	}
	wantMenu(t, tt, "Go to album", like)
	chooseMenuItem(t, tt, "Go to album")
	wantPath(t, a, albumPath(s.AlbumID))
}

// The Lyrics tab fetches the current song's lyrics through ytmd.
func TestLyricsTabFetches(t *testing.T) {
	a, q := testApp(t)
	tt := newTester(a)
	settleLoads(t, tt, a, q)
	id := a.currentID()
	if a.fetches.Get(loader.LyricsRes(id)).State != fetchstate.Idle {
		t.Fatal("lyrics fetched before the Lyrics tab showed")
	}
	click(t, tt, "Lyrics")
	settleLoads(t, tt, a, q)
	if got := a.fetches.Get(loader.LyricsRes(id)); got.State != fetchstate.Loaded {
		t.Fatalf("lyrics of %s: %+v", id, got)
	}
	if !tt.HasText(a.cat.Lyrics(id).Lines[1].Text) {
		t.Errorf("lyrics of %s not shown: %q", id, tt.Texts())
	}
}
