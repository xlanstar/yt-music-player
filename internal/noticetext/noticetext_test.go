package noticetext

import (
	"strconv"
	"strings"
	"testing"
	"yt-music-player/internal/notice"
	"yt-music-player/locales"
)

// TestNoticeCodes: every code has words in every language, and they keep
// every argument it takes.
func TestNoticeCodes(t *testing.T) {
	english := locales.In("en")
	for _, lang := range locales.Catalog.Languages()[1:] {
		translated := locales.In(lang)
		for code := notice.Code(1); code < notice.NumCodes; code++ {
			m := messages[code]
			if m.say == nil {
				t.Errorf("code %d has no message", code)
				continue
			}
			args := make([]string, m.args)
			for i := range args {
				args[i] = "<arg " + strconv.Itoa(i) + ">"
			}
			en, other := m.say(english, args, 7), m.say(translated, args, 7)
			// An error's text is said as is, in no language.
			isTranslated := code == notice.Reason || other != en
			if en == "" || !isTranslated {
				t.Errorf("code %d says %q in English and %q in %s", code, en, other, lang)
			}
			for _, arg := range args {
				if !strings.Contains(en, arg) || !strings.Contains(other, arg) {
					t.Errorf("code %d drops %s: %q, %q in %s", code, arg, en, other, lang)
				}
			}
		}
	}
}

func TestRender(t *testing.T) {
	for _, tc := range renderCases {
		t.Run(tc.name, func(t *testing.T) {
			title, detail := render(locales.In("en"), tc.n)
			if title != tc.title || detail != tc.detail {
				t.Errorf("said %q, %q; want %q, %q", title, detail, tc.title, tc.detail)
			}
		})
	}
}

// TestRenderUnknownCode: a notice from a newer daemon, with a code this build
// lacks or fewer arguments than its message takes, says nothing, not panics.
func TestRenderUnknownCode(t *testing.T) {
	for name, n := range map[string]notice.Notice{
		"code past the table": {Title: notice.NumCodes, Detail: notice.NumCodes + 1},
		"missing arguments":   {Title: notice.Queued},
		"detail unknown":      {Title: notice.Skipped, Detail: notice.NumCodes},
	} {
		t.Run(name, func(t *testing.T) {
			title, detail := render(locales.In("en"), n)
			if detail != "" || (n.Title != notice.Skipped && title != "") {
				t.Errorf("said %q, %q; want nothing", title, detail)
			}
		})
	}
}
