package playback

import (
	"runtime"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

func newWatchRig(t *testing.T) *rig {
	t.Helper()
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	be := fake.New(fake.Options{Clock: clk})
	return &rig{t: t, clk: clk, be: be, s: New(be, Options{Profile: Normal(), Clock: clk})}
}

func split(t *testing.T, out svc.Out) (cycle, watch tea.Cmd) {
	t.Helper()
	batch, ok := out.Cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("start with a watcher returned %T, want a batch of the first cycle and the watcher", batch)
	}
	return batch[0], batch[1]
}

func async(cmd tea.Cmd) <-chan tea.Msg {
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	return ch
}

func TestWatchModeFetchesExactlyTheChangedFields(t *testing.T) {
	r := newWatchRig(t)
	r.be.Control().SetPlaying(song("a"), 0, true)
	cycle, watch := split(t, r.s.Start())
	r.s.Handle(r.plain(cycle))
	got := async(watch)
	before := r.be.Control().Calls()
	deadline := time.After(5 * time.Second)
	var msg tea.Msg
	for msg == nil {
		r.be.Control().Notify(music.Change{Fields: music.FieldVolume})
		select {
		case msg = <-got:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("watcher never delivered the change")
		}
	}
	out := r.s.Handle(msg.(svc.Addressed))
	if !r.s.Watching() {
		t.Fatal("a delivered change did not switch to watch mode")
	}
	next, arm := split(t, out)
	r.s.Handle(r.plain(arm))
	after := r.be.Control().Calls()
	if after[fake.EndpointStatus]-before[fake.EndpointStatus] != 1 || after[fake.EndpointVolume]-before[fake.EndpointVolume] != 1 {
		t.Fatalf("calls before %v after %v; a volume change must fetch exactly one status and its volume", before, after)
	}
	if after[fake.EndpointAutoplay] != before[fake.EndpointAutoplay] || after[fake.EndpointQueue] != before[fake.EndpointQueue] {
		t.Fatalf("calls before %v after %v; unchanged fields were fetched", before, after)
	}
	if r.s.armedIn < WatchAnchor {
		t.Fatalf("polling while watching re-arms in %v, want at least %v", r.s.armedIn, WatchAnchor)
	}
	r.s.Stop()
	if m := next(); m == nil {
		t.Fatal("the re-armed receive did not return after Stop")
	} else if o := r.s.Handle(m.(svc.Addressed)); o.Cmd != nil {
		t.Fatal("a receive after Stop re-armed the watcher")
	}
}

func TestWatchClosedFallsBackToPolling(t *testing.T) {
	r := newWatchRig(t)
	r.s.Start()
	seq := r.s.w.seq
	if out := r.s.Handle(watchMsg{seq: seq}); out.Cmd != nil {
		t.Fatal("a closed watch channel re-armed")
	}
	if r.s.Watching() || r.s.w.open {
		t.Fatal("a closed watcher is still marked open")
	}
}

func goroutinesSettle(t *testing.T, want int) int {
	t.Helper()
	n := runtime.NumGoroutine()
	for deadline := time.Now().Add(3 * time.Second); n > want && time.Now().Before(deadline); n = runtime.NumGoroutine() {
		time.Sleep(5 * time.Millisecond)
	}
	return n
}

func TestREQ01RES_GoroutinesReturnToBaseline(t *testing.T) {
	base := runtime.NumGoroutine()
	r := newWatchRig(t)
	r.be.Control().SetPlaying(song("a"), 0, true)
	cycle, watch := split(t, r.s.Start())
	r.s.Handle(r.plain(cycle))
	first := async(watch)
	other := fake.New(fake.Options{Clock: r.clk})
	out := r.s.OnEvent(event.BackendSwapped{B: other, Info: other.Info()})
	if m := (<-first).(svc.Addressed); r.s.Handle(m).Cmd != nil {
		t.Fatal("the old backend's watcher re-armed after the swap")
	}
	cycle, watch = split(t, out)
	r.s.Handle(r.plain(cycle))
	second := async(watch)
	for range 3 {
		r.s.Do(Action{Kind: ActVolume, Delta: 1})
	}
	r.s.Stop()
	<-second
	if n := goroutinesSettle(t, base); n > base {
		buf := make([]byte, 1<<16)
		t.Fatalf("goroutines %d after Stop, baseline %d\n%s", n, base, buf[:runtime.Stack(buf, true)])
	}
}
