package main

import (
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/session"
	"yt-music-player/internal/theme"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// accountButton shows nothing while the account loads or after it
// failed: the library page reports that.
func (a *app) accountButton(c *ui.Context) {
	if !a.session.IsSignedIn() {
		if a.fetches.Get(session.AccountRes).State != fetchstate.SignedOut {
			return
		}
		a.signInButton(c, "sign-in", pillMedium).Margin(0, 0, 0, th.Space(1.5))
		return
	}
	user, name := a.session.Account(), a.session.DisplayName()
	button := ui.ButtonBase(c.Key("account")).Size(34, 34).Radius(17).Center().MarginLeft(th.Space(1.5)).
		Label(user.Name).Cursor(ui.CursorPointer).KeepFocus()
	tip(c, button, name, "")
	button.Children(func() {
		if user.Photo.IsURL() {
			coverArt(c, user.Photo, 34, 17)
		} else {
			ui.Avatar(c, user.Name, nil).Size(34, 34)
		}
	})
	// Drawn in the window, in the theme, rather than the system's menu.
	button.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(locales.SignedInAs(name)).Disabled(true)
		m.Separator()
		if m.Item(locales.SignOut()).Disabled(a.session.IsSigningOut()).Danger().Chosen() {
			a.session.SignOut()
		}
	}, endMenu)
}

// signInButton opens the sign-in window; it waits while ytmd checks the
// session the window got.
func (a *app) signInButton(c *ui.Context, key string, size pillSize) ui.Element {
	busy := a.session.IsSigningIn()
	label := locales.SignIn()
	if busy {
		label = locales.SigningIn()
	}
	b := pill(c, key, nil, label, pillOpts{style: pillLight, size: size, isDisabled: busy})
	if b.Clicked() {
		a.openSignIn()
		// The toasts telling why it failed are built already.
		if a.signIn.err != nil {
			c.Invalidate()
		}
	}
	return b
}

func (a *app) signedOutPage(c *ui.Context, icon *ui.SVG, title, body string) {
	signIn := func() { a.signInButton(c, "sign-in-page", pillLarge).MarginTop(th.Space(3)) }
	scrollPage(c, func() { message(c, icon, title, body, 1, signIn) })
}

// likedPage shows likes and unlikes since the fetch at once.
func (a *app) likedPage(c *ui.Context, width float32) {
	switch fetch := a.feedState(session.LikedRes); fetch.State {
	case fetchstate.SignedOut:
		a.signedOutPage(
			c,
			icHeart,
			locales.LikesSignInTitle(),
			locales.LikesSignInDetail(),
		)
	case fetchstate.Failed:
		loadFailed(c, locales.LikesFailed(), fetch.Err, func() { a.session.Retry(session.LikedRes) })
	case fetchstate.Loading:
		collectionSkeleton(c, width, locales.AutoPlaylist())
	default:
		a.collectionPage(c, width, a.likedCollection())
	}
}

// libraryState reports whether it showed a signed-out, failed or loading
// state.
func (a *app) libraryState(c *ui.Context, width float32, header func()) bool {
	switch fetch := a.feedState(session.LibraryRes); fetch.State {
	case fetchstate.SignedOut:
		a.signedOutPage(
			c,
			icLibrary,
			locales.LibrarySignInTitle(),
			locales.LibrarySignInDetail(),
		)
	case fetchstate.Failed:
		loadFailed(c, locales.LibraryFailed(), fetch.Err, func() { a.session.Retry(session.LibraryRes) })
	case fetchstate.Loading:
		librarySkeleton(c, width, header)
	default:
		return false
	}
	return true
}

func librarySkeleton(c *ui.Context, width float32, header func()) {
	cols, gap := libraryColumns(width), libraryGap()
	cell := (width - gap*float32(cols-1)) / float32(cols)
	ui.Column(c).Grow(1).Padding(th.Space(1), th.Layout.Page-rowBleed, th.Space(12)).Children(func() {
		header()
		ui.Column(c).Padding(0, rowBleed).Gap(th.Space(3.5)).Children(func() {
			loadingStatus(c)
			ui.Grid(c).Columns(cols).GapX(gap).Children(func() {
				for range cols {
					boneCard(c, 0, cell, 0.45)
				}
			})
		})
	})
}

var toastMotion = ui.ElementTransition{Enter: &ui.Motion{Y: 8}, Exit: &ui.Motion{}}

// toasts draws the window's toasts in the theme's look, above a bottom
// player bar, whose controls MyGo's default placement would cover.
func toasts(c *ui.Context) {
	t := c.Theme()
	ty, col := &th.Type, &th.Color
	bottom := th.Layout.Player + th.Layout.Gutter
	if th.Layout.PlayerBar == theme.Top {
		bottom = th.Space(6)
	}
	ui.ToastViewportBase(c, func(viewport ui.Element, list []ui.Toast) {
		viewport.PaddingBottom(bottom).AlignItems(ui.Center).Gap(th.Space(2))
		for _, item := range list {
			toast := ui.ToastBase(c, item)
			toast.Root.Row().AlignItems(ui.Center).Gap(th.Space(4)).
				Padding(th.Space(2.5), th.Space(3), th.Space(2.5), th.Space(4)).
				Radius(th.Radius.Control).MaxWidth(560).
				Background(t.Inverse).TextColor(t.InverseText).Shadow(0, 8, 24, 0, col.Shadow.Alpha(0.4)).
				Transition(toastMotion)
			toast.Root.Children(func() {
				ui.Column(c).Shrink(1).Gap(th.Space(0.5)).Children(func() {
					ui.Text(c, item.Title).FontSize(ty.Label).FontWeight(600)
					if item.Description != "" {
						ui.Text(c, item.Description).FontSize(ty.Sub).TextColor(col.Muted).MaxLines(3)
					}
				})
				if item.Action != "" {
					action := toast.ActionButton().Padding(th.Space(1.5), th.Space(2.5)).
						Radius(th.Radius.Small).Cursor(ui.CursorPointer)
					if action.Hovered() {
						action.Background(col.GhostHover)
					}
					action.Children(func() {
						ui.Text(c, item.Action).FontSize(ty.Detail).FontWeight(600).
							TextColor(col.Accent.Mix(col.Text, 0.35))
					})
				}
				closeButton := toast.CloseButton().Size(28, 28).Radius(14).Center().
					Label(locales.Dismiss()).Cursor(ui.CursorPointer)
				closeButton.Children(func() { ui.Icon(c, icClose).Size(14, 14).TextColor(th.Color.Muted) })
			})
		}
	})
}
