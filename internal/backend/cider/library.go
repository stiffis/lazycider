package cider

import (
	"context"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

func (c *Client) ListLibraryPlaylists(ctx context.Context) ([]music.LegacyPlaylist, error) {
	var out []music.LegacyPlaylist
	err := c.pages(ctx, "/v1/me/library/playlists?limit=100", func(rows []amResource) {
		for i := range rows {
			it := &rows[i]
			name := cleanName(it.Attributes.Name)
			id := cleanID(it.ID)
			if name == "" || id == "" {
				continue
			}
			out = append(out, music.LegacyPlaylist{ArtworkURL: normalizeArtworkURL(it.Attributes.Artwork.URL), ID: id, Name: name, URL: cleanURL(it.Attributes.URL)})
		}
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []music.LegacyPlaylist{}
	}
	return out, nil
}

func (c *Client) ListPlaylistTracks(ctx context.Context, playlistID string) ([]music.LegacyTrack, error) {
	id, ok := segment(playlistID)
	if !ok {
		return nil, backend.NewError("tracks", backend.KindUnsupported, 0, "missing playlist id")
	}
	return c.fetchTracksPage(ctx, "/v1/me/library/playlists/"+id+"/tracks?limit=100")
}
