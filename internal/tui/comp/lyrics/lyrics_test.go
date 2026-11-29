package lyrics

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane/panetest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

var song = music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "s1"}, Title: "Song", Duration: 4 * time.Minute}

func doc(n int) music.Lyrics {
	d := music.Lyrics{Source: "LRCLIB"}
	for i := 0; i < n; i++ {
		txt := "Line number " + strconv.Itoa(i) + " goes on long enough to wrap twice in a narrow panel"
		if i%7 == 3 {
			txt = ""
		}
		d.Lines = append(d.Lines, music.LyricLine{StartMS: int64(i) * 4000, Text: txt})
	}
	return d
}

func playing(env *comp.Env, pos time.Duration) event.PlaybackChanged {
	return event.PlaybackChanged{Changed: music.FieldTrack | music.FieldPosition | music.FieldState, Status: music.Status{HasTrack: true, Track: song, State: music.StatePlaying, Position: pos, ObservedAt: env.Clock.Now(), Duration: song.Duration}}
}

func ready(d music.Lyrics) event.LyricsReady {
	return event.LyricsReady{Track: song.Ref, Doc: d, Tried: []string{"Cider", "LRCLIB"}}
}

func synced(env *comp.Env, box comp.Box, pos time.Duration) *Model {
	m := New(env)
	m.Resize(env, box)
	m.Handle(env, playing(env, pos))
	m.Handle(env, ready(doc(40)))
	return m
}

func TestLyricsConformsToTheComponentKit(t *testing.T) {
	hostile := func(s string) []event.Event {
		d := doc(5)
		d.Lines[1].Text, d.Source = s, s
		return []event.Event{ready(d), event.LyricsReady{Track: song.Ref, Doc: music.Lyrics{Text: s + "\n" + s}, Tried: []string{s}}, event.LyricsLoading{Track: song.Ref, Provider: s}}
	}
	panetest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return New(env) },
		Events: []event.Event{
			event.PlaybackChanged{Changed: music.FieldTrack | music.FieldPosition | music.FieldState, Status: music.Status{HasTrack: true, Track: song, State: music.StatePlaying, Position: 9 * time.Second}},
			ready(doc(30)),
			event.LyricsReady{Track: song.Ref, Doc: music.Lyrics{Text: "plain one\nplain two"}},
			event.LyricsReady{Track: song.Ref, Tried: []string{"Cider"}},
			event.LyricsLoading{Track: song.Ref, Provider: "LRCLIB"},
			event.PlaybackChanged{Changed: music.FieldPosition, Status: music.Status{Position: 61 * time.Second, State: music.StatePlaying}},
			event.LyricsProvidersChanged{Order: []string{"cider"}, Enabled: []bool{false}},
			event.LyricsProvidersChanged{Order: []string{"cider"}, Enabled: []bool{true}},
		},
		Invocations: []keymap.Invocation{{Action: keymap.ActDown}, {Action: keymap.ActUp, Count: 3}, {Action: keymap.ActCurrent}, {Action: keymap.ActLast}, {Action: keymap.ActFirst}, {Action: keymap.ActHalfDown}, {Action: keymap.ActToggleFollow}},
		Hostile:     hostile,
	})
}

func TestInvariantR8_ActiveCueSitsAtAThirdOfTheBodyWithPausesAndAnIntro(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 40, H: 22}
	m := synced(env, box, 21*time.Second)
	lines := m.View(env, box)
	body := box.H - 1
	at := 1 + body/3
	if got := panetest.Visible(lines[at]); !strings.HasPrefix(got, " › Line number 5") {
		t.Fatalf("row %d = %q, want the active cue 5 with the marker", at, got)
	}
	if !strings.Contains(panetest.Plain(lines), "• • •") {
		t.Fatal("an empty cue must render as • • •")
	}
	m2 := synced(env, box, 0)
	m2.Handle(env, event.PlaybackChanged{Changed: music.FieldPosition, Status: music.Status{Position: 0, State: music.StatePlaying, ObservedAt: env.Clock.Now()}})
	d := doc(10)
	for i := range d.Lines {
		d.Lines[i].StartMS += 10000
	}
	m2.Handle(env, ready(d))
	intro := m2.View(env, box)
	if got := panetest.Visible(intro[at]); !strings.HasPrefix(got, " › • • •") {
		t.Fatalf("before the first cue row %d = %q, want the intro marker", at, got)
	}
}

func TestLyricsNoneIsCentredWithTheTriedProviders(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 26, H: 20}
	m := New(env)
	m.Handle(env, playing(env, 0))
	m.Handle(env, event.LyricsReady{Track: song.Ref, Tried: []string{"Cider", "LRCLIB"}})
	lines := m.View(env, box)
	row := -1
	for i, l := range lines {
		if strings.Contains(panetest.Visible(l), "No lyrics found") {
			row = i
		}
	}
	got := panetest.Visible(lines[row])
	left := len(got) - len(strings.TrimLeft(got, " "))
	right := len(got) - len(strings.TrimRight(got, " "))
	if row < 0 || left-right > 1 || right-left > 1 {
		t.Fatalf("No lyrics found is not centred horizontally: %q", got)
	}
	if row < (box.H-1)/2-2 || row > (box.H-1)/2+2 {
		t.Fatalf("No lyrics found is on row %d, want near the middle of %d rows", row, box.H)
	}
	if !strings.Contains(panetest.Plain(lines), "tried Cider, LRCLIB") {
		t.Fatal("the tried providers are missing")
	}
}

func TestLyricsFollowStopsOnJAndResumesOnGC(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 40, H: 22}
	m := synced(env, box, 21*time.Second)
	m.Act(env, keymap.Invocation{Action: keymap.ActDown, Count: 2})
	if m.Following() {
		t.Fatal("j must stop following")
	}
	if !strings.Contains(panetest.Visible(m.View(env, box)[0]), "synced ○") {
		t.Fatal("the header must say synced ○ while scrolled away")
	}
	if _, ok := m.Deadline(); ok {
		t.Fatal("no karaoke deadline while not following")
	}
	m.Act(env, keymap.Invocation{Action: keymap.ActCurrent})
	if !m.Following() {
		t.Fatal("gc must resume following")
	}
	dl, ok := m.Deadline()
	if !ok || dl.Sub(env.Clock.Now()) != 3*time.Second {
		t.Fatalf("deadline = %v %v, want the next cue in 3s", dl, ok)
	}
	out := m.Act(env, keymap.Invocation{Action: keymap.ActRefresh})
	if _, ok := out.Intent.(intent.RefreshLyrics); !ok {
		t.Fatalf("R = %#v, want RefreshLyrics", out.Intent)
	}
}

func TestRES09_LyricsWrapOncePerWidth(t *testing.T) {
	env := comptest.Env()
	fake := env.Clock.(*clock.Fake)
	box := comp.Box{W: 30, H: 20}
	m := New(env)
	m.Resize(env, box)
	m.Handle(env, playing(env, 0))
	m.Handle(env, ready(doc(5000)))
	m.View(env, box)
	builds, cues := m.Wraps()
	if builds != 1 || cues >= 50 {
		t.Fatalf("first View: %d builds over %d cues, want 1 build that stops once the panel is filled", builds, cues)
	}
	fake.Advance(4 * time.Second)
	m.Tick(env, fake.Now())
	m.View(env, box)
	m.View(env, box)
	if b, c := m.Wraps(); b != builds || c > cues+2 {
		t.Fatalf("two Views after one tick: builds %d→%d, cues %d→%d; want no rewrap", builds, b, cues, c)
	}
	wide := comp.Box{W: 50, H: 20}
	m.Resize(env, wide)
	m.View(env, wide)
	m.View(env, wide)
	if b, _ := m.Wraps(); b != builds+1 {
		t.Fatalf("a width change must wrap once, builds %d→%d", builds, b)
	}
	if got := m.wrap.w; got != wrapWidth(wide.W) {
		t.Fatalf("wrap width %d, want %d for both maths and drawing", got, wrapWidth(wide.W))
	}
}

func BenchmarkLyricsKaraokeFrame(b *testing.B) {
	for _, box := range []comp.Box{{W: 30, H: 35}, {W: 46, H: 55}} {
		b.Run(strconv.Itoa(box.W)+"x"+strconv.Itoa(box.H), func(b *testing.B) {
			env := comptest.Env()
			fake := env.Clock.(*clock.Fake)
			m := synced(env, box, 0)
			m.View(env, box)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rev := m.Rev()
				fake.Advance(200 * time.Millisecond)
				m.Tick(env, fake.Now())
				if m.Rev() != rev {
					m.View(env, box)
				}
			}
		})
	}
}
