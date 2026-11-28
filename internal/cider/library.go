package cider

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func (c *Client) ListLibraryPlaylists() ([]music.LegacyPlaylist, error) {
	items, err := c.resourcePages("/v1/me/library/playlists?limit=100")
	if err != nil {
		return nil, err
	}
	out := make([]music.LegacyPlaylist, 0, len(items))
	for _, it := range items {
		name := text.Clean(extractMapString(it, "attributes", "name"), text.MaxName)
		id := strings.TrimSpace(extractMapString(it, "id"))
		if name == "" || id == "" {
			continue
		}
		out = append(out, music.LegacyPlaylist{ArtworkURL: normalizeArtworkURL(extractMapString(it, "attributes", "artwork", "url")), ID: id, Name: name, URL: strings.TrimSpace(extractMapString(it, "attributes", "url"))})
	}
	return out, nil
}

func (c *Client) ListPlaylistTracks(playlistID string) ([]music.LegacyTrack, error) {
	id := strings.TrimSpace(playlistID)
	if id == "" {
		return nil, fmt.Errorf("missing playlist id")
	}
	return c.fetchTracksPage("/v1/me/library/playlists/" + url.PathEscape(id) + "/tracks?limit=100")
}

// A bounded traversal detects broken next links instead of returning a silently truncated list.
func (c *Client) resourcePages(path string) ([]map[string]any, error) {
	var rows []map[string]any
	seen := make(map[string]bool)
	for page := 0; page < 100; page++ {
		if !strings.HasPrefix(path, "/v1/") || seen[path] {
			return nil, fmt.Errorf("invalid or repeated pagination path")
		}
		seen[path] = true
		root, err := c.runV3(path)
		if err != nil {
			return nil, err
		}
		items, next := parseRunV3DataAndNext(root)
		rows = append(rows, items...)
		path = strings.TrimSpace(next)
		if path == "" {
			return rows, nil
		}
	}
	return nil, fmt.Errorf("playlist exceeds the 100-page limit")
}
