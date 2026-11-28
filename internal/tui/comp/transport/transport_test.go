package transport

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/ui/text"
)

func playing(vol int) event.PlaybackChanged {
	return event.PlaybackChanged{Changed: music.FieldsAll, Status: music.Status{
		State: music.StatePlaying, Volume: vol, Shuffle: true, Repeat: music.RepeatOne,
		Known: music.FieldsAll, ObservedAt: time.Unix(1_700_000_000, 0),
	}}
}

func events() []event.Event {
	return []event.Event{
		playing(65),
		playing(0),
		event.PlaybackChanged{Status: music.Status{State: music.StatePaused, Known: music.FieldState}},
		event.ConnectionChanged{Health: event.Health{Connected: false, Failures: 2}},
		event.ConnectionChanged{Health: event.Health{Connected: true, EverConnected: true}},
		event.CapsChanged{Caps: caps.Play | caps.Volume},
		event.CapsChanged{Caps: ^caps.Set(0)},
		event.LyricsProvidersChanged{Order: []string{"lrclib"}, Enabled: []bool{false}},
		event.LyricsProvidersChanged{Order: []string{"lrclib"}, Enabled: []bool{true}},
	}
}

func TestTransportComptest(t *testing.T) {
	comptest.Run(t, comptest.Spec{
		New:    func(env *comp.Env) comp.Component { return New(env) },
		Boxes:  []comp.Box{{W: 1, H: 1}, {W: 20, H: 1}, {W: 60, H: 1}, {W: 71, H: 1}, {W: 72, H: 1}, {W: 80, H: 1}, {W: 120, H: 1}, {W: 200, H: 2}},
		Events: events(),
		Steps:  300,
		Seed:   3,
	})
}

func view(t *testing.T, m *Model, env *comp.Env, w int) string {
	t.Helper()
	box := comp.Box{W: w, H: 1}
	if err := comptest.Check(env, m, box); err != nil {
		t.Fatal(err)
	}
	return ansi.Strip(m.View(env, box)[0])
}

func TestTransportFullWidthMatchesTheMockup(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, playing(65))
	m.SetRight(intent.RightLyrics)
	got := view(t, m, env, 120)
	left := " ⇄   ◀◀   ▐ ❚❚ ▌   ▶▶   ↻1"
	right := "vol ━━━━━━━━━━────── 65   ▐ Lyrics ▌   Up Next   "
	if !strings.HasPrefix(got, left) || !strings.HasSuffix(got, right) {
		t.Fatalf("transport row:\n%q\nwant prefix %q and suffix %q", got, left, right)
	}
}

func TestTransportSliderWidthsByColumns(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, playing(50))
	for _, tc := range []struct{ w, cells int }{{200, 16}, {120, 16}, {100, 10}, {80, 10}, {72, 6}} {
		got := view(t, m, env, tc.w)
		n := strings.Count(got, "━") + strings.Count(got, "─")
		if n != tc.cells {
			t.Errorf("width %d: slider has %d cells, want %d: %q", tc.w, n, tc.cells, got)
		}
	}
}

func TestTransportShortLabelsBelow72(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, playing(50))
	if got := view(t, m, env, 71); !strings.Contains(got, "Lyr") || strings.Contains(got, "Lyrics") || !strings.Contains(got, "Next") || strings.Contains(got, "Up Next") {
		t.Fatalf("narrow labels: %q", got)
	}
	env.Text = i18n.Load("es")
	env.Rev++
	if got := view(t, m, env, 71); !strings.Contains(got, "Cola") {
		t.Fatalf("spanish short label: %q", got)
	}
}

func TestTransportHidesUnsupportedControls(t *testing.T) {
	env := comptest.Env()
	env.Caps = caps.Play
	m := New(env)
	m.Handle(env, playing(50))
	got := view(t, m, env, 120)
	if strings.Contains(got, "⇄") || strings.Contains(got, "↻") || strings.Contains(got, "vol") {
		t.Fatalf("unsupported controls drawn: %q", got)
	}
	if !strings.Contains(got, "Up Next") {
		t.Fatalf("Up Next must stay selectable without the queue capability: %q", got)
	}
}

func TestTransportDisconnectedAndUnknownStates(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	got := view(t, m, env, 120)
	if !strings.Contains(got, "( ▶  )") || !strings.Contains(got, "··········") || !strings.Contains(got, "?") {
		t.Fatalf("disconnected row: %q", got)
	}
	m.Handle(env, playing(0))
	if got := view(t, m, env, 120); !strings.Contains(got, "muted") {
		t.Fatalf("muted row: %q", got)
	}
}

func TestTransportRevBumpsOnlyOnChange(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, playing(40))
	rev := m.Rev()
	m.Handle(env, playing(40))
	m.SetRight(intent.RightClosed)
	if m.Rev() != rev {
		t.Fatal("an unchanged status bumped the rev")
	}
	m.Handle(env, playing(41))
	if m.Rev() == rev {
		t.Fatal("a volume change did not bump the rev")
	}
}

func TestTransportNeverOverflows(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, playing(100))
	m.SetRight(intent.RightUpNext)
	for w := 1; w <= 220; w++ {
		line := m.View(env, comp.Box{W: w, H: 1})[0]
		if text.Width(line) != w {
			t.Fatalf("width %d: row is %d cells", w, text.Width(line))
		}
	}
}
