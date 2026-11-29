package mpris

import (
	"context"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func value[T any](m map[string]dbus.Variant, k string) (T, bool) {
	v, ok := m[k].Value().(T)
	return v, ok
}

func bounded(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func label(s string) string { return bounded(text.Clean(bounded(s, 2048), 512), 512) }

func duration(us int64) time.Duration {
	return time.Duration(min(max(us, 0), (24*time.Hour).Microseconds())) * time.Microsecond
}

func artRef(s string) music.ArtworkRef {
	if len(s) > 4096 {
		return music.ArtworkRef{}
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil {
		return music.ArtworkRef{}
	}
	switch u.Scheme {
	case "https":
		if u.Host != "" {
			return music.ArtworkRef{URL: s, Origin: music.ArtUntrusted, Backend: "mpris"}
		}
	case "file":
		if u.Host == "" || u.Host == "localhost" {
			return music.ArtworkRef{URL: s, Origin: music.ArtFile, Backend: "mpris"}
		}
	}
	return music.ArtworkRef{}
}

func track(m map[string]dbus.Variant) (music.Track, bool) {
	id, ok := value[dbus.ObjectPath](m, "mpris:trackid")
	if !ok || len(id) > 512 || !id.IsValid() || id == "/org/mpris/MediaPlayer2/TrackList/NoTrack" {
		return music.Track{}, false
	}
	title, _ := value[string](m, "xesam:title")
	album, _ := value[string](m, "xesam:album")
	artists, _ := value[[]string](m, "xesam:artist")
	names := make([]string, 0, min(len(artists), 16))
	for _, a := range artists[:min(len(artists), 16)] {
		names = append(names, label(a))
	}
	length, _ := value[int64](m, "mpris:length")
	art, _ := value[string](m, "mpris:artUrl")
	return music.Track{
		Ref:   music.ItemRef{Kind: music.KindSong, Origin: music.OriginLocal, ID: string(id)},
		Title: label(title), Artist: bounded(strings.Join(names, ", "), 512), Album: label(album),
		Duration: duration(length), Art: artRef(art),
	}, true
}

func (c *client) Status(ctx context.Context, r backend.StatusRequest) (music.Status, error) {
	p, err := c.properties(ctx)
	if err != nil {
		return music.Status{}, err
	}
	var st music.Status
	st.ObservedAt = c.clock.Now()
	if meta, ok := value[map[string]dbus.Variant](p, "Metadata"); ok {
		st.Track, st.HasTrack = track(meta)
		st.Duration = st.Track.Duration
		st.Known |= music.FieldTrack
	}
	if state, ok := value[string](p, "PlaybackStatus"); ok {
		switch state {
		case "Stopped":
			st.Known |= music.FieldState
		case "Paused":
			st.State = music.StatePaused
			st.Known |= music.FieldState
		case "Playing":
			st.State = music.StatePlaying
			st.Known |= music.FieldState
		}
	}
	if rate, ok := value[float64](p, "Rate"); ok && !math.IsNaN(rate) && !math.IsInf(rate, 0) {
		st.Rate = rate
	}
	if pos, ok := value[int64](p, "Position"); ok {
		st.Position = duration(pos)
		st.Known |= music.FieldPosition
	}
	if v, ok := value[float64](p, "Volume"); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		st.Volume = int(math.Round(min(1, max(0, v)) * 100))
		st.Known |= music.FieldVolume
	}
	if v, ok := value[bool](p, "Shuffle"); ok {
		st.Shuffle = v
		st.Known |= music.FieldShuffle
	}
	if v, ok := value[string](p, "LoopStatus"); ok {
		switch v {
		case "Track":
			st.Repeat = music.RepeatOne
			st.Known |= music.FieldRepeat
		case "Playlist":
			st.Repeat = music.RepeatAll
			st.Known |= music.FieldRepeat
		case "None":
			st.Known |= music.FieldRepeat
		}
	}
	st.Known &= r.Want
	return st, nil
}

func (c *client) set(ctx context.Context, key string, v any) error {
	return c.command(ctx, props+".Set", player, key, dbus.MakeVariant(v))
}

func (c *client) changeVolume(ctx context.Context, v int, relative bool) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case c.volume <- struct{}{}:
		defer func() { <-c.volume }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	if relative {
		st, err := c.Status(ctx, backend.StatusRequest{Want: music.FieldVolume})
		if err != nil {
			return 0, err
		}
		if st.Known&music.FieldVolume == 0 {
			return 0, backend.ErrUnsupported
		}
		v = st.Volume + max(-100, min(100, v))
	}
	v = max(0, min(100, v))
	return v, c.set(ctx, "Volume", float64(v)/100)
}

func (c *client) AdjustVolume(ctx context.Context, d int) (int, error) {
	return c.changeVolume(ctx, d, true)
}

func (c *client) SetVolume(ctx context.Context, v int) (int, error) {
	return c.changeVolume(ctx, v, false)
}

func (c *client) Seek(ctx context.Context, pos time.Duration) error {
	st, err := c.Status(ctx, backend.StatusRequest{Want: music.FieldPosition | music.FieldTrack})
	if err != nil {
		return err
	}
	if !st.HasTrack || st.Known&music.FieldPosition == 0 {
		return backend.ErrUnsupported
	}
	end := 24 * time.Hour
	if st.Duration > 0 {
		end = st.Duration
	}
	return c.command(ctx, player+".Seek", (min(end, max(0, pos)) - st.Position).Microseconds())
}

func (c *client) ToggleShuffle(ctx context.Context) error {
	st, err := c.Status(ctx, backend.StatusRequest{Want: music.FieldShuffle})
	if err != nil {
		return err
	}
	if st.Known == 0 {
		return backend.ErrUnsupported
	}
	return c.set(ctx, "Shuffle", !st.Shuffle)
}

func (c *client) CycleRepeat(ctx context.Context) error {
	st, err := c.Status(ctx, backend.StatusRequest{Want: music.FieldRepeat})
	if err != nil {
		return err
	}
	if st.Known == 0 {
		return backend.ErrUnsupported
	}
	next := map[music.RepeatMode]string{music.RepeatOff: "Playlist", music.RepeatAll: "Track", music.RepeatOne: "None"}
	return c.set(ctx, "LoopStatus", next[st.Repeat])
}

func (c *client) Lyrics(ctx context.Context, t music.Track) (music.Lyrics, error) {
	p, err := c.properties(ctx)
	if err != nil {
		return music.Lyrics{}, err
	}
	m, _ := value[map[string]dbus.Variant](p, "Metadata")
	now, ok := track(m)
	if !ok || now.Ref != t.Ref {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	s, _ := value[string](m, "xesam:asText")
	var lines []string
	for line := range strings.SplitSeq(bounded(s, music.MaxLyricsBytes), "\n") {
		lines = append(lines, text.Clean(line, text.MaxLyricLine))
		if len(lines) == 5000 {
			break
		}
	}
	doc := music.ParseLyrics(strings.Join(lines, "\n"), "MPRIS")
	if doc.Text == "" {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	return doc, nil
}
