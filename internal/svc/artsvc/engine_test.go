package artsvc

import (
	"context"
	"fmt"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type recorder struct {
	mu    sync.Mutex
	urls  []string
	ctxs  map[string]context.Context
	block chan struct{}
}

func (r *recorder) load(ctx context.Context, ref music.ArtworkRef, px int, _ backend.ArtworkSource) (*artwork.Image, error) {
	r.mu.Lock()
	r.urls = append(r.urls, ref.URL)
	r.ctxs[ref.URL] = ctx
	r.mu.Unlock()
	if r.block != nil {
		select {
		case <-r.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &artwork.Image{ID: uint64(len(ref.URL)), W: px, H: px}, nil
}

func newEngine() (*Engine, *recorder) {
	r := &recorder{ctxs: map[string]context.Context{}}
	e := NewEngine(Deps{Ctx: context.Background()})
	e.load = r.load
	return e, r
}

func art(n int) music.ArtworkRef {
	return music.ArtworkRef{URL: fmt.Sprintf("https://example.invalid/%d.jpg", n), Origin: music.ArtBackend}
}

func reqs(from, to int) []Request {
	var out []Request
	for i := from; i < to; i++ {
		out = append(out, Request{Token: uint16(i), Ref: art(i), Px: 100})
	}
	return out
}

func flatten(cmd tea.Cmd) []tea.Cmd {
	if cmd == nil {
		return nil
	}
	return []tea.Cmd{cmd}
}

func runAll(t *testing.T, e *Engine, cmd tea.Cmd) []event.ArtReady {
	t.Helper()
	var got []event.ArtReady
	queue := flatten(cmd)
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		switch m := c().(type) {
		case tea.BatchMsg:
			for _, sub := range m {
				queue = append(queue, flatten(sub)...)
			}
		case svc.Addressed:
			out := e.Handle(m)
			for _, ev := range out.Events {
				got = append(got, ev.(event.ArtReady))
			}
			queue = append(queue, flatten(out.Cmd)...)
		}
	}
	return got
}

func TestArtAtMostFourInFlightVisibleFirst(t *testing.T) {
	e, r := newEngine()
	out := e.Want(reqs(0, 10))
	if e.InFlight() != MaxInFlight || e.Pending() != 6 {
		t.Fatalf("in flight %d pending %d", e.InFlight(), e.Pending())
	}
	got := runAll(t, e, out.Cmd)
	if len(got) != 10 || e.InFlight() != 0 || e.Pending() != 0 {
		t.Fatalf("delivered %d, in flight %d, pending %d", len(got), e.InFlight(), e.Pending())
	}
	for i := range MaxInFlight {
		if r.urls[i] != art(i).URL {
			t.Fatalf("load order %v; the first visible requests must start first", r.urls)
		}
	}
}

func TestArtDroppedTokensAreCancelledAndNeverPublished(t *testing.T) {
	e, r := newEngine()
	r.block = make(chan struct{})
	out := e.Want(reqs(0, 2))
	batch := out.Cmd().(tea.BatchMsg)
	results := make(chan tea.Msg, len(batch))
	for _, c := range batch {
		go func(c tea.Cmd) { results <- c() }(c)
	}
	for {
		r.mu.Lock()
		n := len(r.ctxs)
		r.mu.Unlock()
		if n == 2 {
			break
		}
	}
	e.Drop([]uint16{0})
	r.mu.Lock()
	dropped := r.ctxs[art(0).URL]
	r.mu.Unlock()
	<-dropped.Done()
	close(r.block)
	var published []event.ArtReady
	for range batch {
		if o := e.Handle((<-results).(svc.Addressed)); len(o.Events) > 0 {
			published = append(published, o.Events[0].(event.ArtReady))
		}
	}
	if len(published) != 1 || published[0].Token != 1 {
		t.Fatalf("published %+v, want only token 1", published)
	}
}

func TestArtAcceptsOnlyTheCurrentTokenAndRef(t *testing.T) {
	e, _ := newEngine()
	first := e.Want([]Request{{Token: 7, Ref: art(1), Px: 100}})
	e.Want([]Request{{Token: 7, Ref: art(2), Px: 100}})
	if o := e.Handle(first.Cmd().(svc.Addressed)); len(o.Events) != 0 {
		t.Fatalf("a result for a replaced ref was published: %+v", o.Events)
	}
	if again := e.Want([]Request{{Token: 7, Ref: art(2), Px: 100}}); again.Cmd != nil {
		t.Fatal("an identical in-flight request started again")
	}
}

func TestArtRequestedOnlyOnTrackChanged(t *testing.T) {
	e, r := newEngine()
	tr := music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "s.1"}, Art: art(1)}
	runAll(t, e, e.OnEvent(event.TrackChanged{To: tr.Ref, Track: tr}).Cmd)
	for range 30 {
		if out := e.OnEvent(event.PlaybackChanged{Changed: music.FieldsAll, Status: music.Status{Track: tr}}); out.Cmd != nil {
			t.Fatal("a playback change requested art")
		}
		if out := e.OnEvent(event.TrackChanged{To: tr.Ref, Track: tr}); out.Cmd != nil {
			t.Fatal("the same cover was requested twice")
		}
	}
	if len(r.urls) != 1 {
		t.Fatalf("art loaded %d times, want 1", len(r.urls))
	}
	if out := e.OnEvent(event.TrackChanged{To: tr.Ref, Track: music.Track{Ref: tr.Ref}}); out.Cmd != nil {
		t.Fatal("a track without art requested art")
	}
}

func TestArtPendingIsBounded(t *testing.T) {
	e, _ := newEngine()
	e.Want(reqs(0, 4))
	e.Want(reqs(4, 4+MaxPending+40))
	if e.Pending() != MaxPending {
		t.Fatalf("pending %d, want %d", e.Pending(), MaxPending)
	}
}

func TestArtBackendSwapCancelsEverything(t *testing.T) {
	e, _ := newEngine()
	e.Want(reqs(0, 8))
	e.OnEvent(event.BackendSwapped{})
	if e.InFlight() != 0 || e.Pending() != 0 {
		t.Fatalf("in flight %d pending %d after a swap", e.InFlight(), e.Pending())
	}
}
