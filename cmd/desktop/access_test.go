package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// songButton is the box of a song row's button, which the row's name
// shares: Find would return the row's.
func songButton(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	b, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("no button %q in %q", label, tt.Texts())
	}
	return b.Bounds
}

// The Queue tells screen readers its name, each song's place and name,
// and which song plays. MyGo counts the header, row 0, among the rows.
func TestQueueTellsScreenReaders(t *testing.T) {
	a, tt := queueApp(t)
	songs := queued(t, a)
	n := len(songs) + 1
	if list, ok := tt.AccessByRole(ui.RoleList, "Queue"); !ok || list.SetSize != n {
		t.Errorf("list %+v, found %v, want %d rows", list, ok, n)
	}
	for i, s := range songs[:3] {
		item, ok := tt.AccessByRole(ui.RoleListItem, rowLabel(s))
		if !ok || item.PosInSet != i+2 || item.SetSize != n {
			t.Errorf("song %d: %+v, found %v", i, item, ok)
		}
	}
	current, _ := tt.AccessByRole(ui.RoleButton, rowLabel(songs[0]))
	next, _ := tt.AccessByRole(ui.RoleButton, rowLabel(songs[1]))
	if current.Current != ui.CurrentItem || next.Current != ui.CurrentNone {
		t.Errorf("playing %+v, next %+v", current, next)
	}
	// The current song moves.
	a.client.Play([]string{songs[1].ID}, 0, nil)
	settled(t, a)
	frames(tt, 3)
	current, _ = tt.AccessByRole(ui.RoleButton, rowLabel(songs[1]))
	was, _ := tt.AccessByRole(ui.RoleButton, rowLabel(songs[0]))
	if current.Current != ui.CurrentItem || was.Current != ui.CurrentNone {
		t.Errorf("playing %+v, was %+v", current, was)
	}
}

func TestPlaylistTellsScreenReaders(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	pl := a.cat.Playlists[0]
	a.router.Push(playlistPath(pl.ID))
	frames(tt, 3)
	songs := a.cat.SongsByID(pl.Songs)
	n := len(songs) + 1
	if list, ok := tt.AccessByRole(ui.RoleList, pl.Name); !ok || list.SetSize != n {
		t.Errorf("list %+v, found %v, want %d rows", list, ok, n)
	}
	second, ok := tt.AccessByRole(ui.RoleListItem, rowLabel(songs[1]))
	if !ok || second.PosInSet != 3 || second.SetSize != n {
		t.Errorf("second song %+v, found %v", second, ok)
	}
	// The row is no group of its own: the list item holds the button.
	for _, e := range tt.AccessAll() {
		if e.Role == ui.RoleGroup && e.Name == rowLabel(songs[1]) {
			t.Errorf("the row is a group: %+v", e)
		}
	}
}
