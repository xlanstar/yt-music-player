package main

import (
	"testing"
	"yt-music-player/internal/catalog"

	"github.com/egoist/mygo/ui"
)

// The view follows the app's language as it changes, the text it keeps
// between builds too.
func TestLanguageChanges(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	wantTexts(t, tt, "Home", "Liked music", "Paper Moons by Ivy Calder")

	for _, tc := range []struct {
		lang string
		// The sidebar and the player bar are said anew; the sidebar's Liked
		// music and the rows' names are kept between builds.
		texts []string
		row   string
	}{
		{"zh-Hant", []string{"首頁", "探索", "媒體庫", "喜歡的音樂", "自動播放清單", "播放進度"}, "Ivy Calder 的〈Paper Moons〉"},
		{"zh-Hans", []string{"首页", "探索", "媒体库", "赞过的歌曲", "自动播放列表", "播放进度"}, "Ivy Calder 的《Paper Moons》"},
		{"ja", []string{"ホーム", "探索", "ライブラリ", "高く評価した曲", "自動プレイリスト", "再生位置"}, "Ivy Calder の「Paper Moons」"},
	} {
		inLanguage(t, tc.lang)
		tt.Frame()
		wantTexts(t, tt, tc.texts...)
		for _, english := range []string{"Home", "Liked music", "Auto playlist", "Seek"} {
			if tt.HasText(english) {
				t.Errorf("%q still shows in %s", english, tc.lang)
			}
		}
		if !tt.HasText(tc.row) {
			t.Errorf("rows kept their names from before %s, texts %q", tc.lang, tt.Texts())
		}
	}
}

// YouTube Music is asked in the app's language, and again once it changes:
// what shows and the library at once, the rest when it next shows.
func TestMusicFollowsTheLanguage(t *testing.T) {
	inLanguage(t, "zh-Hant")
	src, a, q, tt := signedInApp(t)
	click(t, tt, "媒體庫")
	click(t, tt, "專輯")

	testLocale = "ja"
	calls := src.Take(t, tt.Frame, "library", "playlist LM")
	for name, call := range calls {
		if got := catalog.Language(call.Ctx); got != "ja" {
			t.Errorf("%s asked in %q", name, got)
		}
	}
	calls["library"].Reply <- reply{Library: catalog.Library{Albums: []catalog.Album{{ID: "far", Title: "遠い信号", Artist: "Nova Static"}}}}
	calls["playlist LM"].Reply <- reply{Playlist: adaLikes}
	settleLoads(t, tt, a, q)
	if !tt.HasText("遠い信号") {
		t.Errorf("the library stayed as it was, texts %q", tt.Texts())
	}

	clickAccess(t, tt, ui.RoleButton, "ホーム")
	home := src.Next(t, tt.Frame, "home", "")
	if got := catalog.Language(home.Ctx); got != "ja" {
		t.Errorf("Home asked in %q", got)
	}
	answer(t, tt, q, home, reply{Home: remoteHome()})
}
