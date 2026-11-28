package cider

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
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

func playbackDecoder(path string, v any) func([]byte) error {
	return func(b []byte) error {
		if err := shapeOf(path, b); err != nil {
			return err
		}
		if err := json.Unmarshal(b, v); err != nil {
			return protocol("invalid response body")
		}
		return nil
	}
}

func (c *Client) NowPlaying(ctx context.Context) (music.NowPlaying, error) {
	const path = "/api/v1/playback/now-playing"
	var resp nowPlayingResponse
	if err := c.get(ctx, prioPoll, path, maxPlaybackBody, playbackDecoder(path, &resp)); err != nil {
		return music.NowPlaying{}, err
	}
	return nowPlayingFrom(&resp), nil
}

func nowPlayingFrom(resp *nowPlayingResponse) music.NowPlaying {
	np := music.NowPlaying{
		TrackID:      cleanID(resp.Info.Play.ID),
		Track:        cleanName(resp.Info.Name),
		Artist:       cleanName(resp.Info.Artist),
		Album:        cleanName(resp.Info.Album),
		ArtworkURL:   normalizeArtworkURL(resp.Info.Artwork.URL),
		DurationMS:   resp.Info.DurationInMillis,
		CurrentSec:   resp.Info.CurrentPlaybackTime,
		RemainingSec: resp.Info.RemainingTime,
		ShuffleMode:  resp.Info.ShuffleMode,
		RepeatMode:   resp.Info.RepeatMode,
	}
	return np
}

func (c *Client) Autoplay(ctx context.Context) (bool, error) {
	const path = "/api/v1/playback/autoplay"
	var obj struct {
		Value bool `json:"value"`
	}
	if err := c.get(ctx, prioPoll, path, maxPlaybackBody, playbackDecoder(path, &obj)); err != nil {
		return false, err
	}
	return obj.Value, nil
}

func (c *Client) queueRows(ctx context.Context) ([]amResource, error) {
	var rows []amResource
	err := c.get(ctx, prioPoll, "/api/v1/playback/queue", maxQueueBody, func(b []byte) error {
		var err error
		rows, err = decodeQueue(b)
		return err
	})
	return rows, err
}

func (c *Client) QueueHeadWithArtwork(ctx context.Context) (music.NowPlaying, error) {
	rows, err := c.queueRows(ctx)
	if err != nil {
		return music.NowPlaying{}, err
	}
	for i := range rows {
		it := &rows[i]
		art := normalizeArtworkURL(it.artwork())
		if art == "" {
			continue
		}
		return music.NowPlaying{
			TrackID:    it.trackID(),
			Track:      cleanName(it.Attributes.Name),
			Artist:     cleanName(it.Attributes.ArtistName),
			Album:      cleanName(it.Attributes.AlbumName),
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
	err := c.post(ctx, "/api/v1/playback/play-item", payload)
	return err
}

func (c *Client) PlayURL(ctx context.Context, rawURL string) error {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return backend.NewError("play", backend.KindUnsupported, 0, "missing url")
	}
	err := c.post(ctx, "/api/v1/playback/play-url", map[string]string{"url": u})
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
	err := c.post(ctx, "/api/v1/playback/play-later", payload)
	return err
}

func (c *Client) ClearQueue(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/queue/clear-queue", map[string]any{})
	return err
}

func (c *Client) ToggleShuffle(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/toggle-shuffle", map[string]any{})
	return err
}

func (c *Client) ToggleRepeat(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/toggle-repeat", map[string]any{})
	return err
}

func (c *Client) ToggleAutoplay(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/toggle-autoplay", map[string]any{})
	return err
}

func (c *Client) PlayPause(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/playpause", map[string]any{})
	return err
}

func (c *Client) IsPlaying(ctx context.Context) (bool, error) {
	const path = "/api/v1/playback/is-playing"
	var obj struct {
		IsPlaying bool `json:"is_playing"`
	}
	if err := c.get(ctx, prioPoll, path, maxPlaybackBody, playbackDecoder(path, &obj)); err != nil {
		return false, err
	}
	return obj.IsPlaying, nil
}

func (c *Client) Next(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/next", map[string]any{})
	return err
}

func (c *Client) Previous(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/previous", map[string]any{})
	return err
}

func (c *Client) VolumePercent(ctx context.Context) (int, error) {
	const path = "/api/v1/playback/volume"
	var payload struct {
		Volume json.RawMessage `json:"volume"`
	}
	if err := c.get(ctx, prioControl, path, maxPlaybackBody, playbackDecoder(path, &payload)); err != nil {
		return 0, err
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
	err := c.post(ctx, "/api/v1/playback/volume", map[string]any{"volume": float64(percent) / 100})
	return err
}

func (c *Client) QueueTracks(ctx context.Context) ([]music.LegacyTrack, int, error) {
	rows, err := c.queueRows(ctx)
	if err != nil {
		return nil, -1, err
	}
	out, current := queueTracksFrom(rows)
	return out, current, nil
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

func queueTracksFrom(rows []amResource) ([]music.LegacyTrack, int) {
	out := make([]music.LegacyTrack, 0, len(rows))
	currentIndex := -1
	for i := range rows {
		it := &rows[i]
		title := cleanName(it.Attributes.Name)
		if title == "" {
			continue
		}
		out = append(out, music.LegacyTrack{
			ID: it.trackID(), Title: title,
			Artist:     cleanName(it.Attributes.ArtistName),
			Album:      cleanName(it.Attributes.AlbumName),
			DurationMS: int64(it.Attributes.Duration),
			URL:        cleanURL(it.Attributes.URL),
		})
		if bool(it.State.Current) && currentIndex < 0 {
			currentIndex = len(out) - 1
		}
	}
	return out, currentIndex
}
