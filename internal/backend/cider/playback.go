package cider

import (
	"context"
	"encoding/json"
	"github.com/stiffis/lazycider/internal/backend"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

type nowPlayingResponse struct {
	Info struct {
		Name                string  `json:"name"`
		Artist              string  `json:"artistName"`
		Album               string  `json:"albumName"`
		DurationInMillis    int64   `json:"durationInMillis"`
		CurrentPlaybackTime float64 `json:"currentPlaybackTime"`
		RemainingTime       float64 `json:"remainingTime"`
		ShuffleMode         int     `json:"shuffleMode"`
		RepeatMode          int     `json:"repeatMode"`
		Play                struct {
			ID string `json:"id"`
		} `json:"playParams"`
		Artwork struct {
			URL string `json:"url"`
		} `json:"artwork"`
	} `json:"info"`
}

func (c *Client) NowPlaying(ctx context.Context) (music.NowPlaying, error) {
	body, err := c.get(ctx, prioPoll, "/api/v1/playback/now-playing")
	if err != nil {
		return music.NowPlaying{}, err
	}

	var resp nowPlayingResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return music.NowPlaying{}, protocol("invalid response body")
	}

	np := music.NowPlaying{
		TrackID:      strings.TrimSpace(resp.Info.Play.ID),
		Track:        text.Clean(resp.Info.Name, text.MaxName),
		Artist:       text.Clean(resp.Info.Artist, text.MaxName),
		Album:        text.Clean(resp.Info.Album, text.MaxName),
		ArtworkURL:   normalizeArtworkURL(resp.Info.Artwork.URL),
		DurationMS:   resp.Info.DurationInMillis,
		CurrentSec:   resp.Info.CurrentPlaybackTime,
		RemainingSec: resp.Info.RemainingTime,
		ShuffleMode:  resp.Info.ShuffleMode,
		RepeatMode:   resp.Info.RepeatMode,
	}
	return np, nil
}

func (c *Client) Autoplay(ctx context.Context) (bool, error) {
	body, err := c.get(ctx, prioPoll, "/api/v1/playback/autoplay")
	if err != nil {
		return false, err
	}
	var obj struct {
		Status string `json:"status"`
		Value  bool   `json:"value"`
	}
	if err := json.Unmarshal(body, &obj); err != nil {
		return false, protocol("invalid response body")
	}
	return obj.Value, nil
}

func (c *Client) QueueHeadWithArtwork(ctx context.Context) (music.NowPlaying, error) {
	body, err := c.get(ctx, prioPoll, "/api/v1/playback/queue")
	if err != nil {
		return music.NowPlaying{}, err
	}

	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return music.NowPlaying{}, protocol("invalid response body")
	}

	for _, item := range raw {
		art := normalizeArtworkURL(extractArtworkURL(item))
		if art == "" {
			continue
		}
		trackID := strings.TrimSpace(extractMapString(item, "attributes", "playParams", "id"))
		if trackID == "" {
			trackID = strings.TrimSpace(extractMapString(item, "id"))
		}
		track := text.Clean(extractMapString(item, "attributes", "name"), text.MaxName)
		artist := text.Clean(extractMapString(item, "attributes", "artistName"), text.MaxName)
		album := text.Clean(extractMapString(item, "attributes", "albumName"), text.MaxName)
		return music.NowPlaying{
			TrackID:    trackID,
			Track:      track,
			Artist:     artist,
			Album:      album,
			ArtworkURL: art,
		}, nil
	}

	return music.NowPlaying{}, backend.NewError("queue", backend.KindNotFound, 0, "queue missing usable artwork")
}

func (c *Client) PlayItem(ctx context.Context, itemType, id string) error {
	t := strings.TrimSpace(itemType)
	if t == "" {
		t = "songs"
	}
	payload := map[string]string{
		"type": t,
		"id":   strings.TrimSpace(id),
	}
	if payload["id"] == "" {
		return backend.NewError("play", backend.KindUnsupported, 0, "missing item id")
	}
	_, err := c.post(ctx, "/api/v1/playback/play-item", payload)
	return err
}

func (c *Client) PlayURL(ctx context.Context, rawURL string) error {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return backend.NewError("play", backend.KindUnsupported, 0, "missing url")
	}
	_, err := c.post(ctx, "/api/v1/playback/play-url", map[string]string{"url": u})
	return err
}

func (c *Client) PlayLater(ctx context.Context, itemType, id string) error {
	t := strings.TrimSpace(itemType)
	if t == "" {
		t = "songs"
	}
	payload := map[string]string{
		"type": t,
		"id":   strings.TrimSpace(id),
	}
	if payload["id"] == "" {
		return backend.NewError("play", backend.KindUnsupported, 0, "missing item id")
	}
	_, err := c.post(ctx, "/api/v1/playback/play-later", payload)
	return err
}

func (c *Client) ClearQueue(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/queue/clear-queue", map[string]any{})
	return err
}

func (c *Client) ToggleShuffle(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/toggle-shuffle", map[string]any{})
	return err
}

func (c *Client) ToggleRepeat(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/toggle-repeat", map[string]any{})
	return err
}

func (c *Client) ToggleAutoplay(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/toggle-autoplay", map[string]any{})
	return err
}

func (c *Client) PlayPause(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/playpause", map[string]any{})
	return err
}

func (c *Client) IsPlaying(ctx context.Context) (bool, error) {
	body, err := c.get(ctx, prioPoll, "/api/v1/playback/is-playing")
	if err != nil {
		return false, err
	}
	var obj struct {
		Status    string `json:"status"`
		IsPlaying bool   `json:"is_playing"`
	}
	if err := json.Unmarshal(body, &obj); err != nil {
		return false, protocol("invalid response body")
	}
	return obj.IsPlaying, nil
}

func (c *Client) Next(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/next", map[string]any{})
	return err
}

func (c *Client) Previous(ctx context.Context) error {
	_, err := c.post(ctx, "/api/v1/playback/previous", map[string]any{})
	return err
}

func (c *Client) VolumePercent(ctx context.Context) (int, error) {
	body, err := c.get(ctx, prioControl, "/api/v1/playback/volume")
	if err != nil {
		return 0, err
	}
	var payload struct {
		Volume json.RawMessage `json:"volume"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, protocol("invalid response body")
	}
	raw := strings.Trim(string(payload.Volume), "\"")
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return 0, protocol("invalid playback volume")
	}
	return int(math.Round(v * 100)), nil
}

func (c *Client) SetVolumePercent(ctx context.Context, percent int) error {
	percent = max(0, min(100, percent))
	_, err := c.post(ctx, "/api/v1/playback/volume", map[string]any{"volume": float64(percent) / 100})
	return err
}

func (c *Client) QueueTracks(ctx context.Context) ([]music.LegacyTrack, int, error) {
	body, err := c.get(ctx, prioPoll, "/api/v1/playback/queue")
	if err != nil {
		return nil, -1, err
	}

	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, -1, protocol("invalid response body")
	}

	out := make([]music.LegacyTrack, 0, len(raw))
	currentIndex := -1
	for _, item := range raw {
		title := text.Clean(extractMapString(item, "attributes", "name"), text.MaxName)
		if title == "" {
			continue
		}
		artist := text.Clean(extractMapString(item, "attributes", "artistName"), text.MaxName)
		album := text.Clean(extractMapString(item, "attributes", "albumName"), text.MaxName)
		id := strings.TrimSpace(extractMapString(item, "attributes", "playParams", "id"))
		if id == "" {
			id = strings.TrimSpace(extractMapString(item, "id"))
		}
		dur, _ := anyToInt64(extractMapAny(item, "attributes", "durationInMillis"))
		url := strings.TrimSpace(extractMapString(item, "attributes", "url"))

		isCurrent := false
		if st, ok := extractMapAny(item, "_state").(map[string]any); ok {
			if v, ok := anyToInt64(st["current"]); ok {
				if v == 2 {
					isCurrent = true
				}
			}
			if s, ok := st["current"].(string); ok && strings.EqualFold(strings.TrimSpace(s), "current") {
				isCurrent = true
			}
		}
		out = append(out, music.LegacyTrack{ID: id, Title: title, Artist: artist, Album: album, DurationMS: dur, URL: url})
		if isCurrent && currentIndex < 0 {
			currentIndex = len(out) - 1
		}
	}

	return out, currentIndex, nil
}

func PlaylistTrackURL(playlistURL, trackID string) string {
	base := strings.TrimSpace(playlistURL)
	id := strings.TrimSpace(trackID)
	if base == "" || id == "" {
		return ""
	}
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	q := u.Query()
	q.Set("i", id)
	u.RawQuery = q.Encode()
	return u.String()
}

func extractArtworkURL(m map[string]any) string {
	if v := extractMapString(m, "attributes", "artwork", "url"); v != "" {
		return v
	}
	if v := extractMapString(m, "artwork", "url"); v != "" {
		return v
	}
	if v := extractMapString(m, "assets", "0", "artworkURL"); v != "" {
		return v
	}
	return ""
}
