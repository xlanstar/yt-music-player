package ytmusic

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/innertube"
)

// editSucceeded is browse/edit_playlist's status for an edit made, as
// ytmusicapi's add_playlist_items checks it; errNotMade is any other.
const editSucceeded = "STATUS_SUCCEEDED"

var errNotMade = errors.New("not made")

// privacyStatus is playlist/create's word for each catalog.Privacy.
var privacyStatus = map[catalog.Privacy]string{
	catalog.PrivacyPrivate:  "PRIVATE",
	catalog.PrivacyUnlisted: "UNLISTED",
	catalog.PrivacyPublic:   "PUBLIC",
}

// CreatePlaylist implements catalog.Source, after ytmusicapi's
// create_playlist: the playlist, of the signed-in account, holds songID, if any.
// Its Owner is left for the caller, which knows who is signed in.
func (c *Client) CreatePlaylist(
	ctx context.Context,
	name string,
	privacy catalog.Privacy,
	songID string,
) (catalog.Playlist, error) {
	c.load()
	switch status, ok := privacyStatus[privacy]; {
	case !c.api.Auth.IsSignedIn():
		return catalog.Playlist{}, fmt.Errorf("ytmusic: create playlist: %w", catalog.ErrSignedOut)
	case strings.TrimSpace(name) == "":
		return catalog.Playlist{}, errors.New("ytmusic: create playlist: no name")
	case !ok:
		return catalog.Playlist{}, fmt.Errorf("ytmusic: create playlist: privacy %d", privacy)
	default:
		body := map[string]any{"title": name, "description": "", "privacyStatus": status}
		if songID != "" {
			body["videoIds"] = []string{songID}
		}
		resp, err := c.editCall(ctx, "playlist/create", body)
		switch {
		case err != nil:
			return catalog.Playlist{}, fmt.Errorf("ytmusic: create playlist: %w", err)
		case resp.PlaylistID == "":
			return catalog.Playlist{}, errors.New("ytmusic: create playlist: no playlist id")
		}
		return catalog.Playlist{ID: resp.PlaylistID, Name: name, Editable: true}, nil
	}
}

// AddToPlaylist implements catalog.Source, after ytmusicapi's
// add_playlist_items without duplicates: an add not made is of a song the
// playlist holds already, catalog.ErrInPlaylist.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, songID string) (string, error) {
	action := map[string]any{"action": "ACTION_ADD_VIDEO", "addedVideoId": songID}
	resp, err := c.editPlaylist(ctx, "add to", playlistID, songID, action)
	switch {
	case errors.Is(err, errNotMade):
		return "", fmt.Errorf("%w: %w", catalog.ErrInPlaylist, err)
	case err != nil:
		return "", err
	}
	if len(resp.PlaylistEditResults) == 0 || resp.PlaylistEditResults[0].Added.SetVideoID == "" {
		return "", fmt.Errorf("ytmusic: add to playlist %q: no entry for %q", playlistID, songID)
	}
	return resp.PlaylistEditResults[0].Added.SetVideoID, nil
}

// RemoveFromPlaylist implements catalog.Source, after ytmusicapi's
// remove_playlist_items.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID, songID, entryID string) error {
	if entryID == "" {
		return fmt.Errorf("ytmusic: remove from playlist %q: no entry for %q", playlistID, songID)
	}
	action := map[string]any{"action": "ACTION_REMOVE_VIDEO", "removedVideoId": songID, "setVideoId": entryID}
	_, err := c.editPlaylist(ctx, "remove from", playlistID, songID, action)
	return err
}

// editPlaylist sends browse/edit_playlist one action on song songID; what
// names the edit in errors.
func (c *Client) editPlaylist(
	ctx context.Context,
	what, playlistID, songID string,
	action map[string]any,
) (*response, error) {
	c.load()
	switch playlistID = strings.TrimPrefix(playlistID, "VL"); {
	case !c.api.Auth.IsSignedIn():
		return nil, fmt.Errorf("ytmusic: %s playlist %q: %w", what, playlistID, catalog.ErrSignedOut)
	case playlistID == "" || songID == "":
		return nil, fmt.Errorf("ytmusic: %s playlist %q: no playlist or song", what, playlistID)
	}
	body := map[string]any{"playlistId": playlistID, "actions": []map[string]any{action}}
	resp, err := c.editCall(ctx, "browse/edit_playlist", body)
	switch {
	case err != nil:
		return nil, fmt.Errorf("ytmusic: %s playlist %q: %w", what, playlistID, err)
	case resp.Status != editSucceeded:
		return nil, fmt.Errorf("ytmusic: %s playlist %q: %w (%s)", what, playlistID, errNotMade, cmp.Or(resp.Status, "no status"))
	}
	return resp, nil
}

// editCall is signedCall for an edit, whose 403 refuses the edit, as of
// another's playlist, rather than the credentials: it signs no one out.
func (c *Client) editCall(ctx context.Context, endpoint string, body map[string]any) (*response, error) {
	resp, err := c.signedCall(ctx, endpoint, body)
	if se, ok := errors.AsType[*innertube.StatusError](err); ok && se.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%s: refused: %s", endpoint, se.Error())
	}
	return resp, err
}
