package main

import (
	"bytes"
	"embed"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Lucide icons, fetched by scripts/fetch-lucide-icons.sh. mygo.json ships
// the directory too (resources), for Lucide's LICENSE.
//
//go:embed icons/*.svg
var iconFiles embed.FS

func iconData(name string) []byte {
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return data
}

func mustIcon(name string) *ui.SVG { return ui.MustParseSVG(iconData(name)) }

// mustFilledIcon fills a Lucide outline, keeping its stroke for the
// rounded corners: outlined play buttons read poorly at small sizes, and
// Lucide has no filled set.
func mustFilledIcon(name string) *ui.SVG {
	none, fill := []byte(`fill="none"`), []byte(`fill="currentColor"`)
	data := iconData(name)
	if !bytes.Contains(data, none) {
		panic("icon " + name + ": no fill=\"none\" to fill")
	}
	return ui.MustParseSVG(bytes.Replace(data, none, fill, 1))
}

var (
	icHome         = mustIcon("house")
	icCompass      = mustIcon("compass")
	icLibrary      = mustIcon("library")
	icSearch       = mustIcon("search")
	icPlay         = mustFilledIcon("play")
	icPause        = mustFilledIcon("pause")
	icSkipBack     = mustFilledIcon("skip-back")
	icSkipForward  = mustFilledIcon("skip-forward")
	icShuffle      = mustIcon("shuffle")
	icRepeat       = mustIcon("repeat")
	icRepeatOne    = mustIcon("repeat-1")
	icHeart        = mustIcon("heart")
	icHeartFilled  = mustFilledIcon("heart")
	icVolume       = mustIcon("volume-2")
	icVolumeMuted  = mustIcon("volume-x")
	icQueue        = mustIcon("list-music")
	icListPlus     = mustIcon("list-plus")
	icListStart    = mustIcon("list-start")
	icListX        = mustIcon("list-x")
	icLyrics       = mustIcon("message-circle-text")
	icChevronDown  = mustIcon("chevron-down")
	icChevronLeft  = mustIcon("chevron-left")
	icChevronRight = mustIcon("chevron-right")
	icPlus         = mustIcon("plus")
	icMore         = mustIcon("ellipsis")
	icExpand       = mustIcon("maximize-2")
	icPanel        = mustIcon("panel-right")
	icBell         = mustIcon("bell")
	icClock        = mustIcon("clock")
	icDownload     = mustIcon("download")
	icClose        = mustIcon("x")
	icSparkles     = mustIcon("sparkles")
	icTrending     = mustIcon("trending-up")
	icGrid         = mustIcon("layout-grid")
	icDisc         = mustIcon("disc")
	icMicVocal     = mustIcon("mic-vocal")
	icRadio        = mustIcon("radio")
	icPalette      = mustIcon("palette")
	icRefresh      = mustIcon("refresh-cw")
	icAlert        = mustIcon("triangle-alert")
	icUnplug       = mustIcon("unplug")
)

// menuIconSet is the drawn menus' icons, as templates: an item's text
// color tints them, Danger's too.
type menuIconSet struct {
	playNext, enqueue, album, artist, like, liked, remove, add ui.MenuIcon
}

// menuIcons draws them once, as the first menu opens: drawing them at
// start would slow every launch for a menu that may never open.
var menuIcons = sync.OnceValue(func() *menuIconSet {
	icon := func(s *ui.SVG) ui.MenuIcon {
		ic, err := mygo.NewMenuIconSVG(s, true)
		if err != nil {
			panic(err)
		}
		return ic
	}
	return &menuIconSet{
		playNext: icon(icListStart), enqueue: icon(icListPlus), album: icon(icDisc), artist: icon(icMicVocal),
		like: icon(icHeart), liked: icon(icHeartFilled), remove: icon(icClose), add: icon(icPlus),
	}
})
