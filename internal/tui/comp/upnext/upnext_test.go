package upnext

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane/panetest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func track(i int) music.Track {
	return music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "q" + strconv.Itoa(i)}, Title: "Title " + strconv.Itoa(i), Artist: "Artist " + strconv.Itoa(i), Duration: 219 * time.Second, Playable: true}
}

func queue(n, current int) event.QueueChanged {
	items := make([]music.Track, n)
	for i := range items {
		items[i] = track(i)
	}
	q := music.Queue{Items: items, Current: current}.ResolveCurrent("")
	return event.QueueChanged{Queue: q, Rev: uint64(current + 1)}
}

func act(env *comp.Env, m *Model, a keymap.Action, n int) comp.Outcome {
	return m.Act(env, keymap.Invocation{Action: a, Count: n})
}

func TestUpNextConformsToTheComponentKit(t *testing.T) {
	hostile := func(s string) []event.Event {
		q := queue(4, 0)
		q.Queue.Items[2].Title, q.Queue.Items[2].Artist = s, s
		q.Queue.Hash++
		return []event.Event{q}
	}
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return New(env) },
		Events: []event.Event{
			queue(30, 0), queue(30, 3), queue(1, 0),
			event.PlaybackChanged{Changed: music.FieldAutoplay, Status: music.Status{Autoplay: true}},
			event.PlaybackChanged{Changed: music.FieldTrack, Status: music.Status{HasTrack: true, Track: track(5)}},
			event.ConnectionChanged{Health: event.Health{Connected: false, EverConnected: true}},
			event.ConnectionChanged{Health: event.Health{Connected: true, EverConnected: true}},
			event.CapsChanged{Caps: caps.Queue},
		},
		Invocations: panetest.Invocations(keymap.ActDown, keymap.ActUp, keymap.ActLast, keymap.ActFirst, keymap.ActTabNext, keymap.ActHalfDown, keymap.ActRemove, keymap.ActScrollDown),
		Hostile:     hostile,
	})
}

func TestInvariantS15_UpNextKeepsTheCursorByItemIDAndTheTopAcrossPolls(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 40, H: 14, Focused: true}
	m := New(env)
	m.Resize(env, box)
	m.Handle(env, queue(40, 0))
	act(env, m, keymap.ActDown, 8)
	_, id := m.Cursor()
	screen := m.views[TabQueue].Cursor - m.Top()
	m.Handle(env, queue(40, 2))
	cur, id2 := m.Cursor()
	if id2 != id || cur != 6 {
		t.Fatalf("after the queue advanced by 2 the cursor is %d (%s), want 6 (%s)", cur, id2, id)
	}
	if got := cur - m.Top(); got != screen {
		t.Fatalf("the cursor moved on screen from row %d to %d", screen, got)
	}
}

func TestInvariantR5_TwoRowsPerItemOnlyWhenWideAndTallEnough(t *testing.T) {
	cases := []struct{ w, h, want int }{{26, 13, 2}, {25, 13, 1}, {26, 12, 1}, {46, 55, 2}}
	for _, c := range cases {
		if got := RowsPerItem(c.w, c.h); got != c.want {
			t.Errorf("RowsPerItem(%d, %d) = %d, want %d", c.w, c.h, got, c.want)
		}
		env := comptest.Env()
		m := New(env)
		box := comp.Box{W: c.w, H: c.h}
		m.Resize(env, box)
		m.Handle(env, queue(60, 0))
		lines := m.View(env, box)
		titles := strings.Count(panetest.Plain(lines), "Title ")
		if want := (c.h - 1) / c.want; titles != want || m.views[TabQueue].Height != want {
			t.Errorf("%dx%d: %d titles drawn, view height %d, want %d for both", c.w, c.h, titles, m.views[TabQueue].Height, want)
		}
	}
}

func TestUpNextHeaderShowsTabsAutoplayAndClear(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 30, H: 20}
	m := New(env)
	m.Handle(env, queue(12, 0))
	m.Handle(env, event.PlaybackChanged{Changed: music.FieldAutoplay, Status: music.Status{Autoplay: true}})
	head := panetest.Visible(m.View(env, box)[0])
	if !strings.Contains(head, "«Queue 11»") || !strings.Contains(head, "History") || !strings.Contains(head, "∞") || !strings.Contains(head, "Clear") {
		t.Fatalf("header = %q", head)
	}
	env.Caps &^= caps.Autoplay | caps.QueueEdit
	m.Handle(env, event.CapsChanged{Caps: env.Caps})
	if head := panetest.Visible(m.View(env, box)[0]); strings.Contains(head, "∞") || strings.Contains(head, "Clear") {
		t.Fatalf("∞ and Clear must hide without their capabilities: %q", head)
	}
}

func TestUpNextEmptyQueueShowsTheAutoplayHint(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 26, H: 20}
	m := New(env)
	m.Handle(env, queue(1, 0))
	m.Handle(env, event.PlaybackChanged{Changed: music.FieldAutoplay, Status: music.Status{Autoplay: true}})
	got := panetest.Plain(m.View(env, box))
	for _, want := range []string{"Nothing queued", "∞ Autoplay continues", "with similar songs"} {
		if !strings.Contains(got, want) {
			t.Fatalf("empty queue lacks %q:\n%s", want, got)
		}
	}
}

func TestUpNextRemoveTakesACountAndNeedsQueueEdit(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Resize(env, comp.Box{W: 40, H: 20})
	m.Handle(env, queue(10, 2))
	act(env, m, keymap.ActDown, 1)
	out := act(env, m, keymap.ActRemove, 3)
	e, ok := out.Intent.(intent.QueueEdit)
	if !ok || e.Op != intent.OpQueueRemove || e.From != 4 || e.N != 3 {
		t.Fatalf("3dd = %#v, want remove from 4 n 3", out.Intent)
	}
	m.Handle(env, event.CapsChanged{Caps: caps.Queue})
	if out := act(env, m, keymap.ActRemove, 1); out.Intent != nil {
		t.Fatalf("remove without QueueEdit = %#v", out.Intent)
	}
}

func TestUpNextHistoryRingKeepsTheNewestHundred(t *testing.T) {
	env := comptest.Env()
	env.Caps &^= caps.QueueHistory
	fake := env.Clock.(*clock.Fake)
	m := New(env)
	m.Resize(env, comp.Box{W: 40, H: 30})
	for i := 0; i < 130; i++ {
		m.Handle(env, event.TrackChanged{To: track(i).Ref, Track: track(i)})
		fake.Advance(time.Minute)
	}
	act(env, m, keymap.ActTabNext, 0)
	if m.Context() != keymap.CtxHistory {
		t.Fatal("gt did not switch to the history tab")
	}
	items := m.items(TabHistory)
	if len(items) != HistoryCap || items[0].Ref.ID != "q128" || items[HistoryCap-1].Ref.ID != "q29" {
		t.Fatalf("ring holds %d items, newest %s, oldest %s", len(items), items[0].Ref.ID, items[len(items)-1].Ref.ID)
	}
	if got := panetest.Plain(m.View(env, comp.Box{W: 40, H: 30})); !strings.Contains(got, "1m ago") {
		t.Fatalf("history lacks relative times:\n%s", got)
	}
}
