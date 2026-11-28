package home

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane/panetest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func items(prefix string, n int) []music.Item {
	out := make([]music.Item, n)
	for i := range out {
		out[i] = music.Item{Ref: music.ItemRef{Kind: music.KindPlaylist, ID: prefix + strconv.Itoa(i)}, Title: prefix + " " + strconv.Itoa(i), Subtitle: "Playlist"}
	}
	return out
}

func TestHomeConformsToTheComponentKit(t *testing.T) {
	hostile := func(s string) []event.Event {
		p := items("pin", 2)
		p[0].Title = s
		return []event.Event{event.PinsChanged{Pins: p}, event.RecentlyPlayedLoaded{Items: []music.Item{{Title: s, Subtitle: s}}}}
	}
	panetest.Run(t, comptest.Spec{
		New:         func(env *comp.Env) comp.Component { return New(env) },
		Events:      []event.Event{event.PinsChanged{Pins: items("pin", 8)}, event.RecentlyPlayedLoaded{Items: items("rec", 12)}, event.CapsChanged{Caps: caps.Catalog}, event.CapsChanged{Caps: ^caps.Set(0)}},
		Invocations: []keymap.Invocation{{Action: keymap.ActDown}, {Action: keymap.ActUp}, {Action: keymap.ActRight, Count: 3}, {Action: keymap.ActLeft}, {Action: keymap.ActParagraphNext}, {Action: keymap.ActParagraphPrev}, {Action: keymap.ActLast}},
		Hostile:     hostile,
	})
}

func TestHomeShelvesScrollHorizontallyAndShowTheRange(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	box := comp.Box{W: 65, H: 35, Focused: true}
	m.Resize(env, box)
	m.Handle(env, event.PinsChanged{Pins: items("pin", 8)})
	m.Handle(env, event.RecentlyPlayedLoaded{Items: items("rec", 12)})
	got := panetest.Plain(m.View(env, box))
	if !strings.Contains(got, "Pinned Items") || !strings.Contains(got, "1–4 of 8 ›") || !strings.Contains(got, "Recently Played") {
		t.Fatalf("home header row:\n%s", got)
	}
	m.Act(env, keymap.Invocation{Action: keymap.ActRight, Count: 4})
	if got := panetest.Plain(m.View(env, box)); !strings.Contains(got, "2–5 of 8 ›") {
		t.Fatalf("4l must scroll the shelf:\n%s", got)
	}
	m.Act(env, keymap.Invocation{Action: keymap.ActParagraphNext})
	if s, i := m.Cursor(); s != 1 || i != 0 {
		t.Fatalf("} moved to shelf %d item %d, want the first Recently Played tile", s, i)
	}
}

func TestHomeShowsThePinHintWithoutPinsAndHidesRecentWithoutTheCapability(t *testing.T) {
	env := comptest.Env()
	env.Caps &^= caps.RecentlyPlayed
	m := New(env)
	box := comp.Box{W: 60, H: 20}
	got := panetest.Plain(m.View(env, box))
	if !strings.Contains(got, ":pin pins a page") || strings.Contains(got, "Recently Played") {
		t.Fatalf("home without pins or recently played:\n%s", got)
	}
}
