package sidebar

import (
	"slices"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane/panetest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func playlists() []music.Playlist {
	return []music.Playlist{
		{Ref: music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginCatalog, ID: "pl.ed"}, Name: "Today's Hits", Editorial: true},
		{Ref: music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p.1"}, Name: "Favoritos ★"},
		{Ref: music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p.2"}, Name: "深夜の散歩"},
	}
}

func pins() []music.Item {
	return []music.Item{{Ref: music.ItemRef{Kind: music.KindAlbum, ID: "a.1"}, Title: "教育", Art: music.ArtworkRef{Key: "a.1"}}}
}

func plain(env *comp.Env, m *Model, box comp.Box) string {
	m.Resize(env, box)
	return panetest.Plain(m.View(env, box))
}

func TestSidebarConformsToTheComponentKit(t *testing.T) {
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return New(env) },
		Events: []event.Event{
			event.PlaylistsLoaded{Playlists: playlists()},
			event.PinsChanged{Pins: pins()},
			event.PinsChanged{},
			event.RouteChanged{Route: intent.Route{Page: intent.PagePlaylist, Ref: playlists()[1].Ref}},
			event.ContextChanged{Ctx: event.PlaylistContext{Ref: playlists()[1].Ref}},
			event.CapsChanged{Caps: caps.Library | caps.Queue},
			event.CapsChanged{Caps: ^caps.Set(0)},
			event.LayoutOptionsChanged{Opts: event.LayoutPrefs{Sections: []string{"playlists", "pins"}}},
			event.LayoutOptionsChanged{},
		},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActFoldToggle, keymap.ActFoldCloseAll, keymap.ActFoldOpenAll, keymap.ActSectionNext, keymap.ActLeft, keymap.ActRight, keymap.ActLast, keymap.ActPageDown),
		Hostile: func(s string) []event.Event {
			pl := playlists()
			pl[1].Name = s
			p := pins()
			p[0].Title = s
			return []event.Event{event.PlaylistsLoaded{Playlists: pl}, event.PinsChanged{Pins: p}}
		},
	})
}

func TestSidebarShowsTheSectionsInCiderOrder(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, event.PlaylistsLoaded{Playlists: playlists()})
	view := plain(env, m, comp.Box{W: 26, H: 30})
	want := []string{"⌕ Search", "▾ Apple Music", "Home", "New", "Radio", "▾ Library", "Recently Added", "Songs", "Albums", "Artists", "▾ Pins", ":pin pins a page", "▸ Apple Music Playlis… 1", "▾ Playlists", "Favoritos ★", "深夜の散歩"}
	at := 0
	for _, w := range want {
		i := strings.Index(view[at:], w)
		if i < 0 {
			t.Fatalf("%q missing or out of order in\n%s", w, view)
		}
		at += i + len(w)
	}
}

func TestSidebarHidesSectionsWithoutTheirCapability(t *testing.T) {
	env := comptest.Env()
	env.Caps = caps.Library | caps.Play
	m := New(env)
	m.Handle(env, event.PlaylistsLoaded{Playlists: playlists()})
	view := plain(env, m, comp.Box{W: 26, H: 30})
	for _, gone := range []string{"Apple Music", "Recently Added", "Today's Hits"} {
		if strings.Contains(view, gone) {
			t.Errorf("%q shown without its capability", gone)
		}
	}
	if !strings.Contains(view, "Favoritos") || !strings.Contains(view, "Pins") {
		t.Fatalf("library playlists and pins must stay:\n%s", view)
	}
}

func TestInvariantK23_FirstPlaylistsPlaceTheCursorOnTheFirstPlaylistOnce(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 26, H: 30})
	m.Handle(env, event.PlaylistsLoaded{Playlists: playlists()})
	r, _ := m.cur()
	if r.kind != rowPlaylist || r.ref.ID != "p.1" {
		t.Fatalf("cursor on %+v, want the first library playlist", r)
	}
	m.Act(env, keymap.Invocation{Action: keymap.ActFirst})
	m.Handle(env, event.PlaylistsLoaded{Playlists: playlists()})
	if m.view.Cursor != 0 {
		t.Fatal("a later load moved a cursor the user had placed")
	}
}

func TestSidebarFoldsToggleAndPersist(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 26, H: 30})
	m.Handle(env, event.PlaylistsLoaded{Playlists: playlists()})
	m.Act(env, keymap.Invocation{Action: keymap.ActFoldClose})
	if !m.Closed(SecPlaylists) {
		t.Fatal("zc on a playlist did not close its section")
	}
	if r, _ := m.cur(); r.kind != rowHeader || r.sec != SecPlaylists {
		t.Fatalf("zc must move the cursor to the header, got %+v", r)
	}
	var ui persist.UI
	m.SaveUI(&ui)
	if !slices.Contains(ui.Folds, "sidebar/playlists=closed") || !slices.Contains(ui.Folds, "sidebar/amplaylists=closed") {
		t.Fatalf("folds = %v", ui.Folds)
	}
	n := New(env)
	n.LoadUI(persist.UI{Folds: []string{"sidebar/playlists=closed", "sidebar/amplaylists=open", "search/songs=closed"}})
	if !n.Closed(SecPlaylists) || n.Closed(SecAppleMusicPlaylists) {
		t.Fatal("LoadUI did not restore the folds")
	}
}

func TestSidebarOpensRoutesAndUnpins(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 26, H: 30})
	m.Handle(env, event.PinsChanged{Pins: pins()})
	m.Act(env, keymap.Invocation{Action: keymap.ActFirst})
	m.Act(env, keymap.Invocation{Action: keymap.ActDown})
	out := m.Act(env, keymap.Invocation{Action: keymap.ActOpen})
	if o, ok := out.Intent.(intent.Open); !ok || o.Route.Page != intent.PageHome {
		t.Fatalf("<CR> on Home = %#v", out.Intent)
	}
	for i, r := range m.rows {
		if r.kind == rowPin {
			m.view.GoTo(i)
		}
	}
	out = m.Act(env, keymap.Invocation{Action: keymap.ActRight})
	if o, ok := out.Intent.(intent.Open); !ok || o.Route.Page != intent.PageAlbum || o.Route.Ref.ID != "a.1" {
		t.Fatalf("l on an album pin = %#v", out.Intent)
	}
	out = m.Act(env, keymap.Invocation{Action: keymap.ActRemove})
	if p, ok := out.Intent.(intent.Pin); !ok || p.On || p.Ref.ID != "a.1" {
		t.Fatalf("dd on a pin = %#v", out.Intent)
	}
}

func TestSidebarPinsRequestThumbnailsAndFallBackToAGlyph(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 26, H: 30})
	eff := m.Handle(env, event.PinsChanged{Pins: pins()})
	w, ok := eff.Intent.(intent.WantArt)
	if !ok || len(w.Reqs) != 1 || w.Reqs[0].Ref.Key != "a.1" {
		t.Fatalf("pins changed = %#v", eff.Intent)
	}
	if v := plain(env, m, comp.Box{W: 26, H: 30}); !strings.Contains(v, "◆  教育") {
		t.Log(v)
		t.Fatal("artwork=off pins must draw the ◆ glyph")
	}
	if len(m.Slots()) != 1 {
		t.Fatal("one slot per visible pin")
	}
}
