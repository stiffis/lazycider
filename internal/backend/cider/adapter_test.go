package cider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/backendtest"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

const driverDecoration = "\x1b]0;x\x07‮"

type driver struct {
	mu       sync.Mutex
	track    *music.Track
	pos      time.Duration
	playing  bool
	queue    []music.Track
	current  int
	volume   float64
	hostile  bool
	fail     map[string]backend.ErrKind
	repeats  map[string]int
	hang     map[string]bool
	release  chan struct{}
	calls    map[string]int
	paths    []string
	inflight int
	peak     int
}

func newDriver(t *testing.T) *driver {
	d := &driver{current: -1, volume: 0.5, fail: map[string]backend.ErrKind{}, repeats: map[string]int{}, hang: map[string]bool{}, release: make(chan struct{}), calls: map[string]int{}}
	t.Cleanup(func() { close(d.release) })
	return d
}

func (d *driver) SetPlaying(tr music.Track, pos time.Duration, playing bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.track, d.pos, d.playing = &tr, pos, playing
}

func (d *driver) SetStopped() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.track, d.pos, d.playing = nil, 0, false
}

func (d *driver) SetQueue(items []music.Track, current int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.queue, d.current = append([]music.Track(nil), items...), current
}

func (d *driver) SetVolume(p int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.volume = float64(p) / 100
}

func (d *driver) SetHostile(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hostile = on
}

func (d *driver) FailNext(endpoint string, kind backendtest.Failure) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fail[endpoint] = kind
	d.repeats[endpoint] = 1
	if kind == backend.KindProtocol {
		d.repeats[endpoint] = shapeAttempts
	}
}

func (d *driver) Hang(endpoint string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hang[endpoint] = true
}

func (d *driver) Calls() map[string]int {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]int, len(d.calls))
	for k, v := range d.calls {
		out[k] = v
	}
	return out
}

func (d *driver) MaxConcurrent() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.peak
}

func (d *driver) requestPaths() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.paths...)
}

func endpointOf(method, path, v3 string) string {
	switch path {
	case "/api/v1/playback/now-playing", "/api/v1/playback/is-playing", "/api/v1/playback/shuffle-mode", "/api/v1/playback/repeat-mode":
		return backendtest.EndpointStatus
	case "/api/v1/playback/volume":
		return backendtest.EndpointVolume
	case "/api/v1/playback/autoplay":
		return backendtest.EndpointAutoplay
	case "/api/v1/playback/queue":
		return backendtest.EndpointQueue
	case "/api/v1/amapi/run-v3":
		if strings.HasPrefix(v3, "/v1/catalog/") {
			return backendtest.EndpointCatalog
		}
		return backendtest.EndpointLibrary
	}
	if method == http.MethodPost {
		return backendtest.EndpointControl
	}
	return "other"
}

func failure(kind backend.ErrKind) (*http.Response, error) {
	switch kind {
	case backend.KindAuth:
		return reply(401, `{"error":"`+backendtest.Sentinel+`"}`), nil
	case backend.KindNotFound:
		return reply(404, `{}`), nil
	case backend.KindRateLimited:
		return reply(429, `{}`), nil
	case backend.KindBusy:
		return reply(503, `{}`), nil
	case backend.KindProtocol:
		return reply(200, `not json`), nil
	case backend.KindTimeout:
		return nil, context.DeadlineExceeded
	}
	return nil, errors.New("connection refused")
}

func (d *driver) RoundTrip(r *http.Request) (*http.Response, error) {
	var payload map[string]any
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		_ = json.Unmarshal(b, &payload)
	}
	v3, _ := payload["path"].(string)
	endpoint := endpointOf(r.Method, r.URL.Path, v3)
	d.mu.Lock()
	d.inflight++
	d.peak = max(d.peak, d.inflight)
	d.calls[endpoint]++
	detail := v3
	if detail == "" && payload != nil {
		b, _ := json.Marshal(payload)
		detail = string(b)
	}
	d.paths = append(d.paths, r.Method+" "+r.URL.Path+" "+detail)
	kind, failing := d.fail[endpoint]
	if d.repeats[endpoint]--; d.repeats[endpoint] <= 0 {
		delete(d.fail, endpoint)
		delete(d.repeats, endpoint)
	}
	hang := d.hang[endpoint]
	delete(d.hang, endpoint)
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.inflight--
		d.mu.Unlock()
	}()
	if hang {
		<-d.release
		return nil, errors.New("released")
	}
	if failing {
		return failure(kind)
	}
	time.Sleep(200 * time.Microsecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	body := d.serve(r.Method, r.URL.Path, v3, payload)
	if body == nil {
		return reply(404, `{}`), nil
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return reply(200, string(b)), nil
}

func (d *driver) decorate(s string) string {
	if d.hostile {
		return s + driverDecoration
	}
	return s
}

func (d *driver) songRow(tr music.Track, typ string) map[string]any {
	return map[string]any{"id": tr.Ref.ID, "type": typ, "attributes": map[string]any{
		"name": d.decorate(tr.Title), "artistName": d.decorate(tr.Artist), "albumName": d.decorate(tr.Album),
		"durationInMillis": tr.Duration.Milliseconds(), "playParams": map[string]any{"id": tr.Ref.ID},
		"artwork": map[string]any{"url": "https://is1-ssl.mzstatic.com/" + tr.Ref.ID + "/{w}x{h}bb.{f}"},
	}}
}

func (d *driver) library() []music.Track {
	out := make([]music.Track, 3)
	for i := range out {
		id := "i.lib" + string(rune('1'+i))
		out[i] = music.Track{Ref: music.ItemRef{Kind: music.KindSong, Origin: music.OriginLibrary, ID: id}, Title: "Lib song " + id, Artist: "Lib artist", Album: "Lib album", Duration: time.Duration(200+i) * time.Second}
	}
	return out
}

func (d *driver) item(id, typ, name, extraKey, extra string) map[string]any {
	return map[string]any{"id": id, "type": typ, "attributes": map[string]any{
		"name": d.decorate(name), extraKey: d.decorate(extra), "genreNames": []string{d.decorate("Genre")},
		"url": "https://music.apple.com/x/" + id, "artwork": map[string]any{"url": "https://is1-ssl.mzstatic.com/" + id + "/{w}x{h}bb.{f}"},
	}}
}

func page(rows ...map[string]any) map[string]any {
	if rows == nil {
		rows = []map[string]any{}
	}
	return map[string]any{"data": map[string]any{"data": rows}}
}

func (d *driver) songRows(ts []music.Track, typ string) []map[string]any {
	rows := make([]map[string]any, len(ts))
	for i, tr := range ts {
		rows[i] = d.songRow(tr, typ)
	}
	return rows
}

func (d *driver) serve(method, path, v3 string, payload map[string]any) any {
	switch path {
	case "/api/v1/playback/now-playing":
		if d.track == nil {
			return map[string]any{"status": "ok", "info": map[string]any{}}
		}
		tr := *d.track
		return map[string]any{"status": "ok", "info": map[string]any{
			"name": d.decorate(tr.Title), "artistName": d.decorate(tr.Artist), "albumName": d.decorate(tr.Album),
			"durationInMillis": tr.Duration.Milliseconds(), "currentPlaybackTime": d.pos.Seconds(),
			"remainingTime": (tr.Duration - d.pos).Seconds(), "shuffleMode": 0, "repeatMode": 0,
			"playParams": map[string]any{"id": tr.Ref.ID},
		}}
	case "/api/v1/playback/is-playing":
		return map[string]any{"status": "ok", "is_playing": d.playing}
	case "/api/v1/playback/autoplay":
		return map[string]any{"status": "ok", "value": false}
	case "/api/v1/playback/shuffle-mode":
		return map[string]any{"status": "ok", "value": 1}
	case "/api/v1/playback/repeat-mode":
		return map[string]any{"status": "ok", "value": 2}
	case "/api/v1/playback/volume":
		if method == http.MethodPost {
			if v, ok := payload["volume"].(float64); ok {
				d.volume = v
			}
			return map[string]any{"status": "ok"}
		}
		return map[string]any{"status": "ok", "volume": d.volume}
	case "/api/v1/playback/queue":
		rows := make([]map[string]any, len(d.queue))
		for i, tr := range d.queue {
			row := d.songRow(tr, "songs")
			if i == d.current {
				row["_state"] = map[string]any{"current": 2}
			}
			rows[i] = row
		}
		return rows
	case "/api/v1/amapi/run-v3":
		return d.serveV3(v3)
	}
	if method == http.MethodGet && strings.HasPrefix(path, "/api/v1/lyrics/") {
		long := strings.Repeat("長", 2*text.MaxLyricLine)
		return map[string]any{"status": "ok", "lyrics": "[00:01.00]" + d.decorate("first line") + "\n[00:03.00]" + d.decorate(long) + "\n[00:05.00]" + d.decorate("last")}
	}
	if method == http.MethodPost && strings.HasPrefix(path, "/api/v1/playback/") {
		return map[string]any{"status": "ok"}
	}
	return nil
}

func (d *driver) serveV3(p string) any {
	switch {
	case strings.HasPrefix(p, "/v1/me/library/playlists?"):
		return page(d.item("p.one", "library-playlists", "First playlist", "curatorName", ""), d.item("p.two", "library-playlists", "Second playlist", "curatorName", ""))
	case strings.HasPrefix(p, "/v1/me/library/playlists/"):
		return page(d.songRows(d.library(), "library-songs")...)
	case strings.HasPrefix(p, "/v1/me/library/search"):
		var hits []music.Track
		if u, err := url.Parse(p); err == nil {
			term := strings.ToLower(u.Query().Get("term"))
			for _, tr := range d.library()[:1] {
				if term != "" && strings.Contains(strings.ToLower(tr.Title), term) {
					hits = append(hits, tr)
				}
			}
		}
		return map[string]any{"data": map[string]any{"results": map[string]any{"library-songs": map[string]any{"data": d.songRows(hits, "library-songs")}}}}
	case strings.Contains(p, "/search?"):
		catalog := []music.Track{{Ref: music.ItemRef{Kind: music.KindSong, ID: "900"}, Title: "Catalog song", Artist: "Catalog artist", Album: "Catalog album", Duration: 180 * time.Second}}
		return map[string]any{"data": map[string]any{"results": map[string]any{
			"songs":     map[string]any{"data": d.songRows(catalog, "songs")},
			"artists":   map[string]any{"data": []any{d.item("ar.1", "artists", "Artist", "artistName", "")}},
			"albums":    map[string]any{"data": []any{d.item("al.1", "albums", "Album", "artistName", "Album artist")}},
			"playlists": map[string]any{"data": []any{d.item("pl.1", "playlists", "Playlist", "curatorName", "Curator")}},
		}}}
	case strings.Contains(p, "/albums/al.1/tracks"), strings.Contains(p, "/playlists/pl.1/tracks"), strings.Contains(p, "/artists/ar.1/view/top-songs"):
		return page(d.songRows(d.library(), "songs")...)
	case strings.HasSuffix(p, "/albums/al.1"):
		return page(d.item("al.1", "albums", "Album", "artistName", "Album artist"))
	case strings.HasSuffix(p, "/playlists/pl.1"):
		return page(d.item("pl.1", "playlists", "Playlist", "curatorName", "Curator"))
	case strings.HasSuffix(p, "/artists/ar.1"):
		return page(d.item("ar.1", "artists", "Artist", "artistName", ""))
	}
	return nil
}

func openHarness(t *testing.T) (backendtest.Harness, *driver, *Adapter) {
	t.Helper()
	d := newDriver(t)
	sentinel, err := secret.New(backendtest.Sentinel)
	if err != nil {
		t.Fatal(err)
	}
	env := backend.Env{
		HTTP:   d,
		Secret: func(string) (secret.Secret, error) { return sentinel, nil },
		Clock:  clock.Real{},
	}
	b, err := Descriptor().Open(context.Background(), map[string]string{OptAPIBase: "https://cider.test"}, env)
	if err != nil {
		t.Fatal(err)
	}
	a := b.(*Adapter)
	a.c.tr.settle = 0
	return backendtest.Harness{Backend: b, Driver: d, Serialized: true}, d, a
}

func TestConformance(t *testing.T) {
	backendtest.Run(t, func(t *testing.T) backendtest.Harness {
		h, _, _ := openHarness(t)
		return h
	})
}

func TestStatusFieldsAllMakesTheV1RequestsInOrder(t *testing.T) {
	h, d, _ := openHarness(t)
	d.SetPlaying(music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "1"}, Title: "a", Duration: time.Minute}, time.Second, true)
	if _, err := h.Backend.Facets().Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /api/v1/playback/now-playing ",
		"GET /api/v1/playback/autoplay ",
		"GET /api/v1/playback/is-playing ",
		"GET /api/v1/playback/volume ",
	}
	if got := d.requestPaths(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("Status(FieldsAll) requests = %q, want %q", got, want)
	}
	if _, err := h.Backend.Facets().Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldTrack}); err != nil {
		t.Fatal(err)
	}
	if got := d.requestPaths(); len(got) != 5 || got[4] != want[0] {
		t.Fatalf("Status(FieldTrack) requests = %q, want one now-playing GET", got[4:])
	}
}

func TestStatusKeepsTheV1PlaybackArithmetic(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		np       music.NowPlaying
		pos, dur time.Duration
	}{
		{music.NowPlaying{TrackID: "a", CurrentSec: 83.4, DurationMS: 254123}, 83400 * time.Millisecond, 254123 * time.Millisecond},
		{music.NowPlaying{TrackID: "a", CurrentSec: 12, RemainingSec: 30}, 12 * time.Second, 42 * time.Second},
		{music.NowPlaying{TrackID: "a", CurrentSec: -30, DurationMS: -5000, RemainingSec: 200}, 0, 170 * time.Second},
		{music.NowPlaying{TrackID: "a", CurrentSec: 42}, 42 * time.Second, 0},
		{music.NowPlaying{TrackID: "a", CurrentSec: 1e9, DurationMS: 1000}, 1e9 * time.Second, time.Second},
	} {
		st := statusFromNowPlaying(tc.np, at, music.FieldsAll)
		if st.Position != tc.pos || st.Duration != tc.dur || st.ObservedAt != at || !st.HasTrack {
			t.Errorf("%+v: position %v duration %v, want %v %v", tc.np, st.Position, st.Duration, tc.pos, tc.dur)
		}
	}
	for mode, want := range map[int]music.RepeatMode{0: music.RepeatOff, 1: music.RepeatOne, 2: music.RepeatAll} {
		if got := statusFromNowPlaying(music.NowPlaying{RepeatMode: mode}, at, music.FieldsAll).Repeat; got != want {
			t.Errorf("repeatMode %d = %d, want %d", mode, got, want)
		}
	}
}

func TestInvariantB10_KindStringsRoundTrip(t *testing.T) {
	seen := map[kindKey]bool{}
	for _, k := range kindNames {
		if seen[k.key] {
			t.Errorf("%q maps to a key that is already taken", k.name)
		}
		seen[k.key] = true
		ref := refFor(k.name, " id ")
		if ref.ID != "id" {
			t.Errorf("refFor(%q) kept the padding: %q", k.name, ref.ID)
		}
		if name, ok := typeName(ref); !ok || name != k.name {
			t.Errorf("typeName(refFor(%q)) = %q, %v", k.name, name, ok)
		}
	}
	if ref := refFor("uploaded-videos", "x"); ref.Kind != music.KindUnknown {
		t.Errorf("an unknown type became %+v", ref)
	}
	if _, ok := typeName(music.ItemRef{Kind: music.KindSong, Origin: music.OriginLocal}); ok {
		t.Error("a local ref has a Cider type name")
	}
}

func TestPlaySendsTheV1PlayItemBody(t *testing.T) {
	h, d, _ := openHarness(t)
	st := h.Backend.Facets().Starter
	for _, ref := range []music.ItemRef{
		{Kind: music.KindSong, Origin: music.OriginLibrary, ID: " i.1 "},
		{Kind: music.KindSong, Origin: music.OriginCatalog, ID: "900"},
		{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "playlist-42"},
	} {
		if err := st.Play(context.Background(), music.PlayRequest{Item: ref}); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		`POST /api/v1/playback/play-item {"id":"i.1","type":"library-songs"}`,
		`POST /api/v1/playback/play-item {"id":"900","type":"songs"}`,
		`POST /api/v1/playback/play-item {"id":"playlist-42","type":"library-playlists"}`,
	}
	if got := d.requestPaths(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("requests = %q, want %q", got, want)
	}
}

func TestDescriptorOpenDoesNoNetworkIO(t *testing.T) {
	_, d, a := openHarness(t)
	if n := len(d.requestPaths()); n != 0 {
		t.Fatalf("Open made %d requests", n)
	}
	if a.c.auth.Header != "apptoken" || !a.c.auth.Cred.Value.IsSet() || a.c.auth.Cred.Origin != "https://cider.test:443" {
		t.Fatalf("auth = %s %q", a.c.auth.Header, a.c.auth.Cred.Origin)
	}
	if info := a.Info(); info.Kind != "cider" || info.Name != "Cider" || info.Endpoint != "https://cider.test" {
		t.Fatalf("info = %+v", info)
	}
	desc := Descriptor()
	if desc.Kind != "cider" || len(desc.ArtHosts) != 1 || desc.ArtHosts[0] != "*.mzstatic.com" {
		t.Fatalf("descriptor = %+v", desc)
	}
	if desc.Static != a.Caps() {
		t.Errorf("static caps %v, runtime caps %v", desc.Static, a.Caps())
	}
	for _, missing := range []caps.Set{caps.Seek, caps.Enqueue, caps.QueueEdit, caps.Browse, caps.RecentlyPlayed, caps.ArtworkBytes, caps.Watch, caps.Rating} {
		if a.Caps().Has(missing) {
			t.Errorf("a verify-live capability %v is enabled", missing)
		}
	}
}

func TestDescriptorRejectsUnsafeOptions(t *testing.T) {
	for _, opts := range []map[string]string{
		{OptAPIBase: "http://user:pw@evil.example"},
		{OptAPIBase: "ftp://localhost"},
		{OptTokenHeader: "authorization"},
	} {
		b, err := Descriptor().Open(context.Background(), opts, backend.Env{HTTP: newDriver(t)})
		var be *backend.Error
		if b != nil || !errors.As(err, &be) || be.Kind != backend.KindRejectedConfig || !text.IsClean(be.Reason) || strings.Contains(err.Error(), "pw") {
			t.Errorf("Open(%v) = %v, %v", opts, b, err)
		}
	}
	for _, sf := range []string{"auto", "us", "JP"} {
		if err := validateStorefront(sf); err != nil {
			t.Errorf("storefront %q rejected: %v", sf, err)
		}
	}
	for _, sf := range []string{"", "usa", "u1", "../"} {
		if validateStorefront(sf) == nil {
			t.Errorf("storefront %q accepted", sf)
		}
	}
}

func TestNET04_DescriptorNeverBindsTheTokenToPlainRemoteHTTP(t *testing.T) {
	tok, _ := secret.New(backendtest.Sentinel)
	b, err := Descriptor().Open(context.Background(), map[string]string{OptAPIBase: "http://cider.example:10767"}, backend.Env{
		HTTP:   newDriver(t),
		Secret: func(string) (secret.Secret, error) { return tok, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	a := b.(*Adapter)
	if a.c.auth.Cred.Value.IsSet() || !strings.HasPrefix(a.Warning(), "token not sent over plain http") {
		t.Fatalf("token bound to plain http: warning %q", a.Warning())
	}
}
