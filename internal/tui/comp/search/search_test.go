package search

import (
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

func results() music.SearchResults {
	var r music.SearchResults
	for i := 0; i < 5; i++ {
		r.Songs = append(r.Songs, music.Track{Ref: music.ItemRef{Kind: music.KindSong, Origin: music.Origin(i % 2), ID: "s" + strconv.Itoa(i)}, Title: "Tokyo " + strconv.Itoa(i), Artist: "Artist", Duration: 200 * time.Second, Playable: true})
	}
	r.Artists = []music.Item{{Ref: music.ItemRef{Kind: music.KindArtist, ID: "ar"}, Title: "東京事変", Subtitle: "J-Pop"}}
	r.Albums = []music.Item{{Ref: music.ItemRef{Kind: music.KindAlbum, ID: "al"}, Title: "教育", Subtitle: "東京事変 · 2003"}, {Ref: music.ItemRef{Kind: music.KindAlbum, ID: "al2"}, Title: "Tokyo Love Hotel EP"}}
	r.Playlists = []music.Item{{Ref: music.ItemRef{Kind: music.KindPlaylist, ID: "pl"}, Title: "Tokyo Essentials", Subtitle: "Apple Music J-Pop"}}
	return r
}

func loaded(env *comp.Env, box comp.Box) *Model {
	m := ForRoute(env, intent.Route{Page: intent.PageSearch, Query: "tokyo"})
	m.Resize(env, box)
	m.Handle(env, event.SearchLoaded{Query: "tokyo", Results: results()})
	return m
}

func act(env *comp.Env, m *Model, a keymap.Action, n int) comp.Outcome {
	return m.Act(env, keymap.Invocation{Action: a, Count: n})
}

func TestSearchConformsToTheComponentKit(t *testing.T) {
	hostile := func(s string) []event.Event {
		r := results()
		r.Songs[0].Title, r.Songs[0].Artist, r.Albums[0].Title, r.Albums[0].Subtitle = s, s, s, s
		return []event.Event{event.SearchLoaded{Query: "tokyo", Results: r}, event.PreviewLoaded{Ref: r.Albums[0].Ref, Detail: music.Detail{Title: s, Subtitle: s, Tracks: []music.Track{{Title: s}}}}}
	}
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component {
			return ForRoute(env, intent.Route{Page: intent.PageSearch, Query: "tokyo"})
		},
		Events: []event.Event{
			event.SearchLoaded{Query: "tokyo", Results: results()},
			event.PreviewLoaded{Ref: music.ItemRef{Kind: music.KindAlbum, ID: "al"}, Detail: music.Detail{Title: "教育", Tracks: []music.Track{{Title: "林檎の唄", Duration: time.Minute}}}},
			event.SearchStarted{Query: "tokyo"},
		},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActLast, keymap.ActFirst, keymap.ActFoldToggle, keymap.ActFoldCloseAll, keymap.ActFoldOpenAll, keymap.ActSectionNext, keymap.ActSectionPrev, keymap.ActOpen, keymap.ActLeft, keymap.ActHalfDown),
		Hostile:     hostile,
	})
}

func TestInvariantK12_FoldsToggleAndEnterOnAHeaderKeepsTheCursor(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 80, H: 30, Focused: true}
	m := loaded(env, box)
	act(env, m, keymap.ActSectionNext, 1)
	at := m.Cursor()
	if !m.rows[at].header || m.rows[at].sec != SecArtists {
		t.Fatalf("]] landed on %+v, want the Artists header", m.rows[at])
	}
	act(env, m, keymap.ActOpen, 0)
	if !m.Folded(SecArtists) || m.Cursor() != at {
		t.Fatalf("<CR> on a header: folded=%v cursor=%d, want folded and cursor %d", m.Folded(SecArtists), m.Cursor(), at)
	}
	act(env, m, keymap.ActFoldToggle, 0)
	if m.Folded(SecArtists) || m.Cursor() != at {
		t.Fatal("za did not reopen the section in place")
	}
	act(env, m, keymap.ActDown, 1)
	act(env, m, keymap.ActFoldClose, 0)
	if !m.Folded(SecArtists) || m.Cursor() != at {
		t.Fatalf("zc from a child must close and move to the header, cursor=%d", m.Cursor())
	}
}

func TestSearchPreviewsAlbumsOnceAndSongsLocally(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 80, H: 30, Focused: true}
	m := loaded(env, box)
	if out := act(env, m, keymap.ActDown, 1); out.Intent != nil {
		t.Fatalf("a song must preview locally, got %#v", out.Intent)
	}
	act(env, m, keymap.ActSectionNext, 2)
	out := act(env, m, keymap.ActDown, 1)
	p, ok := out.Intent.(intent.Preview)
	if !ok || p.Ref.ID != "al" {
		t.Fatalf("resting on an album = %#v, want Preview al", out.Intent)
	}
	m.Handle(env, event.PreviewLoaded{Ref: p.Ref, Detail: music.Detail{Title: "教育", Tracks: []music.Track{{Title: "林檎の唄", Duration: time.Minute}}}})
	if got := panetest.Plain(m.View(env, box)); !strings.Contains(got, "林檎の唄") || !strings.Contains(got, "── 教育 · Album") {
		t.Fatalf("detail pane lacks the preview:\n%s", got)
	}
	act(env, m, keymap.ActDown, 1)
	if out := act(env, m, keymap.ActUp, 1); out.Intent != nil {
		t.Fatalf("a cached preview must not ask again, got %#v", out.Intent)
	}
	open := act(env, m, keymap.ActOpen, 0)
	if o, ok := open.Intent.(intent.Open); !ok || o.Route.Page != intent.PageAlbum {
		t.Fatalf("<CR> on an album = %#v, want Open album", open.Intent)
	}
}

func TestSearchDropsTheDetailPaneBelowSixteenRows(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 60, H: 15, Focused: true}
	m := loaded(env, box)
	if got := panetest.Plain(m.View(env, box)); strings.Contains(got, "──") {
		t.Fatalf("a 15-row body must not split:\n%s", got)
	}
	act(env, m, keymap.ActLast, 0)
	if out := act(env, m, keymap.ActUp, 1); out.Intent != nil {
		t.Fatalf("no detail pane means no preview request, got %#v", out.Intent)
	}
}

func TestSearchShowsNoResultsWithTheListSearchHint(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 60, H: 20}
	m := ForRoute(env, intent.Route{Page: intent.PageSearch, Query: "zzz"})
	m.Handle(env, event.SearchLoaded{Query: "zzz"})
	if got := panetest.Plain(m.View(env, box)); !strings.Contains(got, "No results for “zzz”") {
		t.Fatalf("missing the empty state:\n%s", got)
	}
}
