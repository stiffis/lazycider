package tracklist

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane/panetest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

var playlistRef = music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p.1"}

func tracks(n int) []music.Track {
	out := make([]music.Track, n)
	for i := range out {
		out[i] = music.Track{
			Ref:      music.ItemRef{Kind: music.KindSong, ID: "s" + strconv.Itoa(i)},
			Title:    "Song " + strconv.Itoa(i+1),
			Artist:   "Artist " + strconv.Itoa(i%3),
			Album:    "Album " + strconv.Itoa(i%5),
			Duration: time.Duration(180+i) * time.Second,
			Playable: i%17 != 16,
		}
	}
	return out
}

func loaded(n int) event.ContainerLoaded {
	return event.ContainerLoaded{Ref: playlistRef, Title: "Favoritos ★", Page: music.TrackPage{Tracks: tracks(n), Total: n}}
}

func newPlaylist(env *comp.Env) *Model {
	return ForRoute(env, intent.Route{Page: intent.PagePlaylist, Ref: playlistRef})
}

func act(env *comp.Env, m *Model, a keymap.Action, n int) comp.Outcome {
	return m.Act(env, keymap.Invocation{Action: a, Count: n})
}

func TestRestoreSelectionLoadsThePageContainingTheSavedRow(t *testing.T) {
	env := comptest.Env()
	m := newPlaylist(env)
	m.RestoreSelection("Favorites", 5)
	first := loaded(4)
	first.Page.Next = "page2"
	want, ok := m.Handle(env, first).Intent.(intent.LoadMore)
	if !ok || want.Token != "page2" {
		t.Fatalf("missing next page, got %v", want)
	}
	m.Handle(env, event.ContainerLoaded{Ref: playlistRef, Append: true, Page: music.TrackPage{Tracks: tracks(4)}})
	if index, hero := m.Cursor(); index != 5 || hero {
		t.Fatalf("restored index %d, hero %v", index, hero)
	}
}

func TestTracklistConformsToTheComponentKit(t *testing.T) {
	hostile := func(s string) []event.Event {
		tr := tracks(3)
		tr[1].Title, tr[1].Artist, tr[1].Album, tr[1].Genre = s, s, s, s
		return []event.Event{event.ContainerLoaded{Ref: playlistRef, Title: s, Page: music.TrackPage{Tracks: tr}}}
	}
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return newPlaylist(env) },
		Events: []event.Event{
			loaded(40),
			event.ContainerLoaded{Ref: playlistRef, Page: music.TrackPage{Tracks: tracks(5)}, Append: true},
			event.PlaybackChanged{Changed: music.FieldTrack | music.FieldState, Status: music.Status{HasTrack: true, Track: tracks(4)[3], State: music.StatePlaying}},
			event.PlaybackChanged{Changed: music.FieldState, Status: music.Status{HasTrack: true, Track: tracks(4)[3], State: music.StatePaused}},
			event.ContainerLoaded{Ref: playlistRef, Err: errors.New("boom")},
		},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActFirst, keymap.ActLast, keymap.ActHalfDown, keymap.ActPageUp, keymap.ActScreenBottom, keymap.ActCenter, keymap.ActOpen, keymap.ActPlayNext, keymap.ActCurrent),
		Hostile:     hostile,
	})
}

func TestTracklistSongsAndAlbumPagesConform(t *testing.T) {
	album := music.ItemRef{Kind: music.KindAlbum, ID: "a.1"}
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component {
			return ForRoute(env, intent.Route{Page: intent.PageAlbum, Ref: album})
		},
		Events: []event.Event{
			event.DetailLoaded{Ref: album, Detail: music.Detail{Title: "教育", Subtitle: "東京事変 · Rock · 2004", Tracks: tracks(11)}},
		},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActFirst),
	})
	panetest.Run(t, comptest.Spec{
		New:         func(env *comp.Env) comp.Component { return New(env) },
		Events:      []event.Event{event.SongsLoaded{Page: music.TrackPage{Tracks: tracks(120), Next: "n2"}}},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActLast, keymap.ActUp),
	})
}

func TestInvariantK7_UpFromRowZeroSelectsPlayAndLPlaysTheContainer(t *testing.T) {
	env := comptest.Env()
	m := newPlaylist(env)
	m.Resize(env, comp.Box{W: 100, H: 30})
	m.Handle(env, loaded(10))
	act(env, m, keymap.ActDown, 1)
	if _, hero := m.Cursor(); hero {
		t.Fatal("j from PLAY did not leave the hero")
	}
	act(env, m, keymap.ActUp, 1)
	if c, hero := m.Cursor(); !hero || c != 0 {
		t.Fatalf("k at row 0 gave cursor %d hero %v", c, hero)
	}
	if m.Context() != keymap.CtxHero {
		t.Fatal("hero context not reported")
	}
	out := act(env, m, keymap.ActRight, 0)
	p, ok := out.Intent.(intent.Play)
	if !ok || p.Req.Container != playlistRef || !p.Req.Item.IsZero() {
		t.Fatalf("l on PLAY = %#v", out.Intent)
	}
}

func TestInvariantK8_GGSelectsTheHeroAndGClearsIt(t *testing.T) {
	env := comptest.Env()
	m := newPlaylist(env)
	m.Resize(env, comp.Box{W: 100, H: 30})
	m.Handle(env, loaded(10))
	act(env, m, keymap.ActLast, 0)
	if c, hero := m.Cursor(); hero || c != 9 {
		t.Fatalf("G gave %d %v", c, hero)
	}
	act(env, m, keymap.ActFirst, 0)
	if _, hero := m.Cursor(); !hero {
		t.Fatal("gg did not select PLAY")
	}
	act(env, m, keymap.ActFirst, 4)
	if c, hero := m.Cursor(); hero || c != 3 {
		t.Fatalf("4gg gave %d %v", c, hero)
	}
}

func TestInvariantK9_ResizeThatHidesTheHeroMovesTheCursorToRowZero(t *testing.T) {
	env := comptest.Env()
	m := newPlaylist(env)
	m.Resize(env, comp.Box{W: 100, H: 30})
	m.Handle(env, loaded(10))
	if _, hero := m.Cursor(); !hero {
		t.Fatal("a container page must open on PLAY")
	}
	rev := m.Rev()
	m.Resize(env, comp.Box{W: 100, H: 10})
	if c, hero := m.Cursor(); hero || c != 0 {
		t.Fatalf("after shrinking: %d %v", c, hero)
	}
	if m.Rev() == rev {
		t.Fatal("resize changed state without a rev bump")
	}
	songs := New(env)
	songs.Resize(env, comp.Box{W: 100, H: 30})
	songs.Handle(env, event.SongsLoaded{Page: music.TrackPage{Tracks: tracks(3)}})
	if _, hero := songs.Cursor(); hero || strings.Contains(panetest.Plain(songs.View(env, comp.Box{W: 100, H: 30})), "Play )") {
		t.Fatal("the songs page must never show a hero")
	}
}

func TestInvariantR7_HeroSizeFollowsTheContentBodyHeight(t *testing.T) {
	for _, c := range []struct {
		h    int
		size uint8
		rows int
	}{{40, 2, 10}, {24, 2, 7}, {23, 1, 2}, {12, 1, 2}, {11, 0, 0}} {
		size, rows, _ := HeroFor(true, c.h)
		if size != c.size || rows != c.rows {
			t.Errorf("h=%d: size %d rows %d, want %d %d", c.h, size, rows, c.size, c.rows)
		}
	}
	if size, _, _ := HeroFor(false, 40); size != 0 {
		t.Error("non-container pages have no hero")
	}
}

func TestTracklistLoadsMoreNearTheEndOnce(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 80, H: 20})
	m.Handle(env, event.SongsLoaded{Page: music.TrackPage{Tracks: tracks(30), Next: "p2"}})
	out := act(env, m, keymap.ActLast, 0)
	lm, ok := out.Intent.(intent.LoadMore)
	if !ok || lm.Token != "p2" {
		t.Fatalf("G near the end = %#v", out.Intent)
	}
	if out := act(env, m, keymap.ActUp, 1); out.Intent != nil {
		t.Fatalf("second request while the first is pending: %#v", out.Intent)
	}
	m.Handle(env, event.SongsLoaded{Page: music.TrackPage{Tracks: tracks(5)}, Append: true})
	if c, _ := m.Cursor(); c != 28 || len(m.tracks) != 35 {
		t.Fatalf("append moved the cursor to %d (len %d)", c, len(m.tracks))
	}
}

func TestTracklistEnqueueTakesACount(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 80, H: 20})
	m.Handle(env, event.SongsLoaded{Page: music.TrackPage{Tracks: tracks(10)}})
	out := act(env, m, keymap.ActPlayLater, 3)
	e, ok := out.Intent.(intent.Enqueue)
	if !ok || e.Next || len(e.Refs) != 3 || e.Refs[0].ID != "s0" {
		t.Fatalf("3A = %#v", out.Intent)
	}
}

func TestTracklistColumnsFillTheRowExactly(t *testing.T) {
	for w := 10; w <= 220; w++ {
		for _, spec := range []ColumnSpec{{Artist: true, Album: true}, {Artist: true}, {Album: true}, {}, {Artist: true, Album: true, Genre: true}} {
			spec.Width, spec.Rows, spec.Time = w, 64, 4
			c := Layout(spec)
			sum := 1 + c.NW + 2 + c.TI + c.GA + c.AR + c.GB + c.AL + c.GG + c.GE + 2 + c.TW + 1
			if w >= 40 && sum != w {
				t.Fatalf("w=%d %+v: columns sum to %d", w, spec, sum)
			}
			if c.TI > 64 && c.AR > 0 && c.AL > 0 {
				t.Fatalf("w=%d: title wider than its cap", w)
			}
		}
	}
}

func TestTracklistRowCacheHoldsAboutThreeScreens(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	box := comp.Box{W: 120, H: 30, Focused: true}
	m.Resize(env, box)
	m.Handle(env, event.SongsLoaded{Page: music.TrackPage{Tracks: tracks(2000)}})
	for i := 0; i < 200; i++ {
		act(env, m, keymap.ActPageDown, 0)
		m.View(env, box)
	}
	if n := len(m.cache.entries); n > 3*box.H {
		t.Fatalf("row cache has %d entries for %d rows", n, box.H)
	}
}

func BenchmarkTracklistKeyNavigation(b *testing.B) {
	env := comptest.Env()
	m := newPlaylist(env)
	box := comp.Box{W: 88, H: 36, Focused: true}
	m.Resize(env, box)
	m.Handle(env, loaded(64))
	m.View(env, box)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a := keymap.ActDown
		if i%40 >= 20 {
			a = keymap.ActUp
		}
		act(env, m, a, 1)
		m.View(env, box)
	}
}

func artistDetail(ref music.ItemRef) event.DetailLoaded {
	albums := []music.Item{{Ref: music.ItemRef{Kind: music.KindAlbum, ID: "al.1"}, Title: "教育", Subtitle: "2003"}, {Ref: music.ItemRef{Kind: music.KindAlbum, ID: "al.2"}, Title: "大人", Subtitle: "2005"}}
	return event.DetailLoaded{Ref: ref, Detail: music.Detail{Ref: ref, Title: "東京事変", Subtitle: "J-Pop", Tracks: tracks(5), Shelves: []music.Shelf{{ID: "albums", Title: "Albums", Items: albums}}}}
}

func TestTracklistArtistPageShowsTopSongsThenShelvesAndOpensAlbums(t *testing.T) {
	ref := music.ItemRef{Kind: music.KindArtist, ID: "ar.1"}
	env := comptest.Env()
	m := ForRoute(env, intent.Route{Page: intent.PageArtist, Ref: ref})
	box := comp.Box{W: 60, H: 24, Focused: true}
	m.Resize(env, box)
	m.Handle(env, artistDetail(ref))
	got := panetest.Plain(m.View(env, box))
	for _, want := range []string{"Top Songs", "Albums", "教育 · 2003", "Song 5"} {
		if !strings.Contains(got, want) {
			t.Fatalf("artist page lacks %q:\n%s", want, got)
		}
	}
	act(env, m, keymap.ActLast, 0)
	out := act(env, m, keymap.ActOpen, 0)
	open, ok := out.Intent.(intent.Open)
	if !ok || open.Route.Page != intent.PageAlbum || open.Route.Ref.ID != "al.2" {
		t.Fatalf("Enter on the last shelf item = %#v, want Open album al.2", out.Intent)
	}
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component {
			return ForRoute(env, intent.Route{Page: intent.PageArtist, Ref: ref})
		},
		Events:      []event.Event{artistDetail(ref)},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActLast, keymap.ActFirst, keymap.ActHalfDown, keymap.ActScrollDown),
	})
}
