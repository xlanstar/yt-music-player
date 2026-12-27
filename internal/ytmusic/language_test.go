package ytmusic

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"yt-music-player/internal/catalog"
	"yt-music-player/locales"
)

// languagesDir holds the same pages in every language, a directory for
// each InnerTube code (recordLanguages).
const languagesDir = "languages"

// languageClient serves languagesDir by the language asked for.
func languageClient(t *testing.T) *Client {
	t.Helper()
	return serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Error(err)
		}
		hl, _ := nav(body, "context", "client", "hl").(string)
		http.ServeFile(w, r, filepath.Join("testdata", languagesDir, hl, new(recorder).fixtureName(body)))
	})
}

func TestEveryLanguageAsked(t *testing.T) {
	for _, lang := range locales.Catalog.Languages() {
		if hostLanguages[lang] == "" {
			t.Errorf("no InnerTube language for %s: record its pages and add its words", lang)
		}
	}
}

// Pages in every language say the same of the same music, but for its names.
func TestLanguages(t *testing.T) {
	c := languageClient(t)
	english := map[string]catalog.Album{}
	read := func(lang string) (catalog.ArtistPage, catalog.Results) {
		ctx := catalog.WithLanguage(t.Context(), lang)
		page, err := c.Artist(ctx, artistID)
		if err != nil {
			t.Fatal(err)
		}
		found, err := c.Search(ctx, searchQuery)
		if err != nil {
			t.Fatal(err)
		}
		return page, found
	}
	page, found := read("en")
	for _, al := range slices.Concat(page.Albums, page.Singles, found.Albums) {
		english[al.ID] = al
	}
	for lang, name := range map[string]string{
		"en": "Daft Punk", "ja": "ダフト・パンク", "zh-Hans": "Daft Punk", "zh-Hant": "Daft Punk",
	} {
		t.Run(lang, func(t *testing.T) {
			page, found := read(lang)
			if page.Artist.Name != name {
				t.Errorf("the artist's name is %q, want %q", page.Artist.Name, name)
			}
			if len(page.Songs) != 5 || len(page.Albums) != fixtureRows || len(page.Singles) != fixtureRows ||
				len(page.Related) != fixtureRows || len(found.Songs) != fixtureRows || len(found.Albums) != fixtureRows ||
				len(found.Artists) == 0 {
				t.Errorf("%d songs, %d albums, %d singles, %d related; found %d songs, %d albums, %d artists",
					len(page.Songs), len(page.Albums), len(page.Singles), len(page.Related),
					len(found.Songs), len(found.Albums), len(found.Artists))
			}
			compared := 0
			for _, al := range slices.Concat(page.Albums, page.Singles, found.Albums) {
				if al.Year == 0 || al.Artist == "" {
					t.Errorf("incomplete album %+v", al)
				}
				if en, ok := english[al.ID]; ok {
					compared++
					if al.Kind != en.Kind || al.Year != en.Year {
						t.Errorf("%q is %s of %d, in English %s of %d", al.Title, al.Kind, al.Year, en.Kind, en.Year)
					}
				}
			}
			if compared < fixtureRows {
				t.Errorf("only %d albums also in English", compared)
			}
			for _, s := range slices.Concat(page.Songs, found.Songs) {
				if s.Artist == "" || isCount(s.Artist) || strings.Contains(s.Artist, "再生回数") {
					t.Errorf("%q by %q", s.Title, s.Artist)
				}
			}
		})
	}
}

// What subtitles say besides names is read in every language, as YouTube
// Music writes it.
func TestSubtitleLanguages(t *testing.T) {
	artist := func(name string) run {
		return run{Text: name, NavigationEndpoint: &endpoint{Browse: &browseEndpoint{ID: "UC" + name}}}
	}
	for _, tc := range []struct {
		rs     runs
		artist string
		year   int
	}{
		{runs{{Text: "再生回数 1.7億 回"}}, "", 0},
		{runs{{Text: "播放次數：1.7億"}}, "", 0},
		{runs{{Text: "播放次数：4亿"}}, "", 0},
		{runs{{Text: "X-Boxin"}, {Text: " • "}, {Text: "8.9万次观看"}}, "X-Boxin", 0},
		{runs{{Text: "X-Boxin"}, {Text: " • "}, {Text: "觀看次數：4.8萬次"}}, "X-Boxin", 0},
		{runs{{Text: "X-Boxin"}, {Text: " • "}, {Text: "18万回視聴"}}, "X-Boxin", 0},
		{runs{{Text: "50 首歌曲"}}, "", 0},
		{runs{artist("BIANCA"), {Text: "、"}, artist("L7NNON"), {Text: " 和 "}, artist("DJ Biel")}, "BIANCA, L7NNON, DJ Biel", 0},
		{runs{artist("周杰倫"), {Text: " • "}, {Text: "2004年"}}, "周杰倫", 2004},
		// Names, not counts nor years.
		{runs{{Text: "草東沒有派對"}}, "草東沒有派對", 0},
		{runs{{Text: "1976年"}, {Text: " • "}, {Text: "911"}}, "911", 1976},
		{runs{artist("和")}, "和", 0},
	} {
		var m meta
		m.read(tc.rs, true)
		if m.artist() != tc.artist || m.year != tc.year {
			t.Errorf("%q: artist %q, year %d, want %q, %d", tc.rs.String(), m.artist(), m.year, tc.artist, tc.year)
		}
	}
	for label, want := range map[string]string{"播放清單": "YouTube Music", "播放列表": "YouTube Music", "プレイリスト": "YouTube Music"} {
		if got := playlistOwner(runs{{Text: label}, {Text: " • "}, {Text: want}}); got != want {
			t.Errorf("owner after %q is %q", label, got)
		}
	}
}
