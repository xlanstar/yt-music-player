package ytmusic

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"
	"yt-music-player/internal/catalog"
)

// response holds what the parsers read of any InnerTube response; each
// endpoint fills its own part.
type response struct {
	Contents *contents `json:"contents"`
	Header   struct {
		Detail *header `json:"musicDetailHeaderRenderer"`
		// Immersive is an artist page's.
		Immersive *header `json:"musicImmersiveHeaderRenderer"`
	} `json:"header"`
	ResponseContext responseContext `json:"responseContext"`
	Alerts          []struct {
		Alert *alertRenderer `json:"alertRenderer"`
	} `json:"alerts"`
	ContinuationContents struct {
		SectionList *sectionListRenderer `json:"sectionListContinuation"`
		Grid        *shelf               `json:"gridContinuation"`
		Shelf       *shelf               `json:"musicShelfContinuation"`
	} `json:"continuationContents"`
	ReceivedActions []struct {
		Append struct {
			Items []item `json:"continuationItems"`
		} `json:"appendContinuationItemsAction"`
	} `json:"onResponseReceivedActions"`
	// PlaylistID is playlist/create's.
	PlaylistID string `json:"playlistId"`
	// Status and PlaylistEditResults are browse/edit_playlist's.
	Status              string `json:"status"`
	PlaylistEditResults []struct {
		Added struct {
			SetVideoID string `json:"setVideoId"`
		} `json:"playlistEditVideoAddedResultData"`
	} `json:"playlistEditResults"`
	Actions []struct {
		OpenPopup struct {
			Popup struct {
				Menu struct {
					Header struct {
						Account *accountHeader `json:"activeAccountHeaderRenderer"`
					} `json:"header"`
				} `json:"multiPageMenuRenderer"`
			} `json:"popup"`
		} `json:"openPopupAction"`
	} `json:"actions"`
}

type responseContext struct {
	VisitorData           string `json:"visitorData"`
	ServiceTrackingParams []struct {
		Params []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"params"`
	} `json:"serviceTrackingParams"`
}

type alertRenderer struct {
	Type string `json:"type"`
	Text text   `json:"text"`
}

type accountHeader struct {
	AccountName   text       `json:"accountName"`
	ChannelHandle text       `json:"channelHandle"`
	AccountPhoto  thumbnails `json:"accountPhoto"`
}

type contents struct {
	TwoColumn struct {
		tabs
		Secondary struct {
			SectionList *sectionListRenderer `json:"sectionListRenderer"`
		} `json:"secondaryContents"`
	} `json:"twoColumnBrowseResultsRenderer"`
	SingleColumn tabs                 `json:"singleColumnBrowseResultsRenderer"`
	TabbedSearch tabs                 `json:"tabbedSearchResultsRenderer"`
	SectionList  *sectionListRenderer `json:"sectionListRenderer"`
	// WatchNext is the next endpoint's, whose tabs open a song's lyrics.
	WatchNext struct {
		Tabbed struct {
			Results tabs `json:"watchNextTabbedResultsRenderer"`
		} `json:"tabbedRenderer"`
	} `json:"singleColumnMusicWatchNextResultsRenderer"`
	// Element is the mobile client's lyrics page.
	Element struct {
		New struct {
			Type struct {
				Component struct {
					Model struct {
						TimedLyrics *struct {
							Data timedLyrics `json:"lyricsData"`
						} `json:"timedLyricsModel"`
					} `json:"model"`
				} `json:"componentType"`
			} `json:"type"`
		} `json:"newElement"`
	} `json:"elementRenderer"`
}

type tabs struct {
	Tabs []struct {
		Renderer struct {
			Content struct {
				SectionList *sectionListRenderer `json:"sectionListRenderer"`
			} `json:"content"`
			Endpoint     endpoint `json:"endpoint"`
			Unselectable bool     `json:"unselectable"`
		} `json:"tabRenderer"`
	} `json:"tabs"`
}

func (t *tabs) first() *sectionListRenderer {
	if len(t.Tabs) == 0 {
		return nil
	}
	return t.Tabs[0].Renderer.Content.SectionList
}

type sectionListRenderer struct {
	Header struct {
		ChipCloud struct {
			Chips []struct {
				Chip struct {
					Text               text     `json:"text"`
					NavigationEndpoint endpoint `json:"navigationEndpoint"`
				} `json:"chipCloudChipRenderer"`
			} `json:"chips"`
		} `json:"chipCloudRenderer"`
	} `json:"header"`
	Contents      []section     `json:"contents"`
	Continuations continuations `json:"continuations"`
}

func (l *sectionListRenderer) sections() []section {
	if l == nil {
		return nil
	}
	return l.Contents
}

func (l *sectionListRenderer) next() string {
	if l == nil {
		return ""
	}
	return l.Continuations.next()
}

type continuations []struct {
	Next struct {
		Token string `json:"continuation"`
	} `json:"nextContinuationData"`
}

// next is the token of the next page, in the older form feeds and
// library grids still use.
func (c continuations) next() string {
	if len(c) == 0 {
		return ""
	}
	return c[0].Next.Token
}

type section struct {
	Shelf         *shelf `json:"musicShelfRenderer"`
	Carousel      *shelf `json:"musicCarouselShelfRenderer"`
	PlaylistShelf *shelf `json:"musicPlaylistShelfRenderer"`
	Grid          *shelf `json:"gridRenderer"`
	ItemSection   *struct {
		Contents []section `json:"contents"`
	} `json:"itemSectionRenderer"`
	Header         *header `json:"musicResponsiveHeaderRenderer"`
	EditableHeader struct {
		Header struct {
			Header *header `json:"musicResponsiveHeaderRenderer"`
		} `json:"header"`
	} `json:"musicEditablePlaylistDetailHeaderRenderer"`
	Description *struct {
		Description text `json:"description"`
		Footer      text `json:"footer"`
	} `json:"musicDescriptionShelfRenderer"`
	Message struct {
		Button struct {
			Renderer struct {
				Endpoint struct {
					SignIn *struct{} `json:"signInEndpoint"`
				} `json:"navigationEndpoint"`
			} `json:"buttonRenderer"`
		} `json:"button"`
	} `json:"messageRenderer"`
}

// shelf is any list of items: a shelf, carousel or grid.
type shelf struct {
	Header struct {
		Basic struct {
			Title     text `json:"title"`
			Strapline text `json:"strapline"`
		} `json:"musicCarouselShelfBasicHeaderRenderer"`
		Grid struct {
			Title text `json:"title"`
		} `json:"gridHeaderRenderer"`
	} `json:"header"`
	Contents      []item        `json:"contents"`
	Items         []item        `json:"items"`
	Continuations continuations `json:"continuations"`
}

func (s *shelf) rows() []item {
	if s == nil {
		return nil
	}
	if s.Items != nil {
		return s.Items
	}
	return s.Contents
}

func (s *shelf) next() string {
	if s == nil {
		return ""
	}
	return s.Continuations.next()
}

type item struct {
	ListItem     *listItem         `json:"musicResponsiveListItemRenderer"`
	Card         *card             `json:"musicTwoRowItemRenderer"`
	Continuation *continuationItem `json:"continuationItemRenderer"`
	MoodButton   *moodButton       `json:"musicNavigationButtonRenderer"`
}

type listItem struct {
	artwork
	DisplayPolicy string `json:"musicItemRendererDisplayPolicy"`
	Overlay       struct {
		Renderer struct {
			Content struct {
				Play struct {
					Endpoint endpoint `json:"playNavigationEndpoint"`
				} `json:"musicPlayButtonRenderer"`
			} `json:"content"`
		} `json:"musicItemThumbnailOverlayRenderer"`
	} `json:"overlay"`
	FlexColumns []struct {
		Renderer struct {
			Text text `json:"text"`
		} `json:"musicResponsiveListItemFlexColumnRenderer"`
	} `json:"flexColumns"`
	FixedColumns []struct {
		Renderer struct {
			Text text `json:"text"`
		} `json:"musicResponsiveListItemFixedColumnRenderer"`
	} `json:"fixedColumns"`
	CustomIndexColumn struct {
		Renderer struct {
			Text text `json:"text"`
		} `json:"musicCustomIndexColumnRenderer"`
	} `json:"customIndexColumn"`
	PlaylistItemData struct {
		VideoID string `json:"videoId"`
		// SetVideoID names the row's place in the playlist, which removing
		// it needs (catalog.Playlist.EntryIDs).
		SetVideoID string `json:"playlistSetVideoId"`
	} `json:"playlistItemData"`
	NavigationEndpoint endpoint `json:"navigationEndpoint"`
}

func (li *listItem) column(i int) runs {
	if li == nil || i >= len(li.FlexColumns) {
		return nil
	}
	return li.FlexColumns[i].Renderer.Text.Runs
}

type card struct {
	artwork
	Title              text     `json:"title"`
	Subtitle           text     `json:"subtitle"`
	NavigationEndpoint endpoint `json:"navigationEndpoint"`
	Menu               ownMenu  `json:"menu"`
}

// ownMenu is a card's menu, read only for whether it offers to delete
// the playlist, as YouTube Music does on the account's own.
type ownMenu bool

// UnmarshalJSONFrom implements json.UnmarshalerFrom: a menu without a
// DELETE icon, as nearly every card's, is skipped unread.
func (m *ownMenu) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	if err != nil {
		return err
	}
	*m = false
	if !bytes.Contains(v, []byte(`"DELETE"`)) {
		return nil
	}
	type icon struct {
		Icon struct {
			Type string `json:"iconType"`
		} `json:"icon"`
	}
	var menu struct {
		Renderer struct {
			Items []struct {
				Navigation *icon `json:"menuNavigationItemRenderer"`
				Service    *icon `json:"menuServiceItemRenderer"`
			} `json:"items"`
		} `json:"menuRenderer"`
	}
	// A menu of another shape offers nothing.
	_ = json.Unmarshal(v, &menu, lenient)
	for _, it := range menu.Renderer.Items {
		for _, i := range [...]*icon{it.Navigation, it.Service} {
			if i != nil && i.Icon.Type == "DELETE" {
				*m = true
			}
		}
	}
	return nil
}

type header struct {
	artwork
	Title            text `json:"title"`
	Subtitle         text `json:"subtitle"`
	StraplineTextOne text `json:"straplineTextOne"`
	// StraplineThumbnail is an album's artist's picture.
	StraplineThumbnail thumbnailRenderers `json:"straplineThumbnail"`
	Facepile           struct {
		Stack struct {
			Text struct {
				Content string `json:"content"`
			} `json:"text"`
		} `json:"avatarStackViewModel"`
	} `json:"facepile"`
	SubscriptionButton struct {
		Renderer struct {
			SubscriberCountText text `json:"subscriberCountText"`
		} `json:"subscribeButtonRenderer"`
	} `json:"subscriptionButton"`
}

// timedLyrics are lines whose cues time them, when the song is timed.
type timedLyrics struct {
	Lines []struct {
		Text string `json:"lyricLine"`
		Cue  *struct {
			// Milliseconds, as decimal strings.
			Start string `json:"startTimeMilliseconds"`
			End   string `json:"endTimeMilliseconds"`
		} `json:"cueRange"`
	} `json:"timedLyricsData"`
	Source string `json:"sourceMessage"`
}

type moodButton struct {
	ButtonText   text     `json:"buttonText"`
	ClickCommand endpoint `json:"clickCommand"`
	Solid        struct {
		LeftStripeColor float64 `json:"leftStripeColor"`
	} `json:"solid"`
}

type continuationItem struct {
	Endpoint struct {
		Command  *continuationCommand `json:"continuationCommand"`
		Executor struct {
			Commands []struct {
				Command *continuationCommand `json:"continuationCommand"`
			} `json:"commands"`
		} `json:"commandExecutorCommand"`
	} `json:"continuationEndpoint"`
}

type continuationCommand struct {
	Token   string `json:"token"`
	Request string `json:"request"`
}

type endpoint struct {
	Browse        *browseEndpoint `json:"browseEndpoint"`
	Watch         watchEndpoint   `json:"watchEndpoint"`
	WatchPlaylist struct {
		PlaylistID string `json:"playlistId"`
	} `json:"watchPlaylistEndpoint"`
}

type watchEndpoint struct {
	VideoID string `json:"videoId"`
	// PlaylistID is, on an album's page, its audio playlist's.
	PlaylistID string `json:"playlistId"`
}

type browseEndpoint struct {
	ID      string `json:"browseId"`
	Params  string `json:"params"`
	Configs struct {
		Music struct {
			PageType string `json:"pageType"`
		} `json:"browseEndpointContextMusicConfig"`
	} `json:"browseEndpointContextSupportedConfigs"`
}

// target is the ID and type of the page the endpoint opens.
func (b *browseEndpoint) target() (id, page string) {
	if b == nil {
		return "", ""
	}
	return b.ID, b.Configs.Music.PageType
}

type run struct {
	Text               string    `json:"text"`
	NavigationEndpoint *endpoint `json:"navigationEndpoint"`
}

type runs []run

func (rs runs) String() string {
	// Most texts are one run, which needs no copy.
	if len(rs) == 1 {
		return rs[0].Text
	}
	var b strings.Builder
	for _, r := range rs {
		b.WriteString(r.Text)
	}
	return b.String()
}

type text struct {
	Runs       runs   `json:"runs"`
	SimpleText string `json:"simpleText"`
}

func (t *text) String() string {
	if s := t.Runs.String(); s != "" {
		return s
	}
	return t.SimpleText
}

type thumbnails struct {
	Thumbnails []struct {
		URL    string  `json:"url"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"thumbnails"`
}

// largest is the URL of the largest thumbnail; of equals, the last, as
// YouTube lists them in growing size.
func (t *thumbnails) largest() string {
	var best string
	bestArea := -1.0
	for _, th := range t.Thumbnails {
		if area := th.Width * th.Height; th.URL != "" && area >= bestArea {
			best, bestArea = th.URL, area
		}
	}
	return best
}

type thumbnailRenderers struct {
	Music struct {
		Thumbnail thumbnails `json:"thumbnail"`
	} `json:"musicThumbnailRenderer"`
	Cropped struct {
		Thumbnail thumbnails `json:"thumbnail"`
	} `json:"croppedSquareThumbnailRenderer"`
}

type artwork struct {
	Thumbnail         thumbnailRenderers `json:"thumbnail"`
	ThumbnailRenderer thumbnailRenderers `json:"thumbnailRenderer"`
}

// art picks the largest thumbnail, wherever the renderer keeps them.
func (a *artwork) art() catalog.Art {
	for _, t := range [...]*thumbnails{
		&a.Thumbnail.Music.Thumbnail, &a.Thumbnail.Cropped.Thumbnail,
		&a.ThumbnailRenderer.Music.Thumbnail,
	} {
		if best := t.largest(); best != "" {
			return catalog.Art(best)
		}
	}
	return ""
}

// lenient skips a string or number of another kind, so that a changed
// field reads as missing rather than failing the response.
var lenient = json.WithUnmarshalers(json.JoinUnmarshalers(
	json.UnmarshalFromFunc(func(dec *jsontext.Decoder, _ *string) error { return skipUnless(dec, '"') }),
	json.UnmarshalFromFunc(func(dec *jsontext.Decoder, _ *float64) error { return skipUnless(dec, '0') }),
))

func skipUnless(dec *jsontext.Decoder, want jsontext.Kind) error {
	if k := dec.PeekKind(); k == want || k == 'n' || k == jsontext.KindInvalid {
		return errors.ErrUnsupported
	}
	return dec.SkipValue()
}

func decode(r io.Reader) (*response, error) { return decodeAs[response](r) }

func decodeAs[T any](r io.Reader) (*T, error) {
	var resp T
	if err := json.UnmarshalRead(r, &resp, lenient); err != nil {
		return nil, err
	}
	return &resp, nil
}
