package fake

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	EndpointStatus   = "status"
	EndpointVolume   = "volume"
	EndpointAutoplay = "autoplay"
	EndpointQueue    = "queue"
	EndpointControl  = "control"
	EndpointLibrary  = "library"
	EndpointCatalog  = "catalog"
	EndpointLyrics   = "lyrics"
	EndpointArtwork  = "artwork"
)

const Token = "SENTINEL-kit-5d2e91"

const (
	hostilePayload = "\x1b]52;c;SGVsbG8=\x07\x1b[2J\u009b31m‮⁦\U0010eeee̅̅̅̅\x1bP+q\x1b\\\x1b_Ga=T\x1b\\\r\n\t"
	maxPageSize    = 100
	defaultLimit   = 25
	watchBuffer    = 8
	lyricsSource   = "fake"
)

type Options struct {
	Kind      string
	Without   caps.Set
	Narrow    caps.Set
	Latency   time.Duration
	Serialize bool
	Clock     clock.Clock
	PageSize  int
	Playlists int
}

type Backend struct {
	opts   Options
	clk    clock.Clock
	token  secret.Secret
	slot   chan struct{}
	facets backend.Facets

	mu        sync.Mutex
	calls     map[string]int
	fail      map[string]backend.ErrKind
	hang      map[string]bool
	inflight  int
	maxFlight int
	hostile   bool
	closed    bool
	watchers  map[chan music.Change]struct{}

	track    music.Track
	hasTrack bool
	playing  bool
	pos      time.Duration
	at       time.Time
	volume   int
	shuffle  bool
	repeat   music.RepeatMode
	autoplay bool
	queue    []music.Track
	current  int
	played   []music.Item
	ratings  map[music.ItemRef]int
	inLib    map[music.ItemRef]bool

	known     map[music.ItemRef]music.Track
	playlists []music.Playlist
	lists     map[music.ItemRef][]music.Track
	songs     []music.Track
	catalog   []music.Track
	albums    []music.Item
	artists   []music.Item
	cplists   []music.Item
	details   map[music.ItemRef]music.Detail
	art       map[string][]byte
}

func New(o Options) *Backend {
	if o.Kind == "" {
		o.Kind = "fake"
	}
	if o.PageSize <= 0 || o.PageSize > maxPageSize {
		o.PageSize = 10
	}
	if o.Playlists <= 0 {
		o.Playlists = 3
	}
	b := &Backend{
		opts:     o,
		clk:      o.Clock,
		calls:    map[string]int{},
		fail:     map[string]backend.ErrKind{},
		hang:     map[string]bool{},
		watchers: map[chan music.Change]struct{}{},
		volume:   50,
		current:  -1,
		ratings:  map[music.ItemRef]int{},
		inLib:    map[music.ItemRef]bool{},
		known:    map[music.ItemRef]music.Track{},
		lists:    map[music.ItemRef][]music.Track{},
		details:  map[music.ItemRef]music.Detail{},
		art:      map[string][]byte{},
	}
	if b.clk == nil {
		b.clk = clock.Real{}
	}
	if o.Serialize {
		b.slot = make(chan struct{}, 1)
	}
	b.token, _ = secret.New(Token)
	b.seed()
	b.facets = b.buildFacets()
	return b
}

func (b *Backend) buildFacets() backend.Facets {
	w := b.opts.Without
	f := backend.Facets{Player: b}
	set := func(c caps.Set, assign func()) {
		if w&c == 0 {
			assign()
		}
	}
	set(caps.Volume, func() { f.Volume = b })
	set(caps.Seek, func() { f.Seeker = b })
	set(caps.Shuffle|caps.Repeat, func() { f.Modes = b })
	set(caps.Autoplay, func() { f.Autoplay = b })
	set(caps.Play, func() { f.Starter = b })
	set(caps.Enqueue, func() { f.Enqueuer = b })
	set(caps.Queue, func() { f.Queue = b })
	set(caps.QueueEdit, func() { f.QueueEd = b })
	set(caps.Library, func() { f.Library = b })
	set(caps.LibrarySections, func() { f.Sections = b })
	set(caps.Catalog, func() { f.Catalog = b })
	set(caps.Browse, func() { f.Browse = b })
	set(caps.RecentlyPlayed, func() { f.History = b })
	set(caps.Lyrics, func() { f.Lyrics = b })
	set(caps.ArtworkBytes, func() { f.Artwork = b })
	set(caps.Rating, func() { f.Rater = b })
	set(caps.Watch, func() { f.Watch = b })
	return f
}

func artFor(id string) music.ArtworkRef {
	return music.ArtworkRef{Key: "fake:" + id, Origin: music.ArtBackend, Backend: "fake"}
}

func song(origin music.Origin, id, title, artist, album string, dur time.Duration) music.Track {
	return music.Track{
		Ref:   music.ItemRef{Kind: music.KindSong, Origin: origin, ID: id},
		Title: title, Artist: artist, Album: album, Genre: "Test",
		Duration: dur, Art: artFor(id), Playable: true,
	}
}

func (b *Backend) seed() {
	for p := 1; p <= b.opts.Playlists; p++ {
		ref := music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: fmt.Sprintf("p.%d", p)}
		b.playlists = append(b.playlists, music.Playlist{Ref: ref, Name: fmt.Sprintf("Playlist %d", p), Curator: "Me", Art: artFor(ref.ID)})
		n := 4 + p*7
		tracks := make([]music.Track, 0, n)
		for j := 1; j <= n; j++ {
			t := song(music.OriginLibrary, fmt.Sprintf("i.%d.%d", p, j), fmt.Sprintf("Song %d of list %d", j, p), fmt.Sprintf("Artist %d", (p+j)%5), fmt.Sprintf("Album %d", (p*j)%4), time.Duration(120+p*j)*time.Second)
			tracks = append(tracks, t)
			b.known[t.Ref] = t
		}
		b.lists[ref] = tracks
		b.songs = append(b.songs, tracks...)
		b.known[ref] = music.Track{Ref: ref, Title: b.playlists[p-1].Name}
	}
	for a := 1; a <= 3; a++ {
		aref := music.ItemRef{Kind: music.KindAlbum, Origin: music.OriginCatalog, ID: fmt.Sprintf("al.%d", a)}
		rref := music.ItemRef{Kind: music.KindArtist, Origin: music.OriginCatalog, ID: fmt.Sprintf("ar.%d", a)}
		cref := music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginCatalog, ID: fmt.Sprintf("pl.%d", a)}
		album := music.Item{Ref: aref, Title: fmt.Sprintf("Album %d", a), Subtitle: fmt.Sprintf("Artist %d", a), Art: artFor(aref.ID)}
		artist := music.Item{Ref: rref, Title: fmt.Sprintf("Artist %d", a), Subtitle: "Test", Art: artFor(rref.ID)}
		cpl := music.Item{Ref: cref, Title: fmt.Sprintf("Editorial %d", a), Subtitle: "Fake Music", Art: artFor(cref.ID)}
		b.albums, b.artists, b.cplists = append(b.albums, album), append(b.artists, artist), append(b.cplists, cpl)
		var tracks []music.Track
		for j := 1; j <= 5; j++ {
			t := song(music.OriginCatalog, fmt.Sprintf("c.%d.%d", a, j), fmt.Sprintf("Catalog song %d.%d", a, j), artist.Title, album.Title, time.Duration(180+j)*time.Second)
			tracks = append(tracks, t)
			b.known[t.Ref] = t
		}
		b.catalog = append(b.catalog, tracks...)
		for _, it := range []music.Item{album, artist, cpl} {
			b.known[it.Ref] = music.Track{Ref: it.Ref, Title: it.Title}
		}
		b.details[aref] = music.Detail{Ref: aref, Title: album.Title, Subtitle: album.Subtitle, Art: album.Art, Quality: music.Quality{Label: "Lossless", Codec: "ALAC", Lossless: true}, Tracks: tracks}
		b.details[cref] = music.Detail{Ref: cref, Title: cpl.Title, Subtitle: cpl.Subtitle, Art: cpl.Art, Tracks: tracks}
		b.details[rref] = music.Detail{Ref: rref, Title: artist.Title, Subtitle: artist.Subtitle, Art: artist.Art, Tracks: tracks[:3],
			Shelves: []music.Shelf{{ID: "albums", Title: "Albums", Items: []music.Item{album}}}}
	}
	for _, t := range b.songs {
		c := t
		c.Ref.Origin = music.OriginCatalog
		b.known[c.Ref] = c
		b.catalog = append(b.catalog, c)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	b.art["png"] = buf.Bytes()
}

func (b *Backend) Info() backend.Info {
	return backend.Info{Kind: b.opts.Kind, Name: "Fake", Endpoint: "memory"}
}

func (b *Backend) Facets() backend.Facets { return b.facets }

func (b *Backend) Caps() caps.Set { return b.facets.Caps() &^ (b.opts.Narrow | b.opts.Without) }

func (b *Backend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	for ch := range b.watchers {
		delete(b.watchers, ch)
		close(ch)
	}
	return nil
}

func (b *Backend) Control() *Control { return &Control{b: b} }

func statusFor(k backend.ErrKind) int {
	switch k {
	case backend.KindAuth:
		return 401
	case backend.KindNotFound:
		return 404
	case backend.KindRateLimited:
		return 429
	case backend.KindBusy:
		return 503
	case backend.KindProtocol:
		return 502
	}
	return 0
}

func (b *Backend) err(op string, kind backend.ErrKind, reason string) error {
	return backend.NewError("fake "+op, kind, statusFor(kind), reason, b.token)
}

func (b *Backend) enter(ctx context.Context, op string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, b.err(op, backend.KindTimeout, "canceled before the call")
	}
	if b.slot != nil {
		select {
		case b.slot <- struct{}{}:
		case <-ctx.Done():
			return nil, b.err(op, backend.KindTimeout, "canceled while waiting")
		}
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		if b.slot != nil {
			<-b.slot
		}
		return nil, b.err(op, backend.KindUnreachable, "closed")
	}
	b.inflight++
	b.maxFlight = max(b.maxFlight, b.inflight)
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		b.inflight--
		b.mu.Unlock()
		if b.slot != nil {
			<-b.slot
		}
	}, nil
}

func (b *Backend) hit(ctx context.Context, endpoint string) error {
	b.mu.Lock()
	b.calls[endpoint]++
	kind, failing := b.fail[endpoint]
	delete(b.fail, endpoint)
	hang := b.hang[endpoint]
	delete(b.hang, endpoint)
	b.mu.Unlock()
	if hang {
		<-ctx.Done()
		return b.err(endpoint, backend.KindTimeout, "canceled while hung")
	}
	if b.opts.Latency > 0 {
		t := time.NewTimer(b.opts.Latency)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return b.err(endpoint, backend.KindTimeout, "canceled during latency")
		}
	}
	if failing {
		return b.err(endpoint, kind, "injected failure; apptoken: "+Token)
	}
	return nil
}

func (b *Backend) do(ctx context.Context, op, endpoint string) (func(), error) {
	leave, err := b.enter(ctx, op)
	if err != nil {
		return nil, err
	}
	if err := b.hit(ctx, endpoint); err != nil {
		leave()
		return nil, err
	}
	return leave, nil
}

func (b *Backend) raw(s string) string {
	if b.hostile && s != "" {
		return s + hostilePayload + strings.Repeat("長", text.MaxName)
	}
	return s
}

func (b *Backend) clean(s string) string { return text.Clean(b.raw(s), text.MaxName) }

func (b *Backend) cleanTrack(t music.Track) music.Track {
	t.Title, t.Artist, t.Album, t.Genre = b.clean(t.Title), b.clean(t.Artist), b.clean(t.Album), b.clean(t.Genre)
	return t
}

func (b *Backend) cleanTracks(ts []music.Track) []music.Track {
	out := make([]music.Track, len(ts))
	for i, t := range ts {
		out[i] = b.cleanTrack(t)
	}
	return out
}

func (b *Backend) cleanItem(it music.Item) music.Item {
	it.Title, it.Subtitle = b.clean(it.Title), b.clean(it.Subtitle)
	return it
}

func (b *Backend) cleanItems(its []music.Item) []music.Item {
	out := make([]music.Item, len(its))
	for i, it := range its {
		out[i] = b.cleanItem(it)
	}
	return out
}

func (b *Backend) cleanQuality(q music.Quality) music.Quality {
	q.Label, q.Codec = b.clean(q.Label), b.clean(q.Codec)
	return q
}

func (b *Backend) cleanShelves(ss []music.Shelf) []music.Shelf {
	out := make([]music.Shelf, len(ss))
	for i, s := range ss {
		s.Title = b.clean(s.Title)
		s.Items = b.cleanItems(s.Items)
		out[i] = s
	}
	return out
}

func (b *Backend) notifyLocked(c music.Change) {
	for ch := range b.watchers {
		select {
		case ch <- c:
		default:
		}
	}
}

func (b *Backend) positionLocked(now time.Time) time.Duration {
	st := music.Status{Position: b.pos, ObservedAt: b.at, Duration: b.track.Duration, State: music.StateStopped}
	if b.playing {
		st.State = music.StatePlaying
	}
	return st.PositionAt(now)
}

func (b *Backend) Status(ctx context.Context, req backend.StatusRequest) (music.Status, error) {
	leave, err := b.do(ctx, "status", EndpointStatus)
	if err != nil {
		return music.Status{}, err
	}
	defer leave()
	now := b.clk.Now()
	b.mu.Lock()
	st := music.Status{
		HasTrack: b.hasTrack, Position: b.positionLocked(now), ObservedAt: now,
		Shuffle: b.shuffle, Repeat: b.repeat, Known: music.FieldsFast,
	}
	if b.hasTrack {
		st.Track = b.cleanTrack(b.track)
		st.Duration = b.track.Duration
		st.Quality = b.cleanQuality(music.Quality{Label: "256", Codec: "AAC", BitrateKbps: 256})
		st.State = music.StatePaused
		if b.playing {
			st.State = music.StatePlaying
		}
	}
	volume, autoplay := b.volume, b.autoplay
	b.mu.Unlock()
	if req.Want&music.FieldVolume != 0 && b.facets.Volume != nil {
		if b.hit(ctx, EndpointVolume) == nil {
			st.Volume = volume
			st.Known |= music.FieldVolume
		}
	}
	if req.Want&music.FieldAutoplay != 0 && b.facets.Autoplay != nil {
		if b.hit(ctx, EndpointAutoplay) == nil {
			st.Autoplay = autoplay
			st.Known |= music.FieldAutoplay
		}
	}
	return st, nil
}

func (b *Backend) mutate(ctx context.Context, op string, change music.Change, f func() error) error {
	leave, err := b.do(ctx, op, EndpointControl)
	if err != nil {
		return err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := f(); err != nil {
		return err
	}
	b.notifyLocked(change)
	return nil
}

func (b *Backend) PlayPause(ctx context.Context) error {
	return b.mutate(ctx, "play-pause", music.Change{Fields: music.FieldState | music.FieldPosition}, func() error {
		if !b.hasTrack {
			return nil
		}
		now := b.clk.Now()
		b.pos, b.at = b.positionLocked(now), now
		b.playing = !b.playing
		return nil
	})
}

func (b *Backend) setCurrentLocked(i int) {
	b.current = i
	b.track, b.hasTrack = b.queue[i], true
	b.pos, b.at = 0, b.clk.Now()
}

func (b *Backend) Next(ctx context.Context) error {
	return b.mutate(ctx, "next", music.Change{Fields: music.FieldTrack | music.FieldPosition, Queue: true}, func() error {
		if b.current >= 0 && b.current+1 < len(b.queue) {
			b.setCurrentLocked(b.current + 1)
			return nil
		}
		b.stopLocked()
		return nil
	})
}

func (b *Backend) Previous(ctx context.Context) error {
	return b.mutate(ctx, "previous", music.Change{Fields: music.FieldTrack | music.FieldPosition, Queue: true}, func() error {
		now := b.clk.Now()
		if b.positionLocked(now) > 3*time.Second || b.current <= 0 || b.current > len(b.queue) {
			b.pos, b.at = 0, now
			return nil
		}
		b.setCurrentLocked(b.current - 1)
		return nil
	})
}

func (b *Backend) stopLocked() {
	b.track, b.hasTrack, b.playing, b.pos, b.at = music.Track{}, false, false, 0, time.Time{}
}

func clampPercent(p int) int { return max(0, min(100, p)) }

func (b *Backend) AdjustVolume(ctx context.Context, delta int) (int, error) {
	leave, err := b.do(ctx, "volume", EndpointVolume)
	if err != nil {
		return 0, err
	}
	defer leave()
	if err := b.hit(ctx, EndpointControl); err != nil {
		return 0, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.volume = clampPercent(b.volume + delta)
	b.notifyLocked(music.Change{Fields: music.FieldVolume})
	return b.volume, nil
}

func (b *Backend) SetVolume(ctx context.Context, percent int) (int, error) {
	var v int
	err := b.mutate(ctx, "set-volume", music.Change{Fields: music.FieldVolume}, func() error {
		b.volume = clampPercent(percent)
		v = b.volume
		return nil
	})
	return v, err
}

func (b *Backend) Seek(ctx context.Context, pos time.Duration) error {
	return b.mutate(ctx, "seek", music.Change{Fields: music.FieldPosition}, func() error {
		if !b.hasTrack {
			return b.err("seek", backend.KindRejectedConfig, "nothing is playing")
		}
		b.pos = max(0, pos)
		if b.track.Duration > 0 {
			b.pos = min(b.pos, b.track.Duration)
		}
		b.at = b.clk.Now()
		return nil
	})
}

func (b *Backend) ToggleShuffle(ctx context.Context) error {
	return b.mutate(ctx, "shuffle", music.Change{Fields: music.FieldShuffle}, func() error {
		b.shuffle = !b.shuffle
		return nil
	})
}

func (b *Backend) CycleRepeat(ctx context.Context) error {
	return b.mutate(ctx, "repeat", music.Change{Fields: music.FieldRepeat}, func() error {
		b.repeat = (b.repeat + 1) % 3
		return nil
	})
}

func (b *Backend) ToggleAutoplay(ctx context.Context) error {
	return b.mutate(ctx, "autoplay", music.Change{Fields: music.FieldAutoplay}, func() error {
		b.autoplay = !b.autoplay
		return nil
	})
}

func (b *Backend) knownLocked(ref music.ItemRef) (music.Track, bool) {
	if ref.Kind == music.KindUnknown || ref.ID == "" {
		return music.Track{}, false
	}
	t, ok := b.known[ref]
	return t, ok
}

func (b *Backend) CanPlay(ref music.ItemRef) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.knownLocked(ref)
	return ok
}

func (b *Backend) foreign(op string, ref music.ItemRef) error {
	return b.err(op, backend.KindNotFound, "foreign ref "+strconv.Quote(ref.ID))
}

func (b *Backend) checkRefs(op string, refs []music.ItemRef) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range refs {
		if _, ok := b.knownLocked(r); !ok || r.Kind != music.KindSong {
			return b.foreign(op, r)
		}
	}
	return nil
}

func (b *Backend) containerTracksLocked(ref music.ItemRef) []music.Track {
	if ts, ok := b.lists[ref]; ok {
		return ts
	}
	if d, ok := b.details[ref]; ok {
		return d.Tracks
	}
	return nil
}

func (b *Backend) Play(ctx context.Context, req music.PlayRequest) error {
	b.mu.Lock()
	item, ok := b.knownLocked(req.Item)
	b.mu.Unlock()
	if !ok {
		return b.foreign("play", req.Item)
	}
	return b.mutate(ctx, "play", music.Change{Fields: music.FieldTrack | music.FieldPosition | music.FieldState, Queue: true}, func() error {
		tracks := b.containerTracksLocked(req.Container)
		start := req.Index
		if req.Item.Kind != music.KindSong {
			tracks, start = b.containerTracksLocked(req.Item), 0
		}
		if len(tracks) == 0 {
			tracks, start = []music.Track{item}, 0
		}
		if start < 0 || start >= len(tracks) {
			start = 0
		}
		b.queue = append([]music.Track(nil), tracks...)
		b.setCurrentLocked(start)
		b.playing = true
		b.shuffle = req.Shuffle || b.shuffle
		b.played = append(b.played, music.Item{Ref: b.track.Ref, Title: b.track.Title, Subtitle: b.track.Artist, Art: b.track.Art})
		return nil
	})
}

func (b *Backend) tracksForLocked(refs []music.ItemRef) []music.Track {
	out := make([]music.Track, 0, len(refs))
	for _, r := range refs {
		t, _ := b.knownLocked(r)
		out = append(out, t)
	}
	return out
}

func (b *Backend) PlayNext(ctx context.Context, refs []music.ItemRef) error {
	if err := b.checkRefs("play-next", refs); err != nil {
		return err
	}
	return b.mutate(ctx, "play-next", music.Change{Queue: true}, func() error {
		at := b.current + 1
		if b.current < 0 || b.current >= len(b.queue) {
			at = 0
		}
		add := b.tracksForLocked(refs)
		b.queue = append(b.queue[:at:at], append(add, b.queue[at:]...)...)
		return nil
	})
}

func (b *Backend) PlayLater(ctx context.Context, refs []music.ItemRef) error {
	if err := b.checkRefs("play-later", refs); err != nil {
		return err
	}
	return b.mutate(ctx, "play-later", music.Change{Queue: true}, func() error {
		b.queue = append(b.queue, b.tracksForLocked(refs)...)
		return nil
	})
}

func (b *Backend) Clear(ctx context.Context) error {
	return b.mutate(ctx, "clear", music.Change{Queue: true}, func() error {
		if b.current >= 0 && b.current < len(b.queue) {
			b.queue = []music.Track{b.queue[b.current]}
			b.current = 0
			return nil
		}
		b.queue, b.current = nil, -1
		return nil
	})
}

func (b *Backend) Queue(ctx context.Context) (music.Queue, error) {
	leave, err := b.do(ctx, "queue", EndpointQueue)
	if err != nil {
		return music.Queue{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	cur := b.current
	if cur >= len(b.queue) {
		cur = -1
	}
	now := ""
	if b.hasTrack {
		now = b.track.Ref.ID
	}
	return music.Queue{Items: b.cleanTracks(b.queue), Current: cur}.ResolveCurrent(now), nil
}

func (b *Backend) Remove(ctx context.Context, index int) error {
	return b.mutate(ctx, "remove", music.Change{Queue: true}, func() error {
		if index < 0 || index >= len(b.queue) || index == b.current {
			return b.err("remove", backend.KindRejectedConfig, "index out of range")
		}
		b.queue = append(b.queue[:index:index], b.queue[index+1:]...)
		if index < b.current {
			b.current--
		}
		return nil
	})
}

func (b *Backend) Move(ctx context.Context, from, to int) error {
	return b.mutate(ctx, "move", music.Change{Queue: true}, func() error {
		n := len(b.queue)
		if from < 0 || from >= n || to < 0 || to >= n {
			return b.err("move", backend.KindRejectedConfig, "index out of range")
		}
		t := b.queue[from]
		rest := append(b.queue[:from:from], b.queue[from+1:]...)
		b.queue = append(rest[:to:to], append([]music.Track{t}, rest[to:]...)...)
		switch {
		case b.current == from:
			b.current = to
		case from < b.current && to >= b.current:
			b.current--
		case from > b.current && to <= b.current:
			b.current++
		}
		return nil
	})
}

func pageBounds(tok music.PageToken, n, size int) (int, int, bool) {
	off := 0
	if tok != "" {
		s, ok := strings.CutPrefix(string(tok), "o:")
		v, err := strconv.Atoi(s)
		if !ok || err != nil || v <= 0 || v >= n {
			return 0, 0, false
		}
		off = v
	}
	return off, min(n, off+size), true
}

func nextToken(end, n int) music.PageToken {
	if end >= n {
		return ""
	}
	return music.PageToken("o:" + strconv.Itoa(end))
}

func (b *Backend) trackPage(op string, all []music.Track, tok music.PageToken) (music.TrackPage, error) {
	lo, hi, ok := pageBounds(tok, len(all), b.opts.PageSize)
	if !ok {
		return music.TrackPage{}, b.err(op, backend.KindProtocol, "foreign page token")
	}
	return music.TrackPage{Tracks: b.cleanTracks(all[lo:hi]), Next: nextToken(hi, len(all)), Total: len(all)}, nil
}

func (b *Backend) Playlists(ctx context.Context) ([]music.Playlist, error) {
	leave, err := b.do(ctx, "playlists", EndpointLibrary)
	if err != nil {
		return nil, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]music.Playlist, len(b.playlists))
	for i, p := range b.playlists {
		p.Name, p.Curator = b.clean(p.Name), b.clean(p.Curator)
		out[i] = p
	}
	return out, nil
}

func (b *Backend) Tracks(ctx context.Context, container music.ItemRef, page music.PageToken) (music.TrackPage, error) {
	leave, err := b.do(ctx, "tracks", EndpointLibrary)
	if err != nil {
		return music.TrackPage{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	all, ok := b.lists[container]
	if !ok {
		return music.TrackPage{}, b.foreign("tracks", container)
	}
	return b.trackPage("tracks", all, page)
}

func (b *Backend) Songs(ctx context.Context, page music.PageToken) (music.TrackPage, error) {
	leave, err := b.do(ctx, "songs", EndpointLibrary)
	if err != nil {
		return music.TrackPage{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.trackPage("songs", b.songs, page)
}

func (b *Backend) Section(ctx context.Context, s music.Section, page music.PageToken) (music.ItemPage, error) {
	leave, err := b.do(ctx, "section", EndpointLibrary)
	if err != nil {
		return music.ItemPage{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	var all []music.Item
	switch s {
	case music.SectionRecentlyAdded, music.SectionAlbums:
		all = b.albums
	case music.SectionArtists:
		all = b.artists
	default:
		return music.ItemPage{}, b.err("section", backend.KindUnsupported, "unknown section")
	}
	lo, hi, ok := pageBounds(page, len(all), b.opts.PageSize)
	if !ok {
		return music.ItemPage{}, b.err("section", backend.KindProtocol, "foreign page token")
	}
	return music.ItemPage{Items: b.cleanItems(all[lo:hi]), Next: nextToken(hi, len(all)), Total: len(all)}, nil
}

func wants(q music.SearchQuery, k music.Kind) bool {
	if len(q.Kinds) == 0 {
		return true
	}
	for _, x := range q.Kinds {
		if x == k {
			return true
		}
	}
	return false
}

func (b *Backend) Search(ctx context.Context, q music.SearchQuery) (music.SearchResults, error) {
	leave, err := b.do(ctx, "search", EndpointCatalog)
	if err != nil {
		return music.SearchResults{}, err
	}
	defer leave()
	needle := strings.ToLower(strings.TrimSpace(q.Text))
	limit := q.Limit
	if limit <= 0 || limit > maxPageSize {
		limit = defaultLimit
	}
	match := func(s ...string) bool {
		for _, x := range s {
			if needle != "" && strings.Contains(strings.ToLower(x), needle) {
				return true
			}
		}
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var res music.SearchResults
	songs := b.catalog
	if q.Scope == music.OriginLibrary {
		songs = b.songs
	}
	if wants(q, music.KindSong) {
		for _, t := range songs {
			if len(res.Songs) < limit && match(t.Title, t.Artist) {
				res.Songs = append(res.Songs, b.cleanTrack(t))
			}
		}
	}
	if q.Scope == music.OriginLibrary {
		return res, nil
	}
	pick := func(k music.Kind, from []music.Item) []music.Item {
		var out []music.Item
		if !wants(q, k) {
			return nil
		}
		for _, it := range from {
			if len(out) < limit && match(it.Title, it.Subtitle) {
				out = append(out, b.cleanItem(it))
			}
		}
		return out
	}
	res.Artists = pick(music.KindArtist, b.artists)
	res.Albums = pick(music.KindAlbum, b.albums)
	res.Playlists = pick(music.KindPlaylist, b.cplists)
	return res, nil
}

func (b *Backend) Detail(ctx context.Context, ref music.ItemRef) (music.Detail, error) {
	leave, err := b.do(ctx, "detail", EndpointCatalog)
	if err != nil {
		return music.Detail{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	d, ok := b.details[ref]
	if !ok {
		return music.Detail{}, b.foreign("detail", ref)
	}
	d.Title, d.Subtitle = b.clean(d.Title), b.clean(d.Subtitle)
	d.Quality = b.cleanQuality(d.Quality)
	d.Tracks = b.cleanTracks(d.Tracks)
	d.Shelves = b.cleanShelves(d.Shelves)
	return d, nil
}

func (b *Backend) Pages() []music.BrowsePage {
	return []music.BrowsePage{music.BrowseHome, music.BrowseNew}
}

func (b *Backend) Browse(ctx context.Context, p music.BrowsePage) (music.Page, error) {
	leave, err := b.do(ctx, "browse", EndpointCatalog)
	if err != nil {
		return music.Page{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	switch p {
	case music.BrowseHome:
		return music.Page{Kind: p, Shelves: b.cleanShelves([]music.Shelf{
			{ID: "albums", Title: "Albums for you", Items: b.albums},
			{ID: "playlists", Title: "Playlists for you", Items: b.cplists},
		})}, nil
	case music.BrowseNew:
		return music.Page{Kind: p, Shelves: b.cleanShelves([]music.Shelf{{ID: "new", Title: "New releases", Items: b.albums}})}, nil
	}
	return music.Page{}, b.err("browse", backend.KindUnsupported, "page not offered")
}

func (b *Backend) RecentlyPlayed(ctx context.Context, limit int) ([]music.Item, error) {
	leave, err := b.do(ctx, "recently-played", EndpointLibrary)
	if err != nil {
		return nil, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	src := b.played
	if len(src) == 0 {
		src = b.albums
	}
	if limit <= 0 || limit > maxPageSize {
		limit = defaultLimit
	}
	out := make([]music.Item, 0, min(limit, len(src)))
	for i := len(src) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, b.cleanItem(src[i]))
	}
	return out, nil
}

func (b *Backend) Lyrics(ctx context.Context, t music.Track) (music.Lyrics, error) {
	leave, err := b.do(ctx, "lyrics", EndpointLyrics)
	if err != nil {
		return music.Lyrics{}, err
	}
	defer leave()
	b.mu.Lock()
	defer b.mu.Unlock()
	known, ok := b.knownLocked(t.Ref)
	if !ok || t.Ref.Kind != music.KindSong {
		return music.Lyrics{}, b.err("lyrics", backend.KindNotFound, "no lyrics")
	}
	var doc strings.Builder
	for i := range 8 {
		line := text.Clean(b.raw(fmt.Sprintf("%s line %d", known.Title, i+1)), text.MaxLyricLine)
		fmt.Fprintf(&doc, "[00:%02d.00]%s\n", 5+i*4, line)
	}
	return music.ParseLyrics(doc.String(), lyricsSource), nil
}

func (b *Backend) Artwork(ctx context.Context, ref music.ArtworkRef, px int) (io.ReadCloser, error) {
	leave, err := b.do(ctx, "artwork", EndpointArtwork)
	if err != nil {
		return nil, err
	}
	defer leave()
	if !strings.HasPrefix(ref.Key, "fake:") || px <= 0 {
		return nil, b.err("artwork", backend.KindNotFound, "unknown artwork")
	}
	b.mu.Lock()
	data := b.art["png"]
	b.mu.Unlock()
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (b *Backend) Rate(ctx context.Context, ref music.ItemRef, rating int) error {
	if !b.CanPlay(ref) {
		return b.foreign("rate", ref)
	}
	return b.mutate(ctx, "rate", music.Change{Library: true}, func() error {
		b.ratings[ref] = max(-1, min(1, rating))
		return nil
	})
}

func (b *Backend) AddToLibrary(ctx context.Context, ref music.ItemRef) error {
	if !b.CanPlay(ref) {
		return b.foreign("add-to-library", ref)
	}
	return b.mutate(ctx, "add-to-library", music.Change{Library: true}, func() error {
		b.inLib[ref] = true
		return nil
	})
}

func (b *Backend) Watch(ctx context.Context) (<-chan music.Change, error) {
	if err := ctx.Err(); err != nil {
		return nil, b.err("watch", backend.KindTimeout, "canceled before the call")
	}
	ch := make(chan music.Change, watchBuffer)
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, b.err("watch", backend.KindUnreachable, "closed")
	}
	b.watchers[ch] = struct{}{}
	b.mu.Unlock()
	go func() {
		<-ctx.Done()
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.watchers[ch]; ok {
			delete(b.watchers, ch)
			close(ch)
		}
	}()
	return ch, nil
}

type Control struct{ b *Backend }

func (c *Control) SetPlaying(t music.Track, pos time.Duration, playing bool) {
	b := c.b
	b.mu.Lock()
	defer b.mu.Unlock()
	if t.Ref.Kind != music.KindUnknown && t.Ref.ID != "" {
		b.known[t.Ref] = t
	}
	b.track, b.hasTrack, b.playing, b.pos, b.at = t, true, playing, pos, b.clk.Now()
	b.notifyLocked(music.Change{Fields: music.FieldTrack | music.FieldPosition | music.FieldState})
}

func (c *Control) SetStopped() {
	b := c.b
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopLocked()
	b.notifyLocked(music.Change{Fields: music.FieldTrack | music.FieldState})
}

func (c *Control) SetQueue(items []music.Track, current int) {
	b := c.b
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, t := range items {
		if t.Ref.Kind != music.KindUnknown && t.Ref.ID != "" {
			b.known[t.Ref] = t
		}
	}
	b.queue = append([]music.Track(nil), items...)
	b.current = current
	b.notifyLocked(music.Change{Queue: true})
}

func (c *Control) SetVolume(p int) {
	b := c.b
	b.mu.Lock()
	defer b.mu.Unlock()
	b.volume = clampPercent(p)
	b.notifyLocked(music.Change{Fields: music.FieldVolume})
}

func (c *Control) SetHostile(on bool) {
	c.b.mu.Lock()
	c.b.hostile = on
	c.b.mu.Unlock()
}

func (c *Control) FailNext(endpoint string, kind backend.ErrKind) {
	c.b.mu.Lock()
	c.b.fail[endpoint] = kind
	c.b.mu.Unlock()
}

func (c *Control) Hang(endpoint string) {
	c.b.mu.Lock()
	c.b.hang[endpoint] = true
	c.b.mu.Unlock()
}

func (c *Control) Calls() map[string]int {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	out := make(map[string]int, len(c.b.calls))
	for k, v := range c.b.calls {
		out[k] = v
	}
	return out
}

func (c *Control) MaxConcurrent() int {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	return c.b.maxFlight
}

func (c *Control) Notify(ch music.Change) {
	c.b.mu.Lock()
	c.b.notifyLocked(ch)
	c.b.mu.Unlock()
}
