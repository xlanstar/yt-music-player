package main

import (
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// newPlaylistState is the New playlist dialog's: the song it was opened
// for, if any, the name typed and the privacy chosen (privacyChoices'
// index), Private at first, as on YouTube Music.
type newPlaylistState struct {
	song    catalog.Song
	name    string
	field   ui.Handle
	privacy int
	isOpen  bool
}

var privacyChoices = [...]struct {
	privacy catalog.Privacy
	label   func() string
}{
	{catalog.PrivacyPrivate, locales.PrivacyPrivate},
	{catalog.PrivacyUnlisted, locales.PrivacyUnlisted},
	{catalog.PrivacyPublic, locales.PrivacyPublic},
}

// playlistMenu is Add to playlist in s's menu, signed in: New playlist…,
// then the library's playlists of the account's own.
func (a *app) playlistMenu(m *ui.Menu, s *catalog.Song) {
	if !a.session.IsSignedIn() || s.ID == "" {
		return
	}
	icons := menuIcons()
	m.Submenu(locales.AddToPlaylist(), func(sub *ui.Menu) {
		sub.MaxWidth(320)
		if sub.Item(locales.NewPlaylistItem()).ID("new-playlist").Icon(icons.add).Chosen() {
			a.newPlaylist = newPlaylistState{song: *s, isOpen: true}
		}
		own := a.ownPlaylists()
		if len(own) > 0 {
			sub.Separator()
		}
		for i := range own {
			if sub.Item(own[i].Name).ID(own[i].ID).Chosen() {
				a.session.AddToPlaylist(own[i].ID, s.ID)
			}
		}
	}).ID("add-to-playlist").Icon(icons.add)
}

// ownPlaylists are the library's playlists of the account's own, which
// songs may be added to.
func (a *app) ownPlaylists() []catalog.Playlist {
	m := &a.memo.ownPlaylists
	if m.stale(a.cat.Gen()) {
		m.v = nil
		for _, pl := range a.cat.LibraryPlaylists() {
			if pl.Editable {
				m.v = append(m.v, pl)
			}
		}
	}
	return m.v
}

// removeFromPlaylistItem takes s, the table's song at index, out of the
// playlist shown, if the account's own and its entry known: the library
// says a playlist the account's before its page brings the entries.
func (a *app) removeFromPlaylistItem(m *ui.Menu, s *catalog.Song, index int) {
	res := resourceAt(a.router.Location())
	if res.Kind != fetchstate.Playlist || !a.session.IsSignedIn() {
		return
	}
	if pl, ok := a.cat.Playlist(res.ID); !ok || !pl.Editable || index >= len(pl.EntryIDs) {
		return
	}
	m.Separator()
	if m.Item(locales.RemoveFromPlaylist()).ID("remove-from-playlist").Icon(menuIcons().remove).Danger().Chosen() {
		a.session.RemoveFromPlaylist(res.ID, s.ID, index)
	}
}

// newPlaylistSheet makes a playlist holding the song it was opened for, if any;
// it builds only while open, as appearanceSheet does.
func (a *app) newPlaylistSheet(c *ui.Context) {
	st := &a.newPlaylist
	if !st.isOpen {
		return
	}
	ty, col := &th.Type, &th.Color
	ui.DialogBase(c, &st.isOpen, func(back, panel ui.Element) {
		sheetFrame(back, panel, 440, locales.NewPlaylist()).Gap(th.Space(6))
		intro := ""
		if st.song.ID != "" {
			intro = locales.NewPlaylistIntro(st.song.Title)
		}
		sheetHeader(c, locales.NewPlaylist(), intro)
		isSubmitted := false
		ui.Column(c).Gap(th.Space(3)).Children(func() {
			eyebrow(c, locales.PlaylistName())
			box := ui.Row(c).Height(40).Padding(0, th.Space(4)).Radius(th.Radius.Control).AlignItems(ui.Center).
				Cursor(ui.CursorText)
			if st.field.Focused(c) {
				// The input draws no focus ring, so the box does; the padding
				// shrinks by the wider border.
				box.Background(col.Hover).Border(2, col.Focus).Padding(0, th.Space(4)-1)
			} else {
				box.Background(col.Field).Border(1, col.Line)
			}
			box.Children(func() {
				input := ui.TextInputBase(c.Key("playlist-name"), &st.name).Grow(1).FontSize(ty.Title).
					Label(locales.PlaylistName()).FocusRing(false).Bind(&st.field).AutoFocus()
				isSubmitted = input.Submitted()
			})
		})
		ui.Column(c).Gap(th.Space(3)).Children(func() {
			eyebrow(c, locales.PlaylistPrivacy())
			seg := ui.SegmentedBase(c.Key("privacy"), &st.privacy, len(privacyChoices))
			seg.Track.Gap(th.Space(1.5)).Label(locales.PlaylistPrivacy()).Children(func() {
				for i := range privacyChoices {
					chip(c, seg.Segment(i), privacyChoices[i].label(), i == st.privacy)
				}
			})
		})
		isBlank := strings.TrimSpace(st.name) == ""
		ui.Row(c).Justify(ui.End).Gap(th.Space(2.5)).Children(func() {
			if pill(c, "cancel-playlist", nil, locales.Cancel(), pillOpts{style: pillGhost}).Clicked() {
				st.isOpen = false
			}
			create := pill(c, "create-playlist", nil, locales.CreatePlaylist(), pillOpts{style: pillLight, isDisabled: isBlank})
			if (create.Clicked() || isSubmitted) && !isBlank {
				a.session.CreatePlaylist(st.name, privacyChoices[st.privacy].privacy, st.song.ID)
				st.isOpen = false
			}
		})
	})
}
