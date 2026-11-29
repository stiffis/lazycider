package bottombar

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/caps"
	fakeclock "github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
)

var epoch = time.Unix(1_700_000_000, 0)

func song(state music.State, pos time.Duration) event.PlaybackChanged {
	return event.PlaybackChanged{Changed: music.FieldsAll, Status: music.Status{
		HasTrack: true,
		Track:    music.Track{Title: "Un año de amor", Artist: "Seiko Matsuda", Album: "Magical", Duration: 263 * time.Second},
		State:    state, Position: pos, Duration: 263 * time.Second, ObservedAt: epoch,
		Quality: music.Quality{Label: "256"}, Known: music.FieldsAll,
	}}
}

func TestBottombarComptest(t *testing.T) {
	comptest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return New(env) },
		Events: []event.Event{
			song(music.StatePlaying, 42*time.Second),
			song(music.StatePaused, 0),
			event.PlaybackChanged{Changed: music.FieldTrack, Status: music.Status{Known: music.FieldTrack}},
			event.CapsChanged{Caps: caps.Play},
			event.CapsChanged{Caps: ^caps.Set(0)},
		},
		Hostile: func(s string) []event.Event {
			e := song(music.StatePlaying, time.Second)
			e.Status.Track.Title, e.Status.Track.Artist, e.Status.Quality.Label = s, s, s
			return []event.Event{e}
		},
		Seed: 9,
	})
}

func view(t *testing.T, env *comp.Env, m *Model, w int) string {
	t.Helper()
	box := comp.Box{W: w, H: 1}
	if err := comptest.Check(env, m, box); err != nil {
		t.Fatal(err)
	}
	return ansi.Strip(m.View(env, box)[0])
}

func TestBottombarMatchesTheMockups(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, song(music.StatePlaying, 42*time.Second))
	if got, want := view(t, env, m, 80), " ♪ Un año de amor — Seiko Matsuda · …   0:42 ━━━━────────────────── 4:23   256  "; got != want {
		t.Fatalf("80 columns:\n%q\nwant\n%q", got, want)
	}
	m.SetCompact(true)
	if got, want := view(t, env, m, 60), " ❚❚ Un año de amor — Seiko Matsuda · Magical      0:42/4:23 "; got != want {
		t.Fatalf("60 columns compact:\n%q\nwant\n%q", got, want)
	}
}

func TestBottombarNoSong(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	if got := view(t, env, m, 60); got != " No Song Playing"+strings.Repeat(" ", 44) {
		t.Fatalf("no song: %q", got)
	}
	if m.HasSong() {
		t.Fatal("HasSong without a track")
	}
}

func TestBottombarRendersOncePerDisplayedSecond(t *testing.T) {
	env := comptest.Env()
	fc := env.Clock.(*fakeclock.Fake)
	fc.Set(epoch)
	m := New(env)
	m.Handle(env, song(music.StatePlaying, 42*time.Second+400*time.Millisecond))
	at, ok := m.Deadline()
	if !ok || at != epoch.Add(600*time.Millisecond) {
		t.Fatalf("deadline %v %v, want the next second boundary", at, ok)
	}
	rev := m.Rev()
	m.Tick(env, epoch.Add(300*time.Millisecond))
	if m.Rev() != rev {
		t.Fatal("a tick inside the same second bumped the rev")
	}
	m.Tick(env, at)
	if m.Rev() != rev+1 || !strings.Contains(m.Clock(), "0:43/") {
		t.Fatalf("the second boundary did not advance the clock: %q", m.Clock())
	}
	m.Handle(env, song(music.StatePaused, 50*time.Second))
	if _, ok := m.Deadline(); ok {
		t.Fatal("paused playback keeps a deadline")
	}
}

func TestBottombarCollapseOrder(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, song(music.StatePlaying, 42*time.Second))
	wide := view(t, env, m, 200)
	if !strings.Contains(wide, "· Magical") || !strings.Contains(wide, "━") || !strings.Contains(wide, " 256 ") {
		t.Fatalf("200 columns: %q", wide)
	}
	if got := view(t, env, m, 71); strings.Contains(got, "256") {
		t.Fatalf("the chip must drop below 72 columns: %q", got)
	}
	for w := 1; w <= 220; w++ {
		view(t, env, m, w)
	}
}
