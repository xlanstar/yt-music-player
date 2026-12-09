package main

import (
	"strconv"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/theme"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// sideZoneWidth is the width of each player bar side; equal widths keep the
// transport centered on the window.
const sideZoneWidth = 300

// What one arrow press moves: the position in seconds, the volume from 0 to 1.
const (
	seekStep   = 5
	volumeStep = 0.05
)

func (a *app) playerBar(c *ui.Context) {
	bar := ui.Row(c).Height(th.Layout.Player).Shrink(0).Padding(0, th.Space(6), 0, th.Space(5)).Gap(th.Space(4)).
		AlignItems(ui.Center)
	// On top, the bar is the title bar: it drags the window, and its side
	// zones keep clear of the window controls.
	onTop := th.Layout.PlayerBar == theme.Top
	if onTop {
		bar.DragWindow()
	}
	bar.Children(func() {
		song := a.currentSong()
		a.songZone(c, song, onTop)
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MaxWidth(640).Gap(th.Space(1)).AlignItems(ui.Center).Children(func() {
				a.transport(c)
				a.seekRow(c, song)
			})
		})
		a.volumeZone(c, onTop)
	})
}

func (a *app) songZone(c *ui.Context, song catalog.Song, onTop bool) {
	zone := ui.Row(c).Width(sideZoneWidth).Shrink(0).Gap(th.Space(3.5)).AlignItems(ui.Center)
	if onTop {
		zone.Padding(0, 0, 0, c.TitleBar().Left)
	}
	zone.Children(func() {
		art := ui.ButtonBase(c.Key("np-art")).Radius(th.Radius.Small).Label(locales.NowPlaying()).
			Tooltip(locales.ShowCoverView()).Cursor(ui.CursorPointer).KeepFocus().Disabled(song.ID == "").Bind(&a.full.openers[fullCover])
		art.Children(func() { barArt(c, song.Art) })
		if art.Clicked() {
			a.enterFull(fullCover, a.full.openers[fullCover].Focused(c))
		}
		ui.Column(c).Shrink(1).MinWidth(0).Gap(th.Space(1)).Children(func() {
			ui.Text(c, song.Title).FontSize(th.Type.Title).FontWeight(600).SingleLine()
			ui.Text(c, song.Artist).FontSize(th.Type.Sub).TextColor(th.Color.Muted).SingleLine()
		})
		a.likeButton(c, song.ID, btnBar)
	})
}

func (a *app) seekRow(c *ui.Context, song catalog.Song) {
	ui.Row(c).FillWidth().Gap(th.Space(2)).AlignItems(ui.Center).Children(func() {
		length := a.mirror.State().Duration
		if length <= 0 {
			length = float64(song.Seconds)
		}
		pos := &a.bar.pos
		if pos.sync(a.position(c), a.mirror.StateGen()) {
			a.client.Seek(pos.v)
		}
		ui.Text(c, clock(int(pos.v))).FontSize(th.Type.Time).TextColor(th.Color.Muted).FontFeatures("tnum").
			Width(40).TextAlign(ui.End)
		spoken := a.bar.seekValue(int(pos.v), int(length))
		// At least a second, so the bar never divides by zero.
		seek := seekBar(c, &a.bar.seekPaint, "seek", &pos.v, max(length, 1), locales.Seek(), spoken, seekStep).Grow(1)
		pos.release(seek)
		ui.Text(c, clock(int(length))).FontSize(th.Type.Time).TextColor(th.Color.Muted).FontFeatures("tnum").Width(40)
	})
}

func (a *app) volumeZone(c *ui.Context, onTop bool) {
	zone := ui.Row(c).Width(sideZoneWidth).Shrink(0).Gap(th.Space(1)).Justify(ui.End).AlignItems(ui.Center)
	if onTop {
		zone.Padding(0, c.TitleBar().Right, 0, 0)
	}
	zone.Children(func() {
		// The volume slider stays out of the focus group, which would take
		// its arrow keys.
		ui.Row(c).Gap(th.Space(1)).AlignItems(ui.Center).FocusGroup(ui.Horizontal).Children(func() {
			// Show queue, not Queue, which names the sidebar's page.
			if th.Layout.PanelSide != theme.Hidden {
				a.panelButton(c, "queue", icQueue, locales.ShowQueue(), tabQueue)
				a.panelButton(c, "lyrics", icLyrics, locales.Lyrics(), tabLyrics)
			} else {
				if iconButton(c, "queue", icQueue, locales.ShowQueue(), btnChrome, iconOpts{isOn: a.onPath(pathQueue)}).Clicked() {
					a.showQueue()
				}
				// Without the panel, the lyrics fill the window.
				a.lyricsViewButton(c, "lyrics", icLyrics, locales.Lyrics())
			}
			a.muteButton(c)
		})
		a.volumeSlider(c)
	})
}

func (a *app) muteButton(c *ui.Context) {
	st := a.mirror.State()
	silent := st.Muted || st.Volume == 0
	mute := iconOpts{isToggle: true, isChecked: silent}
	muteIcon := icVolume
	if silent {
		muteIcon, mute.tip = icVolumeMuted, locales.Unmute()
	}
	if iconButton(c, "mute", muteIcon, locales.Mute(), btnChrome, mute).Clicked() {
		a.client.ToggleMute()
	}
}

func (a *app) volumeSlider(c *ui.Context) {
	vol := &a.bar.volume
	// The daemon unmutes as the volume moves.
	if vol.sync(a.mirror.State().Volume, a.mirror.StateGen()) {
		a.client.SetVolume(vol.v)
	}
	spoken := percent(int(vol.v*100 + 0.5))
	volume := seekBar(c, &a.bar.volumePaint, "volume", &vol.v, 1, locales.Volume(), spoken, volumeStep).Width(112)
	vol.release(volume)
	if a.mirror.State().Muted {
		volume.Opacity(0.4)
	}
}

// panelButton shows the panel at tab, or hides it when tab already shows,
// so the lyrics and queue buttons switch tabs rather than fight.
func (a *app) panelButton(c *ui.Context, key any, icon *ui.SVG, label string, tab int) {
	open := a.panel.isShown && a.panel.tab == tab
	if iconButton(c, key, icon, label, btnChrome, iconOpts{isOn: open, isToggle: true, isChecked: open}).Clicked() {
		a.panel.isShown, a.panel.tab = !open, tab
	}
}

// showQueue shows the queue in the panel, or on its page in a layout
// without the panel.
func (a *app) showQueue() {
	if th.Layout.PanelSide == theme.Hidden {
		if !a.onPath(pathQueue) {
			a.router.Push(pathQueue)
		}
		return
	}
	a.panel.isShown, a.panel.tab = true, tabQueue
}

func barArt(c *ui.Context, art catalog.Art) {
	coverArt(c, art, 56, th.Radius.Small).Shadow(0, 4, 14, 0, th.Color.Shadow.Alpha(0.5))
}

// heroArt is the song playing's cover at its largest: the panel's, Cover
// view's.
func heroArt(c *ui.Context, art catalog.Art, side float32) {
	coverArt(c, art, side, th.Radius.Large).Shadow(0, 24, 50, -10, coverOf(art).from.Alpha(0.5))
}

// barText caches the player bar's and the panel's strings and closures
// until their inputs change: they build every frame, and a frame that
// changes none of them must allocate nothing.
type barText struct {
	seek                   kept[[2]int, string] // by position and length
	from                   kept[string, string] // by album
	seekPaint, volumePaint seekPaint
	// pos and volume are the sliders' values.
	pos, volume held
}

// seekValue is the seek bar's value as screen readers say it.
func (b *barText) seekValue(pos, length int) string {
	if b.seek.stale([2]int{pos, length}) {
		b.seek.v = seekValue.say2(clock(pos), clock(length))
	}
	return b.seek.v
}

// percents caches percent's results so the volume allocates nothing.
var percents [101]string

func percent(n int) string {
	if n < 0 || n >= len(percents) {
		return strconv.Itoa(n) + "%"
	}
	if percents[n] == "" {
		percents[n] = strconv.Itoa(n) + "%"
	}
	return percents[n]
}

func (a *app) transport(c *ui.Context) {
	ui.Row(c).Gap(th.Space(3.5)).AlignItems(ui.Center).FocusGroup(ui.Horizontal).Children(func() {
		a.shuffleButton(c, btnBar)
		prev := iconOpts{fg: th.Color.Text, keys: hints.prev}
		if iconButton(c, "prev", icSkipBack, locales.Previous(), btnSkip, prev).Clicked() {
			a.client.Prev()
		}
		a.playButton(c)
		next := iconOpts{fg: th.Color.Text, keys: hints.next}
		if iconButton(c, "next", icSkipForward, locales.Next(), btnSkip, next).Clicked() {
			a.client.Next()
		}
		a.repeatButton(c)
	})
}

func (a *app) playButton(c *ui.Context) {
	icon, label := icPlay, locales.Play()
	if a.isPlaying() {
		icon, label = icPause, locales.Pause()
	}
	play := roundPlayButton(c, "play", icon, label, btnPlay, th.Color.Text, th.Color.Base)
	tip(c, play, label, locales.KeySpace())
	if play.Clicked() {
		a.client.Toggle()
	}
}

// repeatButton's label stays Repeat; screen readers read the mode as its
// value.
func (a *app) repeatButton(c *ui.Context) {
	icon, mode, opts := icRepeat, locales.RepeatModeOff(), iconOpts{tip: locales.RepeatOff()}
	repeat := a.mirror.State().Repeat
	switch repeat {
	case api.RepeatAll:
		mode, opts.tip = locales.RepeatModeAll(), locales.RepeatAll()
	case api.RepeatOne:
		icon, mode, opts.tip = icRepeatOne, locales.RepeatModeOne(), locales.RepeatOne()
	}
	opts.isOn = repeat == api.RepeatAll || repeat == api.RepeatOne
	if iconButton(c, "repeat", icon, locales.Repeat(), btnBar, opts).Value(mode).Clicked() {
		a.client.CycleRepeat()
	}
}
