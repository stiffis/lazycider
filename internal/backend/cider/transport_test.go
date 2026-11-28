package cider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type bridge struct {
	mu       sync.Mutex
	inflight int
	peak     int
	order    []string
	gate     map[string]chan struct{}
	entered  map[string]chan struct{}
	ctxs     []context.Context
}

func newBridge() *bridge {
	return &bridge{gate: map[string]chan struct{}{}, entered: map[string]chan struct{}{}}
}

func (b *bridge) hold(key string) (entered, release chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.gate[key] = make(chan struct{})
	b.entered[key] = make(chan struct{})
	return b.entered[key], b.gate[key]
}

func (b *bridge) RoundTrip(r *http.Request) (*http.Response, error) {
	key := r.Method + " " + r.URL.Path
	if r.URL.Path == "/api/v1/amapi/run-v3" {
		key = "run-v3 " + runV3Path(r)
	}
	b.mu.Lock()
	b.inflight++
	b.peak = max(b.peak, b.inflight)
	b.order = append(b.order, key)
	b.ctxs = append(b.ctxs, r.Context())
	gate, entered := b.gate[key], b.entered[key]
	delete(b.gate, key)
	delete(b.entered, key)
	b.mu.Unlock()
	if entered != nil {
		close(entered)
		<-gate
	}
	time.Sleep(50 * time.Microsecond)
	b.mu.Lock()
	b.inflight--
	b.mu.Unlock()
	switch {
	case strings.HasPrefix(key, "run-v3 /v1/me/library/playlists/p/tracks?offset=1"):
		return reply(200, `{"data":{"data":[{"id":"i.2","type":"library-songs","attributes":{"name":"Two"}}]}}`), nil
	case strings.HasPrefix(key, "run-v3 "):
		return reply(200, `{"data":{"data":[{"id":"i.1","type":"library-songs","attributes":{"name":"One"}}],"next":"/v1/me/library/playlists/p/tracks?offset=1"}}`), nil
	case key == "GET /api/v1/playback/now-playing":
		return reply(200, `{"status":"ok","info":{"name":"x","playParams":{"id":"1"}}}`), nil
	case key == "GET /api/v1/playback/is-playing":
		return reply(200, `{"status":"ok","is_playing":true}`), nil
	case key == "GET /api/v1/playback/volume":
		return reply(200, `{"status":"ok","volume":0.5}`), nil
	case key == "GET /api/v1/playback/autoplay":
		return reply(200, `{"status":"ok","value":false}`), nil
	case key == "GET /api/v1/playback/queue":
		return reply(200, `[]`), nil
	}
	return reply(200, `{"status":"ok"}`), nil
}

func runV3Path(r *http.Request) string {
	b := make([]byte, 512)
	n, _ := r.Body.Read(b)
	s := string(b[:n])
	s = strings.TrimPrefix(s, `{"path":"`)
	return strings.TrimSuffix(s, `"}`)
}

func (b *bridge) snapshot() (int, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.peak, append([]string(nil), b.order...)
}

func bridged(b *bridge) *Client {
	c := New("http://cider.test", "tok")
	c.http.Transport = b
	c.tr.settle = 0
	c.tr.retryGap = 0
	return c
}

func waitQueued(t *testing.T, c *Client, p prio, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c.tr.slot.mu.Lock()
		got := len(c.tr.slot.waiting[p])
		c.tr.slot.mu.Unlock()
		if got >= n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("priority %d never had %d waiters", p, n)
}

func TestInvariantB1_SlotNeverOverlapsUnderCancellation(t *testing.T) {
	b := newBridge()
	c := bridged(b)
	var wg sync.WaitGroup
	for i := range 48 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(i%5)*200*time.Microsecond)
			defer cancel()
			if i%7 == 0 {
				ctx = context.Background()
			}
			switch i % 4 {
			case 0:
				_, _ = c.NowPlaying(ctx)
			case 1:
				_ = c.PlayPause(ctx)
			case 2:
				_, _ = c.ListPlaylistTracks(ctx, "p")
			default:
				_, _, _ = c.QueueTracks(ctx)
			}
		}()
	}
	wg.Wait()
	if _, err := c.NowPlaying(context.Background()); err != nil {
		t.Fatalf("the slot leaked after cancellations: %v", err)
	}
	if peak, _ := b.snapshot(); peak != 1 {
		t.Fatalf("%d requests overlapped on the Cider bridge", peak)
	}
	c.tr.slot.mu.Lock()
	defer c.tr.slot.mu.Unlock()
	for p, q := range c.tr.slot.waiting {
		if len(q) != 0 {
			t.Errorf("priority %d kept %d cancelled waiters", p, len(q))
		}
	}
	if c.tr.slot.busy {
		t.Error("the slot stayed busy with nobody holding it")
	}
}

func TestRES07_ControlsAndPollsJumpAheadOfPagination(t *testing.T) {
	b := newBridge()
	c := bridged(b)
	entered, release := b.hold("run-v3 /v1/me/library/playlists/p/tracks?limit=100")
	pages := make(chan error, 1)
	go func() {
		_, err := c.ListPlaylistTracks(context.Background(), "p")
		pages <- err
	}()
	<-entered
	polled, controlled := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := c.NowPlaying(context.Background())
		polled <- err
	}()
	waitQueued(t, c, prioPoll, 1)
	go func() { controlled <- c.PlayPause(context.Background()) }()
	waitQueued(t, c, prioControl, 1)
	close(release)
	for _, ch := range []chan error{pages, polled, controlled} {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	_, order := b.snapshot()
	want := []string{
		"run-v3 /v1/me/library/playlists/p/tracks?limit=100",
		"POST /api/v1/playback/playpause",
		"GET /api/v1/playback/now-playing",
		"run-v3 /v1/me/library/playlists/p/tracks?offset=1\\u0026limit=100",
	}
	if strings.Join(order, "|") != strings.Join(want, "|") {
		t.Fatalf("order = %q, want %q", order, want)
	}
}

type fakeTime struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func (f *fakeTime) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeTime) Sleep(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	f.sleeps = append(f.sleeps, d)
	f.now = f.now.Add(d)
	f.mu.Unlock()
	return ctx.Err()
}

func (f *fakeTime) advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()
}

func (f *fakeTime) taken() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]time.Duration(nil), f.sleeps...)
	f.sleeps = nil
	return out
}

func clocked(rt http.RoundTripper) (*Client, *fakeTime) {
	ft := &fakeTime{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	c := New("http://cider.test", "")
	c.http.Transport = rt
	c.tr.now, c.tr.sleep = ft.Now, ft.Sleep
	return c, ft
}

func TestInvariantB2_SettleGateDelaysOnlyTheNextHolder(t *testing.T) {
	c, ft := clocked(newBridge())
	ctx := context.Background()
	if err := c.PlayPause(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ft.taken(); len(got) != 0 {
		t.Fatalf("the POST caller slept %v; the settle belongs to the next holder", got)
	}
	ft.advance(40 * time.Millisecond)
	if _, err := c.NowPlaying(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ft.taken(); len(got) != 1 || got[0] != defaultSettle-40*time.Millisecond {
		t.Fatalf("next holder slept %v, want [%v]", got, defaultSettle-40*time.Millisecond)
	}
	if _, err := c.NowPlaying(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ft.taken(); len(got) != 0 {
		t.Fatalf("a second GET slept %v after the settle was consumed", got)
	}
	ft.advance(time.Second)
	_ = c.PlayPause(ctx)
	ft.advance(time.Second)
	if _, err := c.NowPlaying(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ft.taken(); len(got) != 0 {
		t.Fatalf("an expired settle still slept %v", got)
	}
}

func TestInvariantB2_FailedPostSetsNoSettle(t *testing.T) {
	c, ft := clocked(mockTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			return reply(500, `{}`), nil
		}
		return reply(200, `{"info":null}`), nil
	}))
	if c.PlayPause(context.Background()) == nil {
		t.Fatal("a failed POST returned no error")
	}
	if _, err := c.NowPlaying(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ft.taken(); len(got) != 0 {
		t.Fatalf("a failed POST delayed the next holder by %v", got)
	}
}

func TestInvariantB2_CancelledSettleWaitKeepsTheGate(t *testing.T) {
	c, ft := clocked(newBridge())
	if err := c.PlayPause(context.Background()); err != nil {
		t.Fatal(err)
	}
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	c.tr.sleep = func(ctx context.Context, d time.Duration) error { return context.Canceled }
	if err := c.tr.hold(context.Background(), prioPoll, func(ctx context.Context) error { return c.tr.waitSettle(dead) }); err == nil {
		t.Fatal("an interrupted settle wait returned no error")
	}
	c.tr.sleep = ft.Sleep
	if _, err := c.NowPlaying(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ft.taken(); len(got) != 1 || got[0] != defaultSettle {
		t.Fatalf("after an interrupted wait the next holder slept %v, want [%v]", got, defaultSettle)
	}
}

func TestInvariantB3_ShapeRetriesUseTheInjectedGapAndStopOnCancel(t *testing.T) {
	calls := 0
	c, ft := clocked(mockTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return reply(200, `{"is_playing":0.5}`), nil
	}))
	if _, err := c.IsPlaying(context.Background()); err == nil || calls != shapeAttempts {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	if got := ft.taken(); len(got) != shapeAttempts-1 || got[0] != defaultRetryGap {
		t.Fatalf("retry gaps = %v", got)
	}
	calls = 0
	ctx, cancel := context.WithCancel(context.Background())
	c.tr.sleep = func(context.Context, time.Duration) error { cancel(); return context.Canceled }
	if _, err := c.IsPlaying(ctx); err == nil || calls != 1 {
		t.Fatalf("a cancelled retry kept going: calls=%d err=%v", calls, err)
	}
}

func TestNET12_RequestOnTheWireOutlivesTheCallerWithItsOwnDeadline(t *testing.T) {
	b := newBridge()
	c := bridged(b)
	entered, release := b.hold("GET /api/v1/playback/now-playing")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c.NowPlaying(ctx)
		done <- err
	}()
	<-entered
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the caller did not return after cancel")
	}
	b.mu.Lock()
	wire := b.ctxs[len(b.ctxs)-1]
	b.mu.Unlock()
	if wire.Err() != nil {
		t.Fatal("cancelling the caller cancelled the request on the wire")
	}
	if dl, ok := wire.Deadline(); !ok || time.Until(dl) > defaultWire {
		t.Fatalf("wire deadline = %v, %v", dl, ok)
	}
	queued := make(chan error, 1)
	go func() {
		_, err := c.NowPlaying(context.Background())
		queued <- err
	}()
	waitQueued(t, c, prioPoll, 1)
	close(release)
	if err := <-queued; err != nil {
		t.Fatalf("the next holder failed after the stale result was dropped: %v", err)
	}
}
