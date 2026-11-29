package cider

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
)

func (c *Client) SearchAll(ctx context.Context, query string, limit int) (map[string][]searchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return map[string][]searchHit{"songs": nil, "artists": nil, "albums": nil, "playlists": nil}, nil
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	out := map[string][]searchHit{
		"songs":     make([]searchHit, 0, limit*2),
		"artists":   make([]searchHit, 0, limit),
		"albums":    make([]searchHit, 0, limit),
		"playlists": make([]searchHit, 0, limit),
	}

	seen := map[string]map[string]struct{}{
		"songs":     make(map[string]struct{}, limit*2),
		"artists":   make(map[string]struct{}, limit),
		"albums":    make(map[string]struct{}, limit),
		"playlists": make(map[string]struct{}, limit),
	}

	libraryPath := "/v1/me/library/search?term=" + url.QueryEscape(q) + "&types=library-songs&limit=" + url.QueryEscape(strconv.Itoa(limit))
	var lib amSearch
	if _, err := c.runV3(ctx, libraryPath, &lib); err == nil {
		out["songs"] = appendSearchBucket(out["songs"], seen["songs"], lib.bucket("library-songs"), "library-songs")
	}

	storefront := c.storefront(ctx)
	catalogPath := "/v1/catalog/" + url.PathEscape(storefront) + "/search?term=" + url.QueryEscape(q) + "&types=songs,artists,albums,playlists&limit=" + url.QueryEscape(strconv.Itoa(limit))
	var cat amSearch
	if _, err := c.runV3(ctx, catalogPath, &cat); err != nil {
		if len(out["songs"]) > 0 {
			return out, nil
		}
		return nil, err
	}

	out["songs"] = appendSearchBucket(out["songs"], seen["songs"], cat.bucket("songs"), "songs")
	out["artists"] = appendSearchBucket(out["artists"], seen["artists"], cat.bucket("artists"), "artists")
	out["albums"] = appendSearchBucket(out["albums"], seen["albums"], cat.bucket("albums"), "albums")
	out["playlists"] = appendSearchBucket(out["playlists"], seen["playlists"], cat.bucket("playlists"), "playlists")

	return out, nil
}

func (c *Client) SearchDetail(ctx context.Context, kind, id string) (searchDetail, error) {
	k := strings.TrimSpace(kind)
	seg, ok := segment(id)
	if !ok {
		return searchDetail{}, backend.NewError("detail", backend.KindUnsupported, 0, "missing id")
	}

	switch k {
	case "artists", "library-artists":
		return c.fetchArtistDetail(ctx, url.PathEscape(c.storefront(ctx)), seg)
	case "albums", "library-albums":
		return c.fetchAlbumDetail(ctx, url.PathEscape(c.storefront(ctx)), seg)
	case "playlists", "library-playlists":
		return c.fetchPlaylistDetail(ctx, url.PathEscape(c.storefront(ctx)), seg)
	default:
		return searchDetail{}, backend.NewError("detail", backend.KindUnsupported, 0, "detail not supported for this item")
	}
}

func (c *Client) SearchSongs(ctx context.Context, query string, limit int) ([]apiTrack, error) {
	buckets, err := c.SearchAll(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	results := buckets["songs"]
	out := make([]apiTrack, 0, len(results))
	for _, r := range results {
		out = append(out, apiTrack{ID: r.ID, Type: r.Type, Title: r.Title, Artist: r.Artist, Album: r.Album, URL: r.URL, DurationMS: r.DurationMS})
	}
	return out, nil
}

func appendSearchBucket(out []searchHit, seen map[string]struct{}, rows []amResource, typ string) []searchHit {
	for i := range rows {
		it := &rows[i]
		id := cleanID(it.ID)
		title := cleanName(it.Attributes.Name)
		if id == "" || title == "" {
			continue
		}
		identity := typ + ":" + id
		if _, ok := seen[identity]; ok {
			continue
		}
		seen[identity] = struct{}{}
		out = append(out, searchHit{
			ID: id, Type: typ, Title: title,
			Artist:     cleanName(it.Attributes.ArtistName),
			Album:      cleanName(it.Attributes.AlbumName),
			ArtworkURL: normalizeArtworkURL(it.artwork()),
			URL:        cleanURL(it.Attributes.URL),
			DurationMS: int64(it.Attributes.Duration),
		})
	}
	return out
}

func (c *Client) firstRow(ctx context.Context, path string) (*amResource, error) {
	var p amPage
	if _, err := c.runV3(ctx, path, &p); err != nil {
		return nil, err
	}
	if len(p.rows) == 0 {
		return nil, nil
	}
	return &p.rows[0], nil
}

func (c *Client) fetchAlbumDetail(ctx context.Context, storefront, id string) (searchDetail, error) {
	base := "/v1/catalog/" + storefront + "/albums/" + id
	detail := searchDetail{Type: "albums"}
	if it, err := c.firstRow(ctx, base); err == nil && it != nil {
		detail.Title = cleanName(it.Attributes.Name)
		detail.Subtitle = cleanName(it.Attributes.ArtistName)
		detail.Description = cleanURL(it.Attributes.URL)
		detail.ArtworkURL = normalizeArtworkURL(it.artwork())
	}
	tracks, err := c.fetchTracksPage(ctx, base+"/tracks?limit=100")
	if err != nil {
		if detail.Title != "" {
			return detail, nil
		}
		return searchDetail{}, err
	}
	detail.Tracks = tracks
	if detail.Title == "" {
		detail.Title = "Album"
	}
	return detail, nil
}

func (c *Client) fetchPlaylistDetail(ctx context.Context, storefront, id string) (searchDetail, error) {
	base := "/v1/catalog/" + storefront + "/playlists/" + id
	detail := searchDetail{Type: "playlists"}
	if it, err := c.firstRow(ctx, base); err == nil && it != nil {
		detail.Title = cleanName(it.Attributes.Name)
		detail.Subtitle = cleanName(it.Attributes.CuratorName)
		detail.Description = cleanURL(it.Attributes.URL)
		detail.ArtworkURL = normalizeArtworkURL(it.artwork())
	}
	tracks, err := c.fetchTracksPage(ctx, base+"/tracks?limit=100")
	if err != nil {
		if detail.Title != "" {
			return detail, nil
		}
		return searchDetail{}, err
	}
	detail.Tracks = tracks
	if detail.Title == "" {
		detail.Title = "Playlist"
	}
	return detail, nil
}

func (c *Client) fetchArtistDetail(ctx context.Context, storefront, id string) (searchDetail, error) {
	base := "/v1/catalog/" + storefront + "/artists/" + id
	it, err := c.firstRow(ctx, base)
	if err != nil {
		return searchDetail{}, err
	}
	if it == nil {
		return searchDetail{}, backend.NewError("detail", backend.KindNotFound, 0, "artist not found")
	}
	detail := searchDetail{
		Type: "artists", Title: cleanName(it.Attributes.Name), Subtitle: it.genre(),
		Description: cleanURL(it.Attributes.URL), ArtworkURL: normalizeArtworkURL(it.artwork()),
	}
	if top, err := c.fetchTracksPageLimit(ctx, base+"/view/top-songs?limit=25", 25); err == nil {
		detail.Tracks = top
	}
	return detail, nil
}

func fallbackType(path string) string {
	if strings.HasPrefix(path, "/v1/me/library/") {
		return "library-songs"
	}
	return "songs"
}

func appendTracks(out []apiTrack, rows []amResource, fallback string) []apiTrack {
	for i := range rows {
		if t, ok := legacyTrack(&rows[i], fallback); ok {
			out = append(out, t)
		}
	}
	return out
}

func (c *Client) fetchTracksPage(ctx context.Context, path string) ([]apiTrack, error) {
	fallback := fallbackType(path)
	out := []apiTrack{}
	err := c.pages(ctx, path, func(rows []amResource) {
		out = appendTracks(out, rows, fallback)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) fetchTracksPageLimit(ctx context.Context, path string, limit int) ([]apiTrack, error) {
	var p amPage
	if _, err := c.runV3(ctx, path, &p); err != nil {
		return nil, err
	}
	rows := p.rows
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return appendTracks(make([]apiTrack, 0, len(rows)), rows, fallbackType(path)), nil
}
