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

func statusFromNowPlaying(np playerResponse, at time.Time, want music.FieldMask) music.Status {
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
		st.Repeat = repeatMode(np.RepeatMode)
		st.Known |= music.FieldRepeat
	}
	return st
}

const inferTol = time.Second

func (a *Adapter) Status(ctx context.Context, req backend.StatusRequest) (music.Status, error) {
	var st music.Status
	err := a.c.tr.hold(ctx, prioPoll, func(ctx context.Context) error {
		np, err := a.c.readNowPlaying(ctx)
		if err != nil {
			return err
		}
		st = statusFromNowPlaying(np, a.clock.Now(), req.Want)
		a.secondary(ctx, &st, req)
		return nil
	})
	if err != nil {
		return music.Status{}, a.c.fail("status", err)
	}
	return st, nil
}

func (a *Adapter) inferState(st *music.Status, req backend.StatusRequest) bool {
	e := req.Expect
	if !a.infer || e == nil || !st.HasTrack || st.Track.Ref.ID == "" {
		return false
	}
	if !e.Consistent(st.Track.Ref.ID, st.Position, st.ObservedAt, inferTol) {
		return false
	}
	st.State = e.State
	st.Known |= music.FieldState
	st.Inferred |= music.FieldState
	return true
}

func (a *Adapter) secondary(ctx context.Context, st *music.Status, req backend.StatusRequest) {
	want := req.Want
	if want&music.FieldAutoplay != 0 {
		if v, err := a.c.readAutoplay(ctx); err == nil {
			st.Autoplay = v
			st.Known |= music.FieldAutoplay
		}
	}
	if want&music.FieldState != 0 && !a.inferState(st, req) {
		if playing, err := a.c.readIsPlaying(ctx); err == nil {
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
		if v, err := a.c.readVolume(ctx); err == nil {
			st.Volume = v
			st.Known |= music.FieldVolume
		}
	}
	if st.HasTrack {
		return
	}
	if want&music.FieldShuffle != 0 {
		st.Known &^= music.FieldShuffle
		if v, err := a.c.readMode(ctx, "/api/v1/playback/shuffle-mode"); err == nil {
			st.Shuffle = v != 0
			st.Known |= music.FieldShuffle
		}
	}
	if want&music.FieldRepeat != 0 {
		st.Known &^= music.FieldRepeat
		if v, err := a.c.readMode(ctx, "/api/v1/playback/repeat-mode"); err == nil {
			st.Repeat = repeatMode(v)
			st.Known |= music.FieldRepeat
		}
	}
}

func repeatMode(v int) music.RepeatMode {
	switch v {
	case 0:
		return music.RepeatOff
	case 1:
		return music.RepeatOne
	}
	return music.RepeatAll
}

func (a *Adapter) PlayPause(ctx context.Context) error { return a.c.PlayPause(ctx) }

func (a *Adapter) Next(ctx context.Context) error { return a.c.Next(ctx) }

func (a *Adapter) Previous(ctx context.Context) error { return a.c.Previous(ctx) }

func clampPercent(p int) int { return max(0, min(100, p)) }

func (a *Adapter) AdjustVolume(ctx context.Context, delta int) (int, error) {
	var target int
	err := a.c.tr.hold(ctx, prioControl, func(ctx context.Context) error {
		current, err := a.c.readVolume(ctx)
		if err != nil {
			return err
		}
		target = clampPercent(current + delta)
		return a.c.writeVolume(ctx, target)
	})
	if err != nil {
		return 0, a.c.fail("volume", err)
	}
	return target, nil
}

func (a *Adapter) SetVolume(ctx context.Context, percent int) (int, error) {
	target := clampPercent(percent)
	if err := a.c.SetVolumePercent(ctx, target); err != nil {
		return 0, a.c.fail("volume", err)
	}
	return target, nil
}

func (a *Adapter) ToggleShuffle(ctx context.Context) error { return a.c.ToggleShuffle(ctx) }

func (a *Adapter) CycleRepeat(ctx context.Context) error { return a.c.ToggleRepeat(ctx) }

func (a *Adapter) ToggleAutoplay(ctx context.Context) error { return a.c.ToggleAutoplay(ctx) }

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
	if req.Item.IsZero() {
		req.Item = req.Container
	}
	typ, ok := playType(req.Item)
	if !ok {
		return backend.NewError("play", backend.KindUnsupported, 0, "item cannot be played")
	}
	id := strings.TrimSpace(req.Item.ID)
	return a.c.PlayItem(ctx, typ, id)
}

func trackFrom(t apiTrack) music.Track {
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

func tracksFrom(ts []apiTrack) []music.Track {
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
	items, current, err := a.c.QueueTracks(ctx)
	if err != nil {
		return music.Queue{Current: -1}, a.c.fail("queue", err)
	}
	return music.Queue{Items: tracksFrom(items), Current: current}.ResolveCurrent(""), nil
}

func (a *Adapter) Playlists(ctx context.Context) ([]music.Playlist, error) {
	pls, err := a.c.ListLibraryPlaylists(ctx)
	if err != nil {
		return nil, a.c.fail("playlists", err)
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
}

func (a *Adapter) Tracks(ctx context.Context, container music.ItemRef, page music.PageToken) (music.TrackPage, error) {
	if page != "" {
		return music.TrackPage{}, backend.NewError("tracks", backend.KindProtocol, 0, "unknown page token")
	}
	if container.Kind != music.KindPlaylist || container.Origin != music.OriginLibrary {
		return music.TrackPage{}, backend.NewError("tracks", backend.KindUnsupported, 0, "unsupported container")
	}
	ts, err := a.c.ListPlaylistTracks(ctx, container.ID)
	if err != nil {
		return music.TrackPage{}, a.c.fail("tracks", err)
	}
	return music.TrackPage{Tracks: tracksFrom(ts), Total: len(ts)}, nil
}

func itemFrom(r searchHit) music.Item {
	sub := r.Artist
	if strings.TrimSpace(sub) == "" {
		sub = r.Album
	}
	return music.Item{Ref: refFor(r.Type, r.ID), Title: r.Title, Subtitle: sub, Art: artRef(r.ArtworkURL)}
}

func itemsFrom(rs []searchHit) []music.Item {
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
	buckets, err := a.c.SearchAll(ctx, q.Text, q.Limit)
	if err != nil {
		return music.SearchResults{}, a.c.fail("search", err)
	}
	var res music.SearchResults
	if songs := buckets["songs"]; songs != nil {
		res.Songs = make([]music.Track, len(songs))
		for i, r := range songs {
			t := trackFrom(apiTrack{ID: r.ID, Type: r.Type, Title: r.Title, Artist: r.Artist, Album: r.Album, DurationMS: r.DurationMS})
			t.Art = artRef(r.ArtworkURL)
			res.Songs[i] = t
		}
	}
	res.Artists = itemsFrom(buckets["artists"])
	res.Albums = itemsFrom(buckets["albums"])
	res.Playlists = itemsFrom(buckets["playlists"])
	return res, nil
}

func (a *Adapter) Detail(ctx context.Context, ref music.ItemRef) (music.Detail, error) {
	typ, ok := typeName(ref)
	if !ok || (ref.Kind != music.KindAlbum && ref.Kind != music.KindArtist && ref.Kind != music.KindPlaylist) {
		return music.Detail{}, backend.NewError("detail", backend.KindUnsupported, 0, "detail not supported for this item")
	}
	d, err := a.c.SearchDetail(ctx, typ, ref.ID)
	if err != nil {
		return music.Detail{}, a.c.fail("detail", err)
	}
	return music.Detail{
		Ref:      ref,
		Title:    d.Title,
		Subtitle: d.Subtitle,
		WebURL:   d.Description,
		Art:      artRef(d.ArtworkURL),
		Tracks:   tracksFrom(d.Tracks),
	}, nil
}

func (a *Adapter) Lyrics(ctx context.Context, t music.Track) (music.Lyrics, error) {
	id := strings.TrimSpace(t.Ref.ID)
	if id == "" {
		return music.Lyrics{}, music.ErrMissingTrack
	}
	doc, err := a.c.LyricsDocument(ctx, id)
	if errors.Is(err, ErrEmptyLyrics) {
		return music.Lyrics{}, music.ErrNoLyrics
	}
	return doc, a.c.fail("lyrics", err)
}
