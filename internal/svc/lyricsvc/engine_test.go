package lyricsvc

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type stub struct {
	mu    sync.Mutex
	calls map[string]int
	reply func(q lyrics.Query) (music.Lyrics, error)
}

func (s *stub) ID() string                   { return "stub" }
func (s *stub) Synced() bool                 { return true }
func (s *stub) Applicable(lyrics.Query) bool { return true }
func (s *stub) Lyrics(_ context.Context, q lyrics.Query) (music.Lyrics, error) {
	s.mu.Lock()
	s.calls[q.Track.Ref.ID]++
	s.mu.Unlock()
	return s.reply(q)
}

func (s *stub) count(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[id]
}

type rig struct {
	t *testing.T
	p *stub
	e *Engine
}

func newRig(t *testing.T, reply func(q lyrics.Query) (music.Lyrics, error)) *rig {
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	p := &stub{calls: map[string]int{}, reply: reply}
	d := lyrics.Descriptor{ID: "stub", Name: "stub", Synced: true, New: func(lyrics.Env) lyrics.Provider { return p }}
	chain := lyrics.NewChain([]lyrics.Descriptor{d}, lyrics.Env{Clock: clk}, lyrics.ChainConfig{CacheEntries: 16, MissTTL: time.Hour})
	return &rig{t: t, p: p, e: NewEngine(Deps{Ctx: context.Background(), Chain: chain, Clock: clk})}
}

func (r *rig) run(out svc.Out) svc.Out {
	r.t.Helper()
	if out.Cmd == nil {
		r.t.Fatal("no command")
	}
	msg, ok := out.Cmd().(svc.Addressed)
	if !ok {
		r.t.Fatal("command did not return a service message")
	}
	return r.e.Handle(msg)
}

func track(id string) event.TrackChanged {
	ref := music.ItemRef{Kind: music.KindSong, Origin: music.OriginCatalog, ID: id}
	return event.TrackChanged{To: ref, Track: music.Track{Ref: ref, Title: "T " + id, Artist: "A"}}
}

func ready(t *testing.T, out svc.Out) event.LyricsReady {
	t.Helper()
	for _, ev := range out.Events {
		if v, ok := ev.(event.LyricsReady); ok {
			return v
		}
	}
	t.Fatalf("no LyricsReady in %+v", out.Events)
	return event.LyricsReady{}
}

func timestampsOnly(lyrics.Query) (music.Lyrics, error) {
	return lyrics.Document("[00:01.00]\n[00:02.50]\n[00:04.00]\n", "stub"), nil
}

func TestRES06_TimestampOnlyLyricsFetchedOnce(t *testing.T) {
	r := newRig(t, timestampsOnly)
	r.e.SetVisible(true)
	r.run(r.e.OnEvent(track("s.1")))
	if r.e.State() == Idle || r.e.State() == Loading {
		t.Fatalf("state after the fetch is %v", r.e.State())
	}
	for range 60 {
		for _, ev := range []event.Event{track("s.1"), event.PlaybackChanged{Changed: music.FieldPosition}} {
			if out := r.e.OnEvent(ev); out.Cmd != nil {
				t.Fatal("a playback event refetched lyrics for the same track")
			}
		}
		r.e.SetVisible(false)
		if out := r.e.SetVisible(true); out.Cmd != nil {
			t.Fatal("showing the panel again refetched lyrics for the same track")
		}
	}
	if n := r.p.count("s.1"); n != 1 {
		t.Fatalf("provider called %d times for one track, want 1", n)
	}
	r.run(r.e.Refresh())
	if n := r.p.count("s.1"); n != 1 {
		t.Fatalf("refresh after a negative answer reached the provider %d times; the chain's negative cache should hold", n)
	}
}

func TestLyricsStatesPerTrack(t *testing.T) {
	boom := errors.New("boom")
	r := newRig(t, func(q lyrics.Query) (music.Lyrics, error) {
		switch q.Track.Ref.ID {
		case "ok":
			return lyrics.Document("[00:01.00]hello\n", "stub"), nil
		case "fail":
			return music.Lyrics{}, boom
		}
		return music.Lyrics{}, music.ErrNoLyrics
	})
	r.e.SetVisible(true)
	cases := []struct {
		id    string
		state State
	}{{"ok", Loaded}, {"none", Empty}, {"fail", Empty}}
	for _, c := range cases {
		out := r.e.OnEvent(track(c.id))
		if r.e.State() != Loading {
			t.Fatalf("%s: state %v before the result", c.id, r.e.State())
		}
		got := ready(t, r.run(out))
		if r.e.State() != c.state || got.Track.ID != c.id {
			t.Fatalf("%s: state %v, event %+v", c.id, r.e.State(), got)
		}
	}
}

func TestLyricsFailureIsStickyUntilRefresh(t *testing.T) {
	boom := errors.New("boom")
	fail := true
	r := newRig(t, func(lyrics.Query) (music.Lyrics, error) {
		if fail {
			return music.Lyrics{}, boom
		}
		return lyrics.Document("[00:01.00]hi\n", "stub"), nil
	})
	r.e.chain.Reconfigure(lyrics.ChainConfig{})
	r.e.SetVisible(true)
	r.run(r.e.OnEvent(track("s.1")))
	r.e.SetVisible(false)
	if out := r.e.SetVisible(true); out.Cmd != nil || r.e.State() != Empty {
		t.Fatalf("state %v; a failed track refetched without R", r.e.State())
	}
	fail = false
	got := ready(t, r.run(r.e.Refresh()))
	if r.e.State() != Loaded || got.Err != nil {
		t.Fatalf("refresh state %v err %v", r.e.State(), got.Err)
	}
}

func TestHiddenLyricsAreFetchedOnlyWhenShown(t *testing.T) {
	r := newRig(t, timestampsOnly)
	if out := r.e.OnEvent(track("s.1")); out.Cmd != nil {
		t.Fatal("hidden panel fetched lyrics")
	}
	out := r.e.SetVisible(true)
	if out.Cmd == nil {
		t.Fatal("showing the panel did not fetch")
	}
	if _, ok := out.Events[0].(event.LyricsLoading); !ok {
		t.Fatalf("events %+v", out.Events)
	}
}

func TestStaleLyricsResultIsDropped(t *testing.T) {
	r := newRig(t, timestampsOnly)
	r.e.SetVisible(true)
	first := r.e.OnEvent(track("s.1"))
	r.e.OnEvent(track("s.2"))
	msg := first.Cmd().(svc.Addressed)
	if out := r.e.Handle(msg); len(out.Events) != 0 {
		t.Fatalf("stale result published %+v", out.Events)
	}
	if r.e.State() != Loading || r.e.Track().ID != "s.2" {
		t.Fatalf("state %v track %q", r.e.State(), r.e.Track().ID)
	}
}

func TestRefreshIsIgnoredWhileInFlight(t *testing.T) {
	r := newRig(t, timestampsOnly)
	r.e.SetVisible(true)
	out := r.e.OnEvent(track("s.1"))
	if again := r.e.Refresh(); again.Cmd != nil {
		t.Fatal("refresh during a fetch started another")
	}
	r.run(out)
}

func TestLyricsSuspendedWhileDisconnected(t *testing.T) {
	r := newRig(t, timestampsOnly)
	r.e.SetVisible(true)
	r.e.OnEvent(event.ConnectionChanged{Health: event.Health{Failures: 2}})
	if out := r.e.OnEvent(track("s.1")); out.Cmd != nil {
		t.Fatal("fetched lyrics while disconnected")
	}
	if out := r.e.OnEvent(event.ConnectionChanged{Health: event.Health{Connected: true}}); out.Cmd == nil {
		t.Fatal("reconnecting did not fetch the pending lyrics")
	}
}

func TestProvidersChangedAndBackendSwapReset(t *testing.T) {
	r := newRig(t, timestampsOnly)
	r.e.SetVisible(true)
	r.run(r.e.OnEvent(track("s.1")))
	if out := r.e.OnEvent(event.LyricsProvidersChanged{}); out.Cmd == nil {
		t.Fatal("a provider change did not refetch the visible track")
	}
	r.e.OnEvent(event.BackendSwapped{Info: backend.Info{Name: "fake"}})
	if r.e.State() != Idle || r.e.Track().ID != "" {
		t.Fatalf("swap kept state %v track %q", r.e.State(), r.e.Track().ID)
	}
}
