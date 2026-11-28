package cider

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
)

func secondsToDuration(s float64) time.Duration {
	if math.IsNaN(s) {
		return 0
	}
	ns := math.Round(s * 1e9)
	if ns >= math.MaxInt64 {
		return time.Duration(math.MaxInt64)
	}
	if ns <= math.MinInt64 {
		return time.Duration(math.MinInt64)
	}
	return time.Duration(ns)
}

func millisToDuration(ms int64) time.Duration {
	const limit = math.MaxInt64 / int64(time.Millisecond)
	switch {
	case ms > limit:
		return time.Duration(math.MaxInt64)
	case ms < -limit:
		return time.Duration(math.MinInt64)
	}
	return time.Duration(ms) * time.Millisecond
}

func artRef(url string) music.ArtworkRef {
	if url == "" {
		return music.ArtworkRef{}
	}
	return music.ArtworkRef{URL: url, Origin: music.ArtBackend, Backend: kindName}
}

func statusFromNowPlaying(np music.NowPlaying, at time.Time, want music.FieldMask) music.Status {
	st := music.Status{ObservedAt: at, Known: music.FieldTrack | music.FieldPosition}
	st.HasTrack = np.TrackID != "" || np.Track != ""
	st.Track = music.Track{
		Ref:      songRef(np.TrackID),
		Title:    np.Track,
		Artist:   np.Artist,
		Album:    np.Album,
		Art:      artRef(np.ArtworkURL),
		Playable: np.TrackID != "",
	}
	total := float64(np.DurationMS) / 1000.0
	if total <= 0 && np.RemainingSec > 0 {
		total = np.CurrentSec + np.RemainingSec
	}
	if total > 0 {
		st.Duration = secondsToDuration(total)
	}
	st.Track.Duration = st.Duration
	st.Position = max(0, secondsToDuration(np.CurrentSec))
	if want&music.FieldShuffle != 0 {
		st.Shuffle = np.ShuffleMode != 0
		st.Known |= music.FieldShuffle
	}
	if want&music.FieldRepeat != 0 {
		switch np.RepeatMode {
		case 0:
			st.Repeat = music.RepeatOff
		case 1:
			st.Repeat = music.RepeatOne
		default:
			st.Repeat = music.RepeatAll
		}
		st.Known |= music.FieldRepeat
	}
	return st
}

func (a *Adapter) Status(ctx context.Context, req backend.StatusRequest) (music.Status, error) {
	return call(ctx, func() (music.Status, error) { return a.status(req.Want) })
}

func (a *Adapter) status(want music.FieldMask) (music.Status, error) {
	np, err := a.c.NowPlaying()
	at := a.clock.Now()
	if err != nil {
		return music.Status{}, err
	}
	st := statusFromNowPlaying(np, at, want)
	if want&music.FieldAutoplay != 0 {
		if v, err := a.c.Autoplay(); err == nil {
			st.Autoplay = v
			st.Known |= music.FieldAutoplay
		}
	}
	if want&music.FieldState != 0 {
		if playing, err := a.c.IsPlaying(); err == nil {
			switch {
			case playing:
				st.State = music.StatePlaying
			case st.HasTrack:
				st.State = music.StatePaused
			default:
				st.State = music.StateStopped
			}
			st.Known |= music.FieldState
		}
	}
	if want&music.FieldVolume != 0 {
		if v, err := a.c.VolumePercent(); err == nil {
			st.Volume = v
			st.Known |= music.FieldVolume
		}
	}
	return st, nil
}

func (a *Adapter) PlayPause(ctx context.Context) error { return do(ctx, a.c.PlayPause) }

func (a *Adapter) Next(ctx context.Context) error { return do(ctx, a.c.Next) }

func (a *Adapter) Previous(ctx context.Context) error { return do(ctx, a.c.Previous) }

func clampPercent(p int) int { return max(0, min(100, p)) }

func (a *Adapter) AdjustVolume(ctx context.Context, delta int) (int, error) {
	return call(ctx, func() (int, error) {
		a.volMu.Lock()
		defer a.volMu.Unlock()
		current, err := a.c.VolumePercent()
		if err != nil {
			return 0, err
		}
		target := clampPercent(current + delta)
		return target, a.c.SetVolumePercent(target)
	})
}

func (a *Adapter) SetVolume(ctx context.Context, percent int) (int, error) {
	return call(ctx, func() (int, error) {
		a.volMu.Lock()
		defer a.volMu.Unlock()
		target := clampPercent(percent)
		return target, a.c.SetVolumePercent(target)
	})
}

func (a *Adapter) ToggleShuffle(ctx context.Context) error { return do(ctx, a.c.ToggleShuffle) }

func (a *Adapter) CycleRepeat(ctx context.Context) error { return do(ctx, a.c.ToggleRepeat) }

func (a *Adapter) ToggleAutoplay(ctx context.Context) error { return do(ctx, a.c.ToggleAutoplay) }

func (a *Adapter) CanPlay(ref music.ItemRef) bool {
	_, ok := playType(ref)
	return ok
}

func playType(ref music.ItemRef) (string, bool) {
	if !playable(ref.Kind) || !validID(strings.TrimSpace(ref.ID)) {
		return "", false
	}
	return typeName(ref)
}

func (a *Adapter) Play(ctx context.Context, req music.PlayRequest) error {
	typ, ok := playType(req.Item)
	if !ok {
		return backend.NewError("play", backend.KindUnsupported, 0, "item cannot be played")
	}
	id := strings.TrimSpace(req.Item.ID)
	return do(ctx, func() error { return a.c.PlayItem(typ, id) })
}

func trackFrom(t music.LegacyTrack) music.Track {
	ref := refFor(t.Type, t.ID)
	if t.Type == "" {
		ref = songRef(t.ID)
	}
	return music.Track{
		Ref:      ref,
		Title:    t.Title,
		Artist:   t.Artist,
		Album:    t.Album,
		Duration: millisToDuration(t.DurationMS),
		Playable: playable(ref.Kind) && ref.ID != "",
	}
}

func tracksFrom(ts []music.LegacyTrack) []music.Track {
	if ts == nil {
		return nil
	}
	out := make([]music.Track, len(ts))
	for i, t := range ts {
		out[i] = trackFrom(t)
	}
	return out
}

func (a *Adapter) Queue(ctx context.Context) (music.Queue, error) {
	return call(ctx, func() (music.Queue, error) {
		items, current, err := a.c.QueueTracks()
		if err != nil {
			return music.Queue{Current: -1}, err
		}
		return music.Queue{Items: tracksFrom(items), Current: current}.ResolveCurrent(""), nil
	})
}

func (a *Adapter) Playlists(ctx context.Context) ([]music.Playlist, error) {
	return call(ctx, func() ([]music.Playlist, error) {
		pls, err := a.c.ListLibraryPlaylists()
		if err != nil {
			return nil, err
		}
		out := make([]music.Playlist, len(pls))
		for i, p := range pls {
			out[i] = music.Playlist{
				Ref:  music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: p.ID},
				Name: p.Name,
				Art:  artRef(p.ArtworkURL),
			}
		}
		return out, nil
	})
}

func (a *Adapter) Tracks(ctx context.Context, container music.ItemRef, page music.PageToken) (music.TrackPage, error) {
	if page != "" {
		return music.TrackPage{}, backend.NewError("tracks", backend.KindProtocol, 0, "unknown page token")
	}
	if container.Kind != music.KindPlaylist || container.Origin != music.OriginLibrary {
		return music.TrackPage{}, backend.NewError("tracks", backend.KindUnsupported, 0, "unsupported container")
	}
	return call(ctx, func() (music.TrackPage, error) {
		ts, err := a.c.ListPlaylistTracks(container.ID)
		if err != nil {
			return music.TrackPage{}, err
		}
		return music.TrackPage{Tracks: tracksFrom(ts), Total: len(ts)}, nil
	})
}

func itemFrom(r music.SearchResult) music.Item {
	sub := r.Artist
	if strings.TrimSpace(sub) == "" {
		sub = r.Album
	}
	return music.Item{Ref: refFor(r.Type, r.ID), Title: r.Title, Subtitle: sub, Art: artRef(r.ArtworkURL)}
}

func itemsFrom(rs []music.SearchResult) []music.Item {
	if rs == nil {
		return nil
	}
	out := make([]music.Item, len(rs))
	for i, r := range rs {
		out[i] = itemFrom(r)
	}
	return out
}

func (a *Adapter) Search(ctx context.Context, q music.SearchQuery) (music.SearchResults, error) {
	return call(ctx, func() (music.SearchResults, error) {
		buckets, err := a.c.SearchAll(q.Text, q.Limit)
		if err != nil {
			return music.SearchResults{}, err
		}
		var res music.SearchResults
		if songs := buckets["songs"]; songs != nil {
			res.Songs = make([]music.Track, len(songs))
			for i, r := range songs {
				t := trackFrom(music.LegacyTrack{ID: r.ID, Type: r.Type, Title: r.Title, Artist: r.Artist, Album: r.Album, DurationMS: r.DurationMS})
				t.Art = artRef(r.ArtworkURL)
				res.Songs[i] = t
			}
		}
		res.Artists = itemsFrom(buckets["artists"])
		res.Albums = itemsFrom(buckets["albums"])
		res.Playlists = itemsFrom(buckets["playlists"])
		return res, nil
	})
}

func (a *Adapter) Detail(ctx context.Context, ref music.ItemRef) (music.Detail, error) {
	typ, ok := typeName(ref)
	if !ok || (ref.Kind != music.KindAlbum && ref.Kind != music.KindArtist && ref.Kind != music.KindPlaylist) {
		return music.Detail{}, backend.NewError("detail", backend.KindUnsupported, 0, "detail not supported for this item")
	}
	return call(ctx, func() (music.Detail, error) {
		d, err := a.c.SearchDetail(typ, ref.ID)
		if err != nil {
			return music.Detail{}, err
		}
		return music.Detail{
			Ref:      ref,
			Title:    d.Title,
			Subtitle: d.Subtitle,
			WebURL:   d.Description,
			Art:      artRef(d.ArtworkURL),
			Tracks:   tracksFrom(d.Tracks),
		}, nil
	})
}

func (a *Adapter) Lyrics(ctx context.Context, t music.Track) (music.Lyrics, error) {
	id := strings.TrimSpace(t.Ref.ID)
	if id == "" {
		return music.Lyrics{}, music.ErrMissingTrack
	}
	return call(ctx, func() (music.Lyrics, error) {
		doc, err := a.c.LyricsDocument(id)
		if errors.Is(err, ErrEmptyLyrics) {
			return music.Lyrics{}, music.ErrNoLyrics
		}
		return doc, err
	})
}
