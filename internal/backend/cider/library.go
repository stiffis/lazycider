package cider

import (
	"context"
	"github.com/stiffis/lazycider/internal/backend"
	"net/url"
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func (c *Client) ListLibraryPlaylists(ctx context.Context) ([]music.LegacyPlaylist, error) {
	items, err := c.resourcePages(ctx, "/v1/me/library/playlists?limit=100")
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

func (c *Client) ListPlaylistTracks(ctx context.Context, playlistID string) ([]music.LegacyTrack, error) {
	id := strings.TrimSpace(playlistID)
	if id == "" {
		return nil, backend.NewError("tracks", backend.KindUnsupported, 0, "missing playlist id")
	}
	return c.fetchTracksPage(ctx, "/v1/me/library/playlists/"+url.PathEscape(id)+"/tracks?limit=100")
}

func (c *Client) resourcePages(ctx context.Context, path string) ([]map[string]any, error) {
	var rows []map[string]any
	seen := make(map[string]bool)
	for page := 0; page < 100; page++ {
		if !strings.HasPrefix(path, "/v1/") || seen[path] {
			return nil, protocol("invalid or repeated pagination path")
		}
		seen[path] = true
		root, err := c.runV3(ctx, path)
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
	return nil, protocol("more than 100 pages")
}
