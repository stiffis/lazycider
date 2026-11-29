package mpris

import (
	"context"
	"maps"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/backendtest"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
)

type fakePlayer struct {
	mu         sync.Mutex
	properties map[string]dbus.Variant
	failures   map[string]backend.ErrKind
	calls      map[string]int
	hang       string
}

func newPlayer() *fakePlayer {
	return &fakePlayer{properties: map[string]dbus.Variant{}, failures: map[string]backend.ErrKind{}, calls: map[string]int{}}
}

func (f *fakePlayer) SetPlaying(t music.Track, pos time.Duration, playing bool) {
	state := "Paused"
	if playing {
		state = "Playing"
	}
	f.properties["PlaybackStatus"] = dbus.MakeVariant(state)
	f.properties["Position"] = dbus.MakeVariant(pos.Microseconds())
	f.properties["Metadata"] = dbus.MakeVariant(map[string]dbus.Variant{"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/track/one")), "xesam:title": dbus.MakeVariant(t.Title), "xesam:artist": dbus.MakeVariant([]string{t.Artist}), "xesam:album": dbus.MakeVariant(t.Album), "mpris:length": dbus.MakeVariant(t.Duration.Microseconds())})
}

func (f *fakePlayer) SetStopped() {
	f.properties["PlaybackStatus"] = dbus.MakeVariant("Stopped")
	f.properties["Metadata"] = dbus.MakeVariant(map[string]dbus.Variant{})
}

func (f *fakePlayer) SetVolume(v int) { f.properties["Volume"] = dbus.MakeVariant(float64(v) / 100) }

func (f *fakePlayer) SetQueue([]music.Track, int) {}

func (f *fakePlayer) SetHostile(bool) {}

func (f *fakePlayer) FailNext(key string, k backend.ErrKind) { f.failures[key] = k }

func (f *fakePlayer) Hang(key string) { f.hang = key }

func (f *fakePlayer) Calls() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.calls)
}

func (f *fakePlayer) MaxConcurrent() int { return 0 }

func (f *fakePlayer) CallWithContext(ctx context.Context, method string, _ dbus.Flags, args ...any) *dbus.Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := backendtest.EndpointControl
	if method == props+".GetAll" {
		key = backendtest.EndpointStatus
	}
	f.calls[key]++
	call := new(dbus.Call)
	if f.hang == key {
		<-ctx.Done()
		call.Err = ctx.Err()
		return call
	}
	if k, ok := f.failures[key]; ok {
		delete(f.failures, key)
		call.Err = backend.NewError("", k, 0, "")
		return call
	}
	switch method {
	case props + ".GetAll":
		p := maps.Clone(f.properties)
		if _, ok := f.failures[backendtest.EndpointVolume]; ok {
			delete(f.failures, backendtest.EndpointVolume)
			delete(p, "Volume")
		}
		call.Body = []any{p}
	case props + ".Set":
		f.properties[args[1].(string)] = args[2].(dbus.Variant)
	}
	return call
}

func TestBackendConformance(t *testing.T) {
	backendtest.Run(t, func(t *testing.T) backendtest.Harness {
		f := newPlayer()
		c := &client{object: f, name: prefix + "test", modes: caps.Shuffle | caps.Repeat, volume: make(chan struct{}, 1), clock: clock.Real{}}
		c.facets = backend.Facets{Player: c, Volume: c, Modes: c, Seeker: c, Lyrics: c}
		return backendtest.Harness{Backend: c, Driver: f}
	})
}

func TestSECFS08_VariantTypeConfusion(t *testing.T) {
	f := newPlayer()
	f.SetPlaying(music.Track{Title: strings.Repeat("界", 600)}, 0, true)
	c := &client{object: f, clock: clock.Real{}}
	f.properties["Rate"] = dbus.MakeVariant(math.Inf(1))
	f.properties["Volume"] = dbus.MakeVariant(math.NaN())
	f.properties["Position"] = dbus.MakeVariant(int64(math.MaxInt64))
	st, err := c.Status(t.Context(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil || st.Rate != 0 || !st.HasTrack || len(st.Track.Title) > 512 || st.Position != 24*time.Hour || st.Known&music.FieldVolume != 0 {
		t.Fatalf("invalid bounds %+v %v", st, err)
	}
	f.properties["Rate"] = dbus.MakeVariant(2.0)
	f.properties["Position"] = dbus.MakeVariant(int64(0))
	st, err = c.Status(t.Context(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil || st.PositionAt(st.ObservedAt.Add(time.Second)) != 2*time.Second {
		t.Fatalf("double-speed position: %+v %v", st, err)
	}
	f.properties["Metadata"] = dbus.MakeVariant(4)
	f.properties["Position"] = dbus.MakeVariant("unknown")
	st, err = c.Status(t.Context(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil || st.HasTrack || st.Known&(music.FieldPosition|music.FieldTrack) != 0 {
		t.Fatalf("unexpected fields %+v %v", st, err)
	}
}

func TestSECFS08_SignalFloodCoalesced(t *testing.T) {
	s := &signals{dirty: make(chan struct{}, 1), owner: ":1.3"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch := s.watch(ctx, ctx)
	<-ch
	sig := &dbus.Signal{Path: path, Sender: ":1.4"}
	s.DeliverSignal(player, "Seeked", sig)
	if len(s.dirty) != 0 {
		t.Fatal("accepted another player")
	}
	sig.Sender = s.owner
	go func() {
		for range 10000 {
			s.DeliverSignal(player, "Seeked", sig)
		}
	}()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("no signal")
	}
	select {
	case <-ch:
		t.Fatal("updates less than 100ms apart")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestPlayerSelectionRejectsInvalidNames(t *testing.T) {
	for _, s := range []string{"a/b", "player's", strings.Repeat("a", 129)} {
		_, err := open(t.Context(), map[string]string{"player": s}, backend.Env{})
		if be, ok := err.(*backend.Error); !ok || be.Kind != backend.KindRejectedConfig {
			t.Fatalf("name accepted: %q", s)
		}
	}
}

// Run inside a fresh dbus-run-session. Never interact with a desktop player's bus.
func TestPrivateSession(t *testing.T) {
	if os.Getenv("LAZYCIDER_TEST_PRIVATE_BUS") != "1" {
		t.Skip("requires dbus-run-session")
	}
	srv, err := session(t.Context(), &signals{dirty: make(chan struct{}, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	name := prefix + "lazycider_test"
	reply, err := srv.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	service := &busFixture{paused: make(chan struct{}, 1)}
	if err = srv.Export(service, path, props); err != nil {
		t.Fatal(err)
	}
	if err = srv.Export(service, path, player); err != nil {
		t.Fatal(err)
	}
	b, err := open(t.Context(), map[string]string{"player": "lazycider_test"}, backend.Env{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if !b.Caps().Has(caps.Shuffle) || b.Caps().Has(caps.Repeat) {
		t.Fatalf("optional playback modes: %v", b.Caps())
	}
	st, err := b.Facets().Player.Status(t.Context(), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil || st.Track.Title != "Bus track" {
		t.Fatal(st, err)
	}
	if err = b.Facets().Player.PlayPause(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-service.paused:
	default:
		t.Fatal("PlayPause not delivered")
	}
	ch, err := b.Facets().Watch.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	<-ch
	if err = srv.Emit(path, player+".Seeked", int64(1234)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("signal not delivered")
	}
}

type busFixture struct{ paused chan struct{} }

func (b *busFixture) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	f := newPlayer()
	f.SetPlaying(music.Track{Title: "Bus track"}, 2*time.Second, true)
	f.properties["CanControl"] = dbus.MakeVariant(true)
	f.properties["Shuffle"] = dbus.MakeVariant(false)
	return f.properties, nil
}

func (b *busFixture) PlayPause() *dbus.Error { b.paused <- struct{}{}; return nil }
