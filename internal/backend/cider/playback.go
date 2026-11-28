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

const (
	nowPlayingPath = "/api/v1/playback/now-playing"
	isPlayingPath  = "/api/v1/playback/is-playing"
	autoplayPath   = "/api/v1/playback/autoplay"
	volumePath     = "/api/v1/playback/volume"
)

func held[T any](c *Client, ctx context.Context, p prio, op string, f func(context.Context) (T, error)) (T, error) {
	var out T
	err := c.tr.hold(ctx, p, func(ctx context.Context) error {
		v, err := f(ctx)
		out = v
		return err
	})
	if err != nil {
		var zero T
		return zero, c.fail(op, err)
	}
	return out, nil
}

func (c *Client) read(ctx context.Context, path string, v any) error {
	_, err := c.fetch(ctx, path, maxPlaybackBody, playbackDecoder(path, v))
	return err
}

func (c *Client) readNowPlaying(ctx context.Context) (music.NowPlaying, error) {
	var resp nowPlayingResponse
	if err := c.read(ctx, nowPlayingPath, &resp); err != nil {
		return music.NowPlaying{}, err
	}
	return nowPlayingFrom(&resp), nil
}

func (c *Client) readAutoplay(ctx context.Context) (bool, error) {
	var obj struct {
		Value bool `json:"value"`
	}
	err := c.read(ctx, autoplayPath, &obj)
	return obj.Value, err
}

func (c *Client) readIsPlaying(ctx context.Context) (bool, error) {
	var obj struct {
		IsPlaying bool `json:"is_playing"`
	}
	err := c.read(ctx, isPlayingPath, &obj)
	return obj.IsPlaying, err
}

func (c *Client) readMode(ctx context.Context, path string) (int, error) {
	var obj struct {
		Value float64 `json:"value"`
	}
	if err := c.read(ctx, path, &obj); err != nil {
		return 0, err
	}
	if math.IsNaN(obj.Value) || obj.Value < 0 || obj.Value > 2 {
		return 0, protocol("invalid playback mode")
	}
	return int(obj.Value), nil
}

func (c *Client) readVolume(ctx context.Context) (int, error) {
	var payload struct {
		Volume json.RawMessage `json:"volume"`
	}
	if err := c.read(ctx, volumePath, &payload); err != nil {
		return 0, err
	}
	raw := strings.Trim(string(payload.Volume), "\"")
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return 0, protocol("invalid playback volume")
	}
	return int(math.Round(v * 100)), nil
}

func (c *Client) writeVolume(ctx context.Context, percent int) error {
	percent = max(0, min(100, percent))
	_, err := c.push(ctx, volumePath, map[string]any{"volume": float64(percent) / 100}, nil)
	return err
}

func (c *Client) NowPlaying(ctx context.Context) (music.NowPlaying, error) {
	return held(c, ctx, prioPoll, opFor(nowPlayingPath), c.readNowPlaying)
}

func (c *Client) Autoplay(ctx context.Context) (bool, error) {
	return held(c, ctx, prioPoll, opFor(autoplayPath), c.readAutoplay)
}

func (c *Client) IsPlaying(ctx context.Context) (bool, error) {
	return held(c, ctx, prioPoll, opFor(isPlayingPath), c.readIsPlaying)
}

func (c *Client) VolumePercent(ctx context.Context) (int, error) {
	return held(c, ctx, prioControl, opFor(volumePath), c.readVolume)
}

func (c *Client) SetVolumePercent(ctx context.Context, percent int) error {
	_, err := held(c, ctx, prioControl, opFor(volumePath), func(ctx context.Context) (struct{}, error) {
		return struct{}{}, c.writeVolume(ctx, percent)
	})
	return err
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

func (c *Client) queueRows(ctx context.Context) ([]amResource, error) {
	var rows []amResource
	err := c.get(ctx, prioPoll, "/api/v1/playback/queue", maxQueueBody, func(b []byte) error {
		var err error
		rows, err = decodeQueue(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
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

func (c *Client) Next(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/next", map[string]any{})
	return err
}

func (c *Client) Previous(ctx context.Context) error {
	err := c.post(ctx, "/api/v1/playback/previous", map[string]any{})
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
