package grid

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane/panetest"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func items(n int) []music.Item {
	out := make([]music.Item, n)
	for i := range out {
		out[i] = music.Item{Ref: music.ItemRef{Kind: music.KindAlbum, ID: "al" + strconv.Itoa(i)}, Title: "Album " + strconv.Itoa(i), Subtitle: "Artist"}
	}
	return out
}

func albums(n int, next music.PageToken) event.SectionLoaded {
	return event.SectionLoaded{Section: music.SectionAlbums, Page: music.ItemPage{Items: items(n), Next: next}}
}

func TestGridConformsToTheComponentKit(t *testing.T) {
	hostile := func(s string) []event.Event {
		it := items(3)
		it[1].Title, it[1].Subtitle = s, s
		return []event.Event{event.SectionLoaded{Section: music.SectionAlbums, Page: music.ItemPage{Items: it}}}
	}
	panetest.Run(t, comptest.Spec{
		New:         func(env *comp.Env) comp.Component { return ForRoute(env, intent.Route{Page: intent.PageAlbums}) },
		Events:      []event.Event{albums(30, "n1"), albums(4, ""), event.ArtworkModeChanged{Mode: uint8(image.ModeOff)}, event.ArtworkModeChanged{Mode: uint8(image.ModeBlocks)}},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActLeft, keymap.ActRight, keymap.ActFirst, keymap.ActLast, keymap.ActRowEnd, keymap.ActRowStart),
		Hostile:     hostile,
	})
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return ForRoute(env, intent.Route{Page: intent.PageNew}) },
		Events: []event.Event{event.BrowseLoaded{Page: music.BrowseNew, Data: music.Page{Shelves: []music.Shelf{
			{Title: "New Releases", Items: items(9)}, {Title: "Hot Tracks", Items: items(2)},
		}}}},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActParagraphNext, keymap.ActParagraphPrev, keymap.ActRight),
	})
}

func TestGridMetricsFollowTheUISpec(t *testing.T) {
	cases := []struct{ w, h, artH, tileW, cols int }{{65, 36, 7, 14, 4}, {59, 20, 6, 18, 3}, {96, 35, 7, 14, 6}, {122, 55, 7, 15, 7}, {30, 10, 3, 13, 2}}
	for _, c := range cases {
		a, tw, cols := Metrics(c.w, c.h)
		if a != c.artH || tw != c.tileW || cols != c.cols {
			t.Errorf("Metrics(%d, %d) = %d %d %d, want %d %d %d", c.w, c.h, a, tw, cols, c.artH, c.tileW, c.cols)
		}
	}
}

func TestGridWrapsRowsMovesByColumnsAndLoadsMore(t *testing.T) {
	env := comptest.Env()
	m := ForRoute(env, intent.Route{Page: intent.PageAlbums})
	box := comp.Box{W: 96, H: 35, Focused: true}
	m.Resize(env, box)
	m.Handle(env, albums(60, "next"))
	_, _, cols := Metrics(box.W, box.H)
	m.Act(env, keymap.Invocation{Action: keymap.ActDown})
	if _, i := m.Cursor(); i != cols {
		t.Fatalf("j moved to %d, want %d", i, cols)
	}
	m.Act(env, keymap.Invocation{Action: keymap.ActRight, Count: 99})
	if _, i := m.Cursor(); i != 2*cols-1 {
		t.Fatalf("99l stops at the row end, got %d", i)
	}
	if out := m.Act(env, keymap.Invocation{Action: keymap.ActDown}); out.Intent != nil {
		if _, ok := out.Intent.(intent.LoadMore); ok {
			t.Fatal("LoadMore must wait for the last two rows")
		}
	}
	out := m.Act(env, keymap.Invocation{Action: keymap.ActLast})
	if lm, ok := out.Intent.(intent.LoadMore); !ok || lm.Token != "next" {
		t.Fatalf("reaching the last rows = %#v, want LoadMore", out.Intent)
	}
	if o := m.Act(env, keymap.Invocation{Action: keymap.ActOpen}); o.Intent.(intent.Open).Route.Page != intent.PageAlbum {
		t.Fatal("<CR> on a tile must open the album")
	}
}

func TestGridFallsBackToAListWhenShortOrArtworkOff(t *testing.T) {
	env := comptest.Env()
	m := ForRoute(env, intent.Route{Page: intent.PageAlbums})
	box := comp.Box{W: 60, H: 12}
	m.Resize(env, box)
	m.Handle(env, albums(5, ""))
	got := panetest.Plain(m.View(env, box))
	if !strings.Contains(got, "◆  Album 0 · Artist") {
		t.Fatalf("a 12-row body must show one-row items:\n%s", got)
	}
}
