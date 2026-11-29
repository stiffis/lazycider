package catalog

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

func newEngine(t *testing.T) (*Engine, *fake.Backend) {
	be := fake.New(fake.Options{Clock: clock.NewFake(time.Unix(1_000_000, 0))})
	return NewEngine(Deps{Ctx: context.Background(), Backend: be}), be
}

func run(t *testing.T, e *Engine, out svc.Out) svc.Out {
	t.Helper()
	if out.Cmd == nil {
		t.Fatal("no command")
	}
	return e.Handle(out.Cmd().(svc.Addressed))
}

func album(n string) music.ItemRef {
	return music.ItemRef{Kind: music.KindAlbum, Origin: music.OriginCatalog, ID: "al." + n}
}

func waitCalls(t *testing.T, be *fake.Backend, endpoint string, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); be.Control().Calls()[endpoint] < n; {
		if time.Now().After(deadline) {
			t.Fatalf("%s never reached %d calls", endpoint, n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRES07_SearchCoalescesToTheNewestQuery(t *testing.T) {
	e, be := newEngine(t)
	be.Control().Hang(fake.EndpointCatalog)
	first := e.Search("song")
	done := make(chan tea.Msg, 1)
	go func() { done <- first.Cmd() }()
	waitCalls(t, be, fake.EndpointCatalog, 1)
	second := e.Search("  catalog  ")
	if _, ok := second.Events[0].(event.SearchStarted); !ok || e.Query() != "catalog" {
		t.Fatalf("second search %+v", second.Events)
	}
	select {
	case msg := <-done:
		if out := e.Handle(msg.(svc.Addressed)); len(out.Events) != 0 {
			t.Fatal("superseded search was published")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("superseded search was not cancelled")
	}
	out := run(t, e, second)
	sl, ok := out.Events[0].(event.SearchLoaded)
	if !ok || sl.Query != "catalog" || sl.Err != nil || len(sl.Results.Songs) == 0 {
		t.Fatalf("newest search %+v", out.Events)
	}
}

func TestK14_NewQueryInvalidatesDetailAndPreview(t *testing.T) {
	e, _ := newEngine(t)
	detail := e.Open(album("1"))
	prev := e.Preview(album("2"))
	e.Search("x")
	if out := e.Handle(detail.Cmd().(svc.Addressed)); len(out.Events) != 0 {
		t.Fatal("detail from the previous query was published")
	}
	if out := e.Handle(prev.Cmd().(svc.Addressed)); len(out.Events) != 0 {
		t.Fatal("preview from the previous query was published")
	}
}

func TestEmptySearchMakesNoRequest(t *testing.T) {
	e, be := newEngine(t)
	out := e.Search("   ")
	if out.Cmd != nil || len(out.Events) != 2 || be.Control().Calls()[fake.EndpointCatalog] != 0 {
		t.Fatalf("empty search %+v", out)
	}
}

func TestOpenDebouncesTheSameItemAndCopies(t *testing.T) {
	e, _ := newEngine(t)
	open := e.Open(album("1"))
	if e.Open(album("1")).Cmd != nil {
		t.Fatal("opening the same item twice started two requests")
	}
	dl := run(t, e, open).Events[0].(event.DetailLoaded)
	if dl.Err != nil || len(dl.Detail.Tracks) != 5 {
		t.Fatalf("detail %+v", dl)
	}
}

func TestPreviewLRUIsBounded(t *testing.T) {
	e, be := newEngine(t)
	for i := range PreviewLRU + 4 {
		ref := album("1")
		if i%3 == 1 {
			ref = album("2")
		} else if i%3 == 2 {
			ref = album("3")
		}
		ref.ID += string(rune('a' + i%26))
		out := e.Preview(ref)
		if out.Cmd != nil {
			run(t, e, out)
		}
	}
	if e.Cached() > PreviewLRU {
		t.Fatalf("%d previews cached", e.Cached())
	}
	before := be.Control().Calls()[fake.EndpointCatalog]
	out := run(t, e, e.Preview(album("1")))
	if out.Events[0].(event.PreviewLoaded).Err != nil {
		t.Fatal("preview failed")
	}
	if out := e.Preview(album("1")); out.Cmd != nil || len(out.Events) != 1 {
		t.Fatal("a cached preview was fetched again")
	}
	if be.Control().Calls()[fake.EndpointCatalog] != before+1 {
		t.Fatal("preview cache missed")
	}
}

func TestBrowseIsCachedPerPage(t *testing.T) {
	e, _ := newEngine(t)
	out := run(t, e, e.Browse(music.BrowseHome))
	if out.Events[0].(event.BrowseLoaded).Err != nil {
		t.Fatal("browse failed")
	}
	if out := e.Browse(music.BrowseHome); out.Cmd != nil {
		t.Fatal("browse page fetched twice")
	}
	e.DropBrowse()
	if out := e.Browse(music.BrowseHome); out.Cmd == nil {
		t.Fatal("dropped browse cache still served")
	}
}
