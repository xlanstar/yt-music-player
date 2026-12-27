package ytmusic

import (
	"context"
	"fmt"
	"strings"
	"yt-music-player/internal/catalog"
)

// SavePlaylist implements catalog.Source, after ytmusicapi's rate_playlist:
// the library holds the playlists liked.
func (c *Client) SavePlaylist(ctx context.Context, id string, saved bool) error {
	c.load()
	switch id = strings.TrimPrefix(id, "VL"); {
	case !c.api.Auth.IsSignedIn():
		return fmt.Errorf("ytmusic: save playlist %q: %w", id, catalog.ErrSignedOut)
	case id == "":
		return fmt.Errorf("ytmusic: save playlist %q: %w (empty id)", id, catalog.ErrNotFound)
	}
	body := map[string]any{"target": map[string]any{"playlistId": id}}
	if _, err := c.editCall(ctx, likeEndpoint(saved), body); err != nil {
		return fmt.Errorf("ytmusic: save playlist %q: %w", id, err)
	}
	return nil
}

// SaveAlbum implements catalog.Source: the library holds the albums whose
// audio playlist is liked, which the album's page names.
func (c *Client) SaveAlbum(ctx context.Context, id string, saved bool) error {
	c.load()
	switch {
	case !c.api.Auth.IsSignedIn():
		return fmt.Errorf("ytmusic: save album %q: %w", id, catalog.ErrSignedOut)
	case !strings.HasPrefix(id, "MPRE"):
		return fmt.Errorf("ytmusic: save album %q: %w (not an album browse id)", id, catalog.ErrNotFound)
	}
	resp, err := browse(ctx, c.call, "save album", id, map[string]any{"browseId": id})
	if err != nil {
		return err
	}
	playlistID := audioPlaylist(resp)
	if playlistID == "" {
		return fmt.Errorf("ytmusic: save album %q: %w (no audio playlist)", id, catalog.ErrNotFound)
	}
	if err := c.SavePlaylist(ctx, playlistID, saved); err != nil {
		return fmt.Errorf("ytmusic: save album %q: %w", id, err)
	}
	return nil
}

// audioPlaylist is the playlist an album's page plays its tracks from; a
// track that cannot play names none.
func audioPlaylist(resp *response) string {
	for _, sec := range listColumn(resp) {
		for _, row := range sec.Shelf.rows() {
			if row.ListItem == nil {
				continue
			}
			id := row.ListItem.Overlay.Renderer.Content.Play.Endpoint.Watch.PlaylistID
			if strings.HasPrefix(id, "OLAK5uy_") {
				return id
			}
		}
	}
	return ""
}
