package main

import "testing"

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
	wantMenu(t, tt, "Go to album", like, "Add to playlist")
	chooseMenuItem(t, tt, "Go to album")
	wantPath(t, a, albumPath(s.AlbumID))
}
