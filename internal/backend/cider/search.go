package cider

import (
	"context"
	"github.com/stiffis/lazycider/internal/backend"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func (c *Client) SearchAll(ctx context.Context, query string, limit int) (map[string][]music.SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return map[string][]music.SearchResult{"songs": nil, "artists": nil, "albums": nil, "playlists": nil}, nil
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	out := map[string][]music.SearchResult{
		"songs":     make([]music.SearchResult, 0, limit*2),
		"artists":   make([]music.SearchResult, 0, limit),
		"albums":    make([]music.SearchResult, 0, limit),
		"playlists": make([]music.SearchResult, 0, limit),
	}

	seen := map[string]map[string]struct{}{
		"songs":     make(map[string]struct{}, limit*2),
		"artists":   make(map[string]struct{}, limit),
		"albums":    make(map[string]struct{}, limit),
		"playlists": make(map[string]struct{}, limit),
	}

	libraryPath := "/v1/me/library/search?term=" + url.QueryEscape(q) + "&types=library-songs&limit=" + url.QueryEscape(strconv.Itoa(limit))
	if root, err := c.runV3(ctx, libraryPath); err == nil {
		out["songs"] = appendSearchBucket(out["songs"], seen["songs"], root, "library-songs", "library-songs")
	}

	storefront := ciderStorefront()
	catalogPath := "/v1/catalog/" + url.PathEscape(storefront) + "/search?term=" + url.QueryEscape(q) + "&types=songs,artists,albums,playlists&limit=" + url.QueryEscape(strconv.Itoa(limit))
	root, err := c.runV3(ctx, catalogPath)
	if err != nil {
		if len(out["songs"]) > 0 {
			return out, nil
		}
		return nil, err
	}

	out["songs"] = appendSearchBucket(out["songs"], seen["songs"], root, "songs", "songs")
	out["artists"] = appendSearchBucket(out["artists"], seen["artists"], root, "artists", "artists")
	out["albums"] = appendSearchBucket(out["albums"], seen["albums"], root, "albums", "albums")
	out["playlists"] = appendSearchBucket(out["playlists"], seen["playlists"], root, "playlists", "playlists")

	return out, nil
}

func (c *Client) SearchDetail(ctx context.Context, kind, id string) (music.SearchDetail, error) {
	k := strings.TrimSpace(kind)
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return music.SearchDetail{}, backend.NewError("detail", backend.KindUnsupported, 0, "missing id")
	}

	sf := ciderStorefront()
	switch k {
	case "artists", "library-artists":
		return c.fetchArtistDetail(ctx, sf, cleanID)
	case "albums", "library-albums":
		return c.fetchAlbumDetail(ctx, sf, cleanID)
	case "playlists", "library-playlists":
		return c.fetchPlaylistDetail(ctx, sf, cleanID)
	default:
		return music.SearchDetail{}, backend.NewError("detail", backend.KindUnsupported, 0, "detail not supported for this item")
	}
}

func (c *Client) SearchSongs(ctx context.Context, query string, limit int) ([]music.LegacyTrack, error) {
	buckets, err := c.SearchAll(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	results := buckets["songs"]
	out := make([]music.LegacyTrack, 0, len(results))
	for _, r := range results {
		out = append(out, music.LegacyTrack{ID: r.ID, Type: r.Type, Title: r.Title, Artist: r.Artist, Album: r.Album, URL: r.URL, DurationMS: r.DurationMS})
	}
	return out, nil
}

func appendSearchBucket(out []music.SearchResult, seen map[string]struct{}, root map[string]any, key, typ string) []music.SearchResult {
	results, _ := extractMapAny(root, "data", "results").(map[string]any)
	if results == nil {
		return out
	}
	bucket, _ := results[key].(map[string]any)
	if bucket == nil {
		return out
	}
	rows, _ := bucket["data"].([]any)
	for _, row := range rows {
		it, _ := row.(map[string]any)
		if it == nil {
			continue
		}
		id := strings.TrimSpace(extractMapString(it, "id"))
		title := text.Clean(extractMapString(it, "attributes", "name"), text.MaxName)
		if id == "" || title == "" {
			continue
		}
		identity := typ + ":" + id
		if _, ok := seen[identity]; ok {
			continue
		}
		seen[identity] = struct{}{}
		artist := text.Clean(extractMapString(it, "attributes", "artistName"), text.MaxName)
		album := text.Clean(extractMapString(it, "attributes", "albumName"), text.MaxName)
		artworkURL := normalizeArtworkURL(extractArtworkURL(it))
		urlStr := strings.TrimSpace(extractMapString(it, "attributes", "url"))
		dur, _ := anyToInt64(extractMapAny(it, "attributes", "durationInMillis"))
		out = append(out, music.SearchResult{ID: id, Type: typ, Title: title, Artist: artist, Album: album, ArtworkURL: artworkURL, URL: urlStr, DurationMS: dur})
	}
	return out
}

func (c *Client) fetchAlbumDetail(ctx context.Context, storefront, id string) (music.SearchDetail, error) {
	metaPath := "/v1/catalog/" + url.PathEscape(storefront) + "/albums/" + url.PathEscape(id)
	metaRoot, metaErr := c.runV3(ctx, metaPath)
	detail := music.SearchDetail{Type: "albums"}
	if metaErr == nil {
		items, _ := parseRunV3DataAndNext(metaRoot)
		if len(items) > 0 {
			it := items[0]
			detail.Title = text.Clean(extractMapString(it, "attributes", "name"), text.MaxName)
			detail.Subtitle = text.Clean(extractMapString(it, "attributes", "artistName"), text.MaxName)
			detail.Description = strings.TrimSpace(extractMapString(it, "attributes", "url"))
			detail.ArtworkURL = normalizeArtworkURL(extractArtworkURL(it))
		}
	}
	tracks, err := c.fetchTracksPage(ctx, "/v1/catalog/"+url.PathEscape(storefront)+"/albums/"+url.PathEscape(id)+"/tracks?limit=100")
	if err != nil {
		if detail.Title != "" {
			return detail, nil
		}
		return music.SearchDetail{}, err
	}
	detail.Tracks = tracks
	if detail.Title == "" {
		detail.Title = "Album"
	}
	return detail, nil
}

func (c *Client) fetchPlaylistDetail(ctx context.Context, storefront, id string) (music.SearchDetail, error) {
	metaPath := "/v1/catalog/" + url.PathEscape(storefront) + "/playlists/" + url.PathEscape(id)
	metaRoot, metaErr := c.runV3(ctx, metaPath)
	detail := music.SearchDetail{Type: "playlists"}
	if metaErr == nil {
		items, _ := parseRunV3DataAndNext(metaRoot)
		if len(items) > 0 {
			it := items[0]
			detail.Title = text.Clean(extractMapString(it, "attributes", "name"), text.MaxName)
			detail.Subtitle = text.Clean(extractMapString(it, "attributes", "curatorName"), text.MaxName)
			detail.Description = strings.TrimSpace(extractMapString(it, "attributes", "url"))
			detail.ArtworkURL = normalizeArtworkURL(extractArtworkURL(it))
		}
	}
	tracks, err := c.fetchTracksPage(ctx, "/v1/catalog/"+url.PathEscape(storefront)+"/playlists/"+url.PathEscape(id)+"/tracks?limit=100")
	if err != nil {
		if detail.Title != "" {
			return detail, nil
		}
		return music.SearchDetail{}, err
	}
	detail.Tracks = tracks
	if detail.Title == "" {
		detail.Title = "Playlist"
	}
	return detail, nil
}

func (c *Client) fetchArtistDetail(ctx context.Context, storefront, id string) (music.SearchDetail, error) {
	metaPath := "/v1/catalog/" + url.PathEscape(storefront) + "/artists/" + url.PathEscape(id)
	metaRoot, err := c.runV3(ctx, metaPath)
	if err != nil {
		return music.SearchDetail{}, err
	}
	items, _ := parseRunV3DataAndNext(metaRoot)
	if len(items) == 0 {
		return music.SearchDetail{}, backend.NewError("detail", backend.KindNotFound, 0, "artist not found")
	}
	it := items[0]
	name := text.Clean(extractMapString(it, "attributes", "name"), text.MaxName)
	genre := ""
	if genres, ok := extractMapAny(it, "attributes", "genreNames").([]any); ok && len(genres) > 0 {
		if g0, ok := genres[0].(string); ok {
			genre = text.Clean(g0, text.MaxName)
		}
	}
	urlStr := strings.TrimSpace(extractMapString(it, "attributes", "url"))
	detail := music.SearchDetail{Type: "artists", Title: name, Subtitle: genre, Description: urlStr, ArtworkURL: normalizeArtworkURL(extractArtworkURL(it))}

	top, topErr := c.fetchTracksPageLimit(ctx, "/v1/catalog/"+url.PathEscape(storefront)+"/artists/"+url.PathEscape(id)+"/view/top-songs?limit=25", 25)
	if topErr == nil {
		detail.Tracks = top
	}
	return detail, nil
}

func (c *Client) fetchTracksPage(ctx context.Context, path string) ([]music.LegacyTrack, error) {
	items, err := c.resourcePages(ctx, path)
	if err != nil {
		return nil, err
	}
	return tracksFromItems(items, path), nil
}

func (c *Client) fetchTracksPageLimit(ctx context.Context, path string, limit int) ([]music.LegacyTrack, error) {
	root, err := c.runV3(ctx, path)
	if err != nil {
		return nil, err
	}
	items, _ := parseRunV3DataAndNext(root)
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return tracksFromItems(items, path), nil
}

func tracksFromItems(items []map[string]any, path string) []music.LegacyTrack {
	out := make([]music.LegacyTrack, 0, len(items))
	for _, it := range items {
		title := text.Clean(extractMapString(it, "attributes", "name"), text.MaxName)
		if title == "" {
			continue
		}
		dur, _ := anyToInt64(extractMapAny(it, "attributes", "durationInMillis"))
		kind := strings.TrimSpace(extractMapString(it, "type"))
		if kind == "" {
			kind = "songs"
			if strings.HasPrefix(path, "/v1/me/library/") {
				kind = "library-songs"
			}
		}
		out = append(out, music.LegacyTrack{
			ID: strings.TrimSpace(extractMapString(it, "id")), Type: kind, Title: title,
			Artist: text.Clean(extractMapString(it, "attributes", "artistName"), text.MaxName),
			Album:  text.Clean(extractMapString(it, "attributes", "albumName"), text.MaxName),
			URL:    strings.TrimSpace(extractMapString(it, "attributes", "url")), DurationMS: dur,
		})
	}
	return out
}

func ciderStorefront() string {
	storefront := strings.TrimSpace(os.Getenv("CIDER_STOREFRONT"))
	if storefront == "" {
		storefront = "us"
	}
	return storefront
}
