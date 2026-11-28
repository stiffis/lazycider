package cider

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/backendtest"
	"github.com/stiffis/lazycider/internal/music"
)

func playingTrack() music.Track {
	return music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "1"}, Title: "a", Duration: time.Minute}
}

func gets(paths []string) []string {
	var out []string
	for _, p := range paths {
		if strings.HasPrefix(p, "GET ") {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(p, "GET ")))
		}
	}
	return out
}

func TestStatusFieldsFastMakesTwoGETsWhilePlaying(t *testing.T) {
	h, d, _ := openHarness(t)
	d.SetPlaying(playingTrack(), time.Second, true)
	st, err := h.Backend.Facets().Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/api/v1/playback/now-playing", "/api/v1/playback/is-playing"}
	if got := gets(d.requestPaths()); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("Status(FieldsFast) GETs = %q, want %q", got, want)
	}
	if st.State != music.StatePlaying || st.Known&(music.FieldShuffle|music.FieldRepeat|music.FieldState) != music.FieldShuffle|music.FieldRepeat|music.FieldState {
		t.Fatalf("status = %+v", st)
	}
}

func TestStatusStoppedReadsModesFromTheirEndpoints(t *testing.T) {
	h, d, _ := openHarness(t)
	d.SetStopped()
	st, err := h.Backend.Facets().Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/api/v1/playback/now-playing", "/api/v1/playback/is-playing", "/api/v1/playback/shuffle-mode", "/api/v1/playback/repeat-mode"}
	if got := gets(d.requestPaths()); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("stopped Status GETs = %q, want %q", got, want)
	}
	if !st.Shuffle || st.Repeat != music.RepeatAll || st.State != music.StateStopped {
		t.Fatalf("stopped status = %+v", st)
	}
	before := len(d.requestPaths())
	if _, err := h.Backend.Facets().Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldTrack | music.FieldPosition}); err != nil {
		t.Fatal(err)
	}
	if n := len(d.requestPaths()) - before; n != 1 {
		t.Fatalf("Status without mode bits made %d requests", n)
	}
}

func TestInvariantB17_StatusFailsOnlyForThePrimaryRead(t *testing.T) {
	h, d, _ := openHarness(t)
	d.SetPlaying(playingTrack(), time.Second, true)
	p := h.Backend.Facets().Player
	d.FailNext(backendtest.EndpointVolume, backend.KindUnreachable)
	d.FailNext(backendtest.EndpointAutoplay, backend.KindProtocol)
	st, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil {
		t.Fatalf("a failed secondary read failed the status: %v", err)
	}
	if st.Known&(music.FieldVolume|music.FieldAutoplay) != 0 || st.Known&music.FieldState == 0 {
		t.Fatalf("known = %b; failed slow fields must be unknown and state known", st.Known)
	}
	d.FailNext(backendtest.EndpointStatus, backend.KindUnreachable)
	if _, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll}); err == nil {
		t.Fatal("a failed now-playing read returned a status")
	}
}

type countingClock struct {
	mu    sync.Mutex
	d     *driver
	seen  int
	t0    time.Time
	calls int
}

func (c *countingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.seen = len(c.d.requestPaths())
	return c.t0
}

func TestInvariantB18_ObservedAtRightAfterThePrimaryRead(t *testing.T) {
	_, d, a := openHarness(t)
	d.SetPlaying(playingTrack(), time.Second, true)
	clk := &countingClock{d: d, t0: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)}
	a.clock = clk
	st, err := a.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil {
		t.Fatal(err)
	}
	if clk.calls != 1 || clk.seen != 1 || !st.ObservedAt.Equal(clk.t0) {
		t.Fatalf("clock read %d times after %d requests, observedAt %v", clk.calls, clk.seen, st.ObservedAt)
	}
}

func TestStatusIsOneSlotBatch(t *testing.T) {
	b := newBridge()
	c := bridged(b)
	a := NewAdapter(c, nil)
	entered, release := b.hold("GET /api/v1/playback/now-playing")
	done := make(chan error, 1)
	go func() {
		_, err := a.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll})
		done <- err
	}()
	<-entered
	controlled := make(chan error, 1)
	go func() { controlled <- a.PlayPause(context.Background()) }()
	waitQueued(t, c, prioControl, 1)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-controlled; err != nil {
		t.Fatal(err)
	}
	_, order := b.snapshot()
	want := []string{
		"GET /api/v1/playback/now-playing",
		"GET /api/v1/playback/autoplay",
		"GET /api/v1/playback/is-playing",
		"GET /api/v1/playback/volume",
		"POST /api/v1/playback/playpause",
	}
	if strings.Join(order, "|") != strings.Join(want, "|") {
		t.Fatalf("order = %q, want %q", order, want)
	}
}

func TestInvariantB9_AdjustVolumeIsOneSlotBatch(t *testing.T) {
	b := newBridge()
	c := bridged(b)
	a := NewAdapter(c, nil)
	entered, release := b.hold("GET /api/v1/playback/volume")
	got := make(chan int, 1)
	go func() {
		v, err := a.AdjustVolume(context.Background(), 70)
		if err != nil {
			t.Error(err)
		}
		got <- v
	}()
	<-entered
	controlled := make(chan error, 1)
	go func() { controlled <- a.PlayPause(context.Background()) }()
	waitQueued(t, c, prioControl, 1)
	close(release)
	if v := <-got; v != 100 {
		t.Fatalf("AdjustVolume(+70) from 50 = %d, want the clamped 100", v)
	}
	if err := <-controlled; err != nil {
		t.Fatal(err)
	}
	_, order := b.snapshot()
	want := []string{"GET /api/v1/playback/volume", "POST /api/v1/playback/volume", "POST /api/v1/playback/playpause"}
	if strings.Join(order, "|") != strings.Join(want, "|") {
		t.Fatalf("order = %q, want %q: one GET and one POST with nothing between", order, want)
	}
}

func TestStatusCancelStopsTheSecondaryReads(t *testing.T) {
	b := newBridge()
	c := bridged(b)
	a := NewAdapter(c, nil)
	entered, release := b.hold("GET /api/v1/playback/now-playing")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := a.Status(ctx, backend.StatusRequest{Want: music.FieldsAll})
		done <- err
	}()
	<-entered
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled status returned no error")
	}
	close(release)
	if _, err := c.NowPlaying(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, order := b.snapshot()
	if len(order) != 2 || order[1] != "GET /api/v1/playback/now-playing" {
		t.Fatalf("order = %q; the cancelled batch kept reading", order)
	}
}

func expectFor(st music.Status) *music.Expectation {
	return &music.Expectation{TrackID: st.Track.Ref.ID, State: music.StatePlaying, Position: st.Position, At: st.ObservedAt}
}

func TestInferenceIsOffByDefault(t *testing.T) {
	h, d, a := openHarness(t)
	if a.infer {
		t.Fatal("is-playing inference is on by default")
	}
	d.SetPlaying(playingTrack(), time.Second, true)
	p := h.Backend.Facets().Player
	first, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast})
	if err != nil {
		t.Fatal(err)
	}
	before := len(gets(d.requestPaths()))
	st, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast, Expect: expectFor(first)})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(gets(d.requestPaths())) - before; n != 2 || st.Inferred != 0 {
		t.Fatalf("with inference off, a consistent expectation made %d GETs, inferred %b", n, st.Inferred)
	}
}

func TestInferenceSkipsIsPlayingOnlyWhenConsistent(t *testing.T) {
	h, d, a := openHarness(t)
	a.infer = true
	d.SetPlaying(playingTrack(), time.Second, true)
	p := h.Backend.Facets().Player
	first, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast})
	if err != nil {
		t.Fatal(err)
	}
	before := len(gets(d.requestPaths()))
	e := expectFor(first)
	e.At = time.Now()
	st, err := p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast, Expect: e})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(gets(d.requestPaths())) - before; n != 1 || st.Inferred != music.FieldState || st.State != music.StatePlaying {
		t.Fatalf("consistent expectation: %d GETs, inferred %b, state %d", n, st.Inferred, st.State)
	}
	before = len(gets(d.requestPaths()))
	e.TrackID = "other"
	st, err = p.Status(context.Background(), backend.StatusRequest{Want: music.FieldsFast, Expect: e})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(gets(d.requestPaths())) - before; n != 2 || st.Inferred != 0 {
		t.Fatalf("mismatched expectation: %d GETs, inferred %b; want the explicit is-playing", n, st.Inferred)
	}
}
