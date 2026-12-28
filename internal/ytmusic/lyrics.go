package ytmusic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/innertube"
)

// lyricsPageType is the page type of a song's Lyrics tab.
const lyricsPageType = "MUSIC_PAGE_TYPE_TRACK_LYRICS"

// The client InnerTube times lyrics for: the Android app, as ytmusicapi's
// as_mobile sends it. The web app gets them untimed.
const (
	mobileClientName    = "ANDROID_MUSIC"
	mobileClientVersion = "7.21.50"
)

// mobileAPI is api as the Android app, signed out: InnerTube refuses the
// web app's sign-in from it (400), and lyrics are the same for everyone.
func mobileAPI(api *innertube.Client) *innertube.Client {
	mobile := *api
	mobile.ClientName, mobile.ClientVersion = mobileClientName, mobileClientVersion
	mobile.Auth = nil
	return &mobile
}

// mobileCall is Client.call as the Android app.
func (c *Client) mobileCall(ctx context.Context, endpoint string, body map[string]any) (*response, error) {
	return callWith[response](ctx, c.mobile, endpoint, body)
}

// Lyrics returns a song's lyrics, by its video ID: those of the song's
// Lyrics tab, which the Android app gets timed. A song without a tab, or
// whose tab is disabled, has none.
func (c *Client) Lyrics(ctx context.Context, songID string) (catalog.Lyrics, error) {
	next, err := c.call(ctx, "next", map[string]any{"videoId": songID})
	if err != nil {
		return catalog.Lyrics{}, fmt.Errorf("ytmusic: lyrics %q: %w", songID, err)
	}
	id := lyricsBrowseID(next)
	if id == "" {
		return catalog.Lyrics{}, nil
	}
	resp, err := browse(ctx, c.mobileCall, "lyrics", id, map[string]any{"browseId": id})
	if se, ok := errors.AsType[*innertube.StatusError](err); ok && se.StatusCode == http.StatusBadRequest {
		// The ID is the song page's own: a 400 refuses the request, as when
		// InnerTube retires mobileClientVersion, and is no page gone.
		return catalog.Lyrics{}, fmt.Errorf("ytmusic: lyrics %q: %w", id, se)
	}
	if errors.Is(err, catalog.ErrNotFound) {
		return catalog.Lyrics{}, nil
	}
	if err != nil {
		return catalog.Lyrics{}, err
	}
	return lyricsPage(resp), nil
}

// lyricsBrowseID is the browse ID (MPLYt…) of the next page's Lyrics tab,
// "" when it has none or the tab is disabled.
func lyricsBrowseID(resp *response) string {
	if resp.Contents == nil {
		return ""
	}
	for _, tab := range resp.Contents.WatchNext.Tabbed.Results.Tabs {
		r := &tab.Renderer
		if id, page := r.Endpoint.Browse.target(); page == lyricsPageType && !r.Unselectable {
			return id
		}
	}
	return ""
}

// lyricsPage reads the mobile client's timed lyrics, untimed when a line
// lacks its cue or starts before the one above (LineAt searches them),
// else a description shelf's plain text, as ytmusicapi does.
func lyricsPage(resp *response) catalog.Lyrics {
	if model := resp.Contents.Element.New.Type.Component.Model.TimedLyrics; model != nil {
		return model.Data.lyrics()
	}
	for _, sec := range resp.Contents.SectionList.sections() {
		if d := sec.Description; d != nil {
			return catalog.Lyrics{Lines: plainLines(d.Description.String()), Source: d.Footer.String()}
		}
	}
	return catalog.Lyrics{}
}

func (t *timedLyrics) lyrics() catalog.Lyrics {
	if len(t.Lines) == 0 {
		return catalog.Lyrics{}
	}
	lyrics := catalog.Lyrics{Lines: make([]catalog.LyricLine, len(t.Lines)), Source: t.Source, IsTimed: true}
	for i, line := range t.Lines {
		l := &lyrics.Lines[i]
		l.Text = line.Text
		if line.Cue == nil {
			lyrics.IsTimed = false
			continue
		}
		start, startErr := strconv.ParseInt(line.Cue.Start, 10, 64)
		end, endErr := strconv.ParseInt(line.Cue.End, 10, 64)
		l.Start, l.End = float64(start)/1000, float64(end)/1000
		if startErr != nil || endErr != nil || i > 0 && l.Start < lyrics.Lines[i-1].Start {
			lyrics.IsTimed = false
		}
	}
	if !lyrics.IsTimed {
		for i := range lyrics.Lines {
			lyrics.Lines[i].Start, lyrics.Lines[i].End = 0, 0
		}
	}
	return lyrics
}

// plainLines splits text into its lines, blank ones between verses kept.
func plainLines(text string) []catalog.LyricLine {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	parts := strings.Split(text, "\n")
	lines := make([]catalog.LyricLine, len(parts))
	for i, part := range parts {
		lines[i].Text = part
	}
	return lines
}
