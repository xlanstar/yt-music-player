package main

import "testing"

// The view follows the app's language as it changes, the text it keeps
// between builds too.
func TestLanguageChanges(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	wantTexts(t, tt, "Home", "Liked music", "Paper Moons by Ivy Calder")

	for _, tc := range []struct {
		lang string
		// The sidebar, Home's chips and the player bar are said anew; the
		// sidebar's Liked music and the rows' names are kept between builds.
		texts []string
		row   string
	}{
		{"zh-Hant", []string{"首頁", "探索", "媒體庫", "喜歡的音樂", "自動播放清單", "全部", "播放進度"}, "Ivy Calder 的〈Paper Moons〉"},
		{"zh-Hans", []string{"首页", "探索", "媒体库", "赞过的歌曲", "自动播放列表", "全部", "播放进度"}, "Ivy Calder 的《Paper Moons》"},
		{"ja", []string{"ホーム", "探索", "ライブラリ", "高く評価した曲", "自動プレイリスト", "すべて", "再生位置"}, "Ivy Calder の「Paper Moons」"},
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
