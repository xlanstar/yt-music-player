package ytmusic

import (
	"context"
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/innertube"
)

// hostLanguages are InnerTube's codes (hl) for the front-ends' languages.
// A new one needs its words below: YouTube Music tells some things apart
// only by them. Every language's are looked for at once, as none means
// something else in another; testdata/languages holds real ones.
var hostLanguages = map[string]string{
	"en":      "en",
	"ja":      "ja",
	"zh-Hans": "zh-CN",
	"zh-Hant": "zh-TW",
}

// inLanguage is api answering in ctx's language, in its own if that is
// unknown.
func inLanguage(ctx context.Context, api *innertube.Client) *innertube.Client {
	hl := hostLanguages[catalog.Language(ctx)]
	if hl == "" || hl == api.HL {
		return api
	}
	cp := *api
	cp.HL = hl
	return &cp
}

func release(s string) (catalog.Release, bool) {
	switch strings.TrimSpace(s) {
	case "Album", "アルバム", "专辑", "專輯":
		return catalog.ReleaseAlbum, true
	case "EP", "迷你专辑", "迷你專輯":
		return catalog.ReleaseEP, true
	case "Single", "シングル", "单曲", "單曲":
		return catalog.ReleaseSingle, true
	}
	return "", false
}

// Labels that lead subtitles: unfiltered searches put "Song •" or
// "Video •" before the artists, and cards "Playlist •" before an unlinked
// owner.
var (
	typeLabels = []string{
		"Song", "Video", "Episode",
		"曲", "動画", "エピソード",
		"歌曲", "视频", "分集",
		"影片", "單集",
	}
	playlistLabels = []string{
		"Playlist", "Chart", "Mix",
		"プレイリスト", "チャート", "ミックス",
		"播放列表", "排行榜", "合辑",
		"播放清單", "合輯",
	}
)

// artistShelf is a carousel of an artist's page, which only its title
// tells, as in ytmusicapi.
type artistShelf uint8

const (
	_ artistShelf = iota
	albumsShelf
	singlesShelf
	relatedShelf
)

func artistShelfOf(title string) artistShelf {
	switch title {
	case "Albums", "アルバム", "专辑", "專輯":
		return albumsShelf
	case "Singles & EPs", "シングルと EP", "单曲和迷你专辑", "單曲與迷你專輯":
		return singlesShelf
	case "Fans might also like", "おすすめのアーティスト", "粉丝可能还会喜欢", "粉絲可能也會喜歡":
		return relatedShelf
	}
	return 0
}

// isSeparator reports what stands between names and fields.
func isSeparator(s string) bool {
	switch s {
	case "", "•", "&", ",", "·", "、", "和":
		return true
	}
	return false
}

// countUnits follow a count and a space, as in "110M plays"; countWords
// stand anywhere beside one, as in "播放次數：1.1億" or "1.1億回視聴".
var (
	countUnits = []string{
		"plays", "play", "views", "view", "songs", "song", "tracks", "track", "subscribers", "listeners",
		"曲", "トラック", "首歌", "首歌曲", "首曲目", "集",
	}
	countWords = []string{
		"再生回数", "回視聴", "登録者数", "視聴者数",
		"播放次数", "次观看", "订阅者", "听众",
		"播放次數", "觀看次數", "訂閱者", "觀眾",
	}
)

// isCount reports counts, which must not pass for an unlinked artist.
func isCount(s string) bool {
	if !strings.ContainsAny(s, "0123456789") {
		return false
	}
	if _, unit, ok := strings.Cut(s, " "); ok && s[0] >= '0' && s[0] <= '9' {
		for _, u := range countUnits {
			if strings.EqualFold(unit, u) {
				return true
			}
		}
	}
	for _, word := range countWords {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}
