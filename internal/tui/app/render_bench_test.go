package app

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist"
)

const cycleFrames = 600

type renderWork struct {
	model  Model
	clock  *clock.Fake
	start  time.Time
	status music.Status
	keys   [2]tea.Msg
	frames [cycleFrames]tea.Msg
	list   *tracklist.Model
}

func workload(tb testing.TB, w, h int, karaoke bool) *renderWork {
	tb.Helper()
	start := time.Unix(1800000000, 0)
	clk := clock.NewFake(start)
	m := New(Deps{Backend: fake.New(fake.Options{Clock: clk}), Clock: clk, Profile: termenv.ANSI256})
	tb.Cleanup(m.Close)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	a := m.a
	a.loaded = true
	ref := music.ItemRef{Kind: music.KindPlaylist, ID: "list"}
	a.navigate(a.router.Open(intent.Route{Page: intent.PagePlaylist, Ref: ref}))
	tracks := make([]music.Track, 80)
	for i := range tracks {
		tracks[i] = music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: strconv.Itoa(i + 1)}, Title: fmt.Sprintf("Track %d · 真夜中", i+1), Artist: "Artista", Album: "Disco", Duration: 4 * time.Minute, Playable: true}
	}
	a.fanout(event.ContainerLoaded{Ref: ref, Title: "Favoritos", Page: music.TrackPage{Tracks: tracks, Total: len(tracks)}})
	st := music.Status{HasTrack: true, Track: tracks[0], State: music.StatePlaying, Duration: 4 * time.Minute, Known: music.FieldsAll, ObservedAt: start}
	a.fanout(event.PlaybackChanged{Changed: music.FieldsAll, Status: st})
	r := &renderWork{model: m, clock: clk, start: start, status: st}
	_, page := a.router.Current()
	r.list = page.(*tracklist.Model)
	if karaoke {
		a.showRight(intent.RightLyrics)
		doc := music.Lyrics{Source: "Local"}
		for i := 0; i <= 32; i++ {
			doc.Lines = append(doc.Lines, music.LyricLine{StartMS: int64(i) * 4000, Text: fmt.Sprintf("Cue %02d · 真夜中のドアをたたき", i)})
		}
		a.fanout(event.LyricsReady{Track: tracks[0].Ref, Doc: doc})
		for i := range r.frames {
			r.frames[i] = frameMsg(start.Add(time.Duration(i+1) * 200 * time.Millisecond))
		}
		if !strings.Contains(m.View(), "Cue 00") {
			tb.Fatal("karaoke lyrics not visible")
		}
	} else {
		r.keys = [2]tea.Msg{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}}
		m.Update(r.keys[0])
		m.Update(r.keys[0])
		at, _ := r.list.Cursor()
		m.Update(r.keys[0])
		next, _ := r.list.Cursor()
		if next != at+1 {
			tb.Fatal("j did not move the playlist cursor")
		}
	}
	m.View()
	return r
}

func (r *renderWork) key(i int) {
	r.model.Update(r.keys[(i/64)%2])
	r.model.View()
}

func (r *renderWork) reset() {
	r.clock.Set(r.start)
	r.model.a.fanout(event.PlaybackChanged{Changed: music.FieldPosition, Status: r.status})
	r.model.View()
}

func (r *renderWork) frame(i int) {
	r.clock.Set(time.Time(r.frames[i].(frameMsg)))
	r.model.Update(r.frames[i])
	r.model.View()
}

func BenchmarkKeyNavigation(b *testing.B) {
	for _, s := range [][2]int{{120, 40}, {200, 60}} {
		b.Run(fmt.Sprintf("%dx%d", s[0], s[1]), func(b *testing.B) {
			r := workload(b, s[0], s[1], false)
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				r.key(i)
				i++
			}
		})
	}
}

func BenchmarkKaraokeFrame(b *testing.B) {
	for _, s := range [][2]int{{120, 40}, {200, 60}} {
		b.Run(fmt.Sprintf("%dx%d", s[0], s[1]), func(b *testing.B) {
			r := workload(b, s[0], s[1], true)
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				if i == cycleFrames {
					b.StopTimer()
					r.reset()
					b.StartTimer()
					i = 0
				}
				r.frame(i)
				i++
			}
		})
	}
}

func TestNavigationAndKaraokeAllocationBudgets(t *testing.T) {
	for _, size := range [][2]int{{120, 40}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			r := workload(t, size[0], size[1], false)
			n := testing.AllocsPerRun(3, func() {
				for i := range 128 {
					r.key(i)
				}
			}) / 128
			limit := 40.
			if size[0] == 200 {
				limit = 60
			}
			if n > limit {
				t.Fatalf("j/k plus View: %.2f allocs/op, budget %.0f", n, limit)
			}
			r = workload(t, size[0], size[1], true)
			batch := func() {
				r.reset()
				for i := range cycleFrames {
					r.frame(i)
				}
			}
			n = testing.AllocsPerRun(3, batch) / cycleFrames
			if !strings.Contains(ansi.Strip(r.model.View()), "› Cue 30") {
				t.Fatal("karaoke clock did not advance to cue 30")
			}
			if size[0] == 120 && n > 6 {
				t.Fatalf("600 karaoke frames: %.3f allocs/op, budget 6", n)
			}
		})
	}
}
