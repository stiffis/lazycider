package library

import (
	"context"
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

type rig struct {
	t   *testing.T
	clk *clock.Fake
	be  *fake.Backend
	e   *Engine
}

func newRig(t *testing.T, o fake.Options) *rig {
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	o.Clock = clk
	be := fake.New(o)
	return &rig{t: t, clk: clk, be: be, e: NewEngine(Deps{Ctx: context.Background(), Backend: be, Clock: clk})}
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

func plRef(n int) music.ItemRef {
	return music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: fmt.Sprintf("p.%d", n)}
}

func find[T event.Event](evs []event.Event) (T, bool) {
	var zero T
	for _, e := range evs {
		if v, ok := e.(T); ok {
			return v, true
		}
	}
	return zero, false
}

func TestLibraryLoadsPlaylistsAndCopiesTheSlice(t *testing.T) {
	r := newRig(t, fake.Options{})
	out := r.run(r.e.Start())
	pl, ok := find[event.PlaylistsLoaded](out.Events)
	if !ok || len(pl.Playlists) != 3 || pl.Err != nil {
		t.Fatalf("playlists %+v", out.Events)
	}
	pl.Playlists[0].Name = "mutated"
	if r.e.Playlists()[0].Name == "mutated" {
		t.Fatal("event slice aliases the service state")
	}
}

func TestRES07_RefreshDebounced(t *testing.T) {
	r := newRig(t, fake.Options{})
	first := r.e.LoadPlaylists()
	if first.Cmd == nil {
		t.Fatal("first refresh did not start")
	}
	if again := r.e.LoadPlaylists(); again.Cmd != nil {
		t.Fatal("R while a refresh is in flight started another one")
	}
	r.run(first)
	if again := r.e.LoadPlaylists(); again.Cmd == nil {
		t.Fatal("refresh after the first finished was ignored")
	}
	open := r.e.Reload(plRef(1))
	if open.Cmd == nil || r.e.Reload(plRef(1)).Cmd != nil {
		t.Fatal("reload of the open container was not debounced")
	}
}

func TestRES07_SupersededOpenIsCancelledAndDropped(t *testing.T) {
	r := newRig(t, fake.Options{})
	r.be.Control().Hang(fake.EndpointLibrary)
	slow := r.e.Open(plRef(1))
	done := make(chan tea.Msg, 1)
	go func() { done <- slow.Cmd() }()
	for deadline := time.Now().Add(5 * time.Second); r.be.Control().Calls()[fake.EndpointLibrary] == 0; {
		if time.Now().After(deadline) {
			t.Fatal("slow open never reached the backend")
		}
		time.Sleep(time.Millisecond)
	}
	fast := r.e.Open(plRef(2))
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("superseded open was never cancelled")
	}
	if out := r.e.Handle(msg.(svc.Addressed)); len(out.Events) != 0 {
		t.Fatalf("superseded open published %+v", out.Events)
	}
	out := r.run(fast)
	cl, ok := find[event.ContainerLoaded](out.Events)
	if !ok || cl.Ref != plRef(2) || cl.Err != nil {
		t.Fatalf("newest open %+v", out.Events)
	}
}

func TestRES14_ContainerLRUBounded(t *testing.T) {
	r := newRig(t, fake.Options{Playlists: 12})
	r.run(r.e.Start())
	for n := 1; n <= 12; n++ {
		r.run(r.e.Open(plRef(n)))
	}
	if got := r.e.Cached(); got != ContainerLRU {
		t.Fatalf("%d containers cached, want %d", got, ContainerLRU)
	}
	if out := r.e.Open(plRef(12)); out.Cmd != nil || len(out.Events) == 0 {
		t.Fatal("a cached container was fetched again")
	}
	if out := r.e.Open(plRef(1)); out.Cmd == nil {
		t.Fatal("an evicted container was served from memory")
	}
	r.clk.Advance(StaleAfter)
	out := r.e.Open(plRef(12))
	if out.Cmd == nil || len(out.Events) == 0 {
		t.Fatal("a stale container was not served and revalidated")
	}
}

func TestLibraryPagesAppendAndStopAtTheEnd(t *testing.T) {
	r := newRig(t, fake.Options{PageSize: 10})
	out := r.run(r.e.Open(plRef(3)))
	cl, _ := find[event.ContainerLoaded](out.Events)
	if len(cl.Page.Tracks) != 10 || cl.Page.Next == "" || cl.Page.Total != 25 {
		t.Fatalf("first page %+v", cl.Page)
	}
	for cl.Page.Next != "" {
		next := r.e.LoadMore(plRef(3), cl.Page.Next)
		if r.e.LoadMore(plRef(3), cl.Page.Next).Cmd != nil {
			t.Fatal("a second load-more for the same page started")
		}
		out = r.run(next)
		cl, _ = find[event.ContainerLoaded](out.Events)
		if !cl.Append || len(cl.Page.Tracks) == 0 {
			t.Fatalf("appended page %+v", cl)
		}
	}
	ctx, ok := find[event.ContextChanged](out.Events)
	if !ok || len(ctx.Ctx.IDs) != 25 || !ctx.Ctx.Ready || ctx.Ctx.Name != "" && ctx.Ctx.Name != "Playlist 3" {
		t.Fatalf("context %+v", ctx.Ctx)
	}
}

func TestLibraryContextCursorAndPins(t *testing.T) {
	r := newRig(t, fake.Options{})
	r.run(r.e.Start())
	r.run(r.e.Open(plRef(1)))
	out := r.e.SetContextCursor(4)
	ctx, ok := find[event.ContextChanged](out.Events)
	if !ok || ctx.Ctx.Cursor != 4 || ctx.Ctx.Name != "Playlist 1" {
		t.Fatalf("cursor %+v", out.Events)
	}
	if r.e.SetContextCursor(4).Events != nil {
		t.Fatal("unchanged cursor republished the context")
	}
	pins, ok := find[event.PinsChanged](r.e.Pin(plRef(1), 'A', true).Events)
	if !ok || len(pins.Pins) != 1 || pins.Pins[0].Title != "Playlist 1" {
		t.Fatalf("pin %+v", pins)
	}
	if len(r.e.Pin(plRef(1), 'A', true).Events) != 0 {
		t.Fatal("pinning twice republished")
	}
	if pins, _ := find[event.PinsChanged](r.e.Pin(plRef(1), 'A', false).Events); len(pins.Pins) != 0 {
		t.Fatal("unpin kept the pin")
	}
}

func TestLibraryBackendSwapCancelsAndReloads(t *testing.T) {
	r := newRig(t, fake.Options{})
	stale := r.e.Open(plRef(1))
	other := fake.New(fake.Options{Clock: r.clk, Playlists: 5})
	out := r.e.OnEvent(event.BackendSwapped{B: other, Info: other.Info()})
	if msg := stale.Cmd(); msg != nil {
		if got := r.e.Handle(msg.(svc.Addressed)); len(got.Events) != 0 {
			t.Fatal("a result from the old backend was accepted")
		}
	}
	pl, _ := find[event.PlaylistsLoaded](r.run(out).Events)
	if len(pl.Playlists) != 5 {
		t.Fatalf("playlists after the swap %d", len(pl.Playlists))
	}
}

func TestLibrarySongsSectionsAndRecent(t *testing.T) {
	r := newRig(t, fake.Options{})
	if _, ok := find[event.SongsLoaded](r.run(r.e.LoadSongs("")).Events); !ok {
		t.Fatal("songs")
	}
	if _, ok := find[event.SectionLoaded](r.run(r.e.LoadSection(music.SectionAlbums, "")).Events); !ok {
		t.Fatal("section")
	}
	rp := r.e.LoadRecentlyPlayed()
	if r.e.LoadRecentlyPlayed().Cmd != nil {
		t.Fatal("recently played not debounced")
	}
	if _, ok := find[event.RecentlyPlayedLoaded](r.run(rp).Events); !ok {
		t.Fatal("recently played")
	}
}

func TestPinLettersAreUniqueAndKept(t *testing.T) {
	r := newRig(t, fake.Options{})
	r.e.Pin(plRef(1), 'A', true)
	r.e.Pin(plRef(2), 0, true)
	pins, ok := find[event.PinsChanged](r.e.Pin(plRef(2), 'A', true).Events)
	if !ok || len(pins.Marks) != 2 || pins.Marks[0] != 0 || pins.Marks[1] != 'A' {
		t.Fatalf("moving A: %+v", pins)
	}
	if ref, ok := r.e.Marked('A'); !ok || ref != plRef(2) {
		t.Fatalf("A is on %+v", ref)
	}
	if len(r.e.Pin(plRef(2), 0, true).Events) != 0 {
		t.Fatal("pinning again without a letter changed the pin")
	}
	if m, ok := r.e.PinMark(plRef(2)); !ok || m != 'A' {
		t.Fatalf("letter %q %v", m, ok)
	}
	r.e.Pin(plRef(3), 'a', true)
	if m, _ := r.e.PinMark(plRef(3)); m != 0 {
		t.Fatalf("a lowercase letter was kept on a pin: %q", m)
	}
	if _, ok := r.e.Marked(0); ok {
		t.Fatal("the empty letter resolved to a pin")
	}
	r.e.Pin(plRef(2), 0, false)
	if _, ok := r.e.Marked('A'); ok {
		t.Fatal("unpinning kept the letter")
	}
	items, marks := r.e.Pinned()
	if len(items) != len(marks) || len(items) != 2 {
		t.Fatalf("pins %d letters %d", len(items), len(marks))
	}
}
