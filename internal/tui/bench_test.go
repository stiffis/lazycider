package tui_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

var benchSizes = [][2]int{{120, 40}, {200, 60}}

func BenchmarkView(b *testing.B) {
	for _, sc := range scenarios {
		for _, size := range benchSizes {
			b.Run(fmt.Sprintf("%s/%dx%d", sc.name, size[0], size[1]), func(b *testing.B) {
				be := startLoopbackCider(b)
				s := playScenario(b, be, sc, size[0], size[1], nil)
				_ = s.view()
				b.ReportAllocs()
				for b.Loop() {
					_ = s.view()
				}
			})
		}
	}
}

func BenchmarkKeyNavigation(b *testing.B) {
	for _, size := range benchSizes {
		b.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(b *testing.B) {
			be := startLoopbackCider(b)
			s := playScenario(b, be, scenarioByName("playlist_open"), size[0], size[1], nil)
			span := playlistTrackCount(nowPlayingList) + 2
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				if (i/span)%2 == 0 {
					s.do("down")
				} else {
					s.do("up")
				}
				_ = s.view()
				i++
			}
		})
	}
}

var timeType = reflect.TypeOf(time.Time{})

func isAnimationFrame(msg tea.Msg) bool {
	t := reflect.TypeOf(msg)
	return t != nil && t != timeType && t.ConvertibleTo(timeType)
}

func animationFrame(tb testing.TB, s *session) tea.Msg {
	tb.Helper()
	got := make(chan tea.Msg, 16)
	for _, c := range s.takeTimers() {
		go func(c tea.Cmd) { got <- c() }(c)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case msg := <-got:
			if isAnimationFrame(msg) {
				return msg
			}
		case <-deadline:
			tb.Fatal("lyrics view did not schedule a karaoke frame")
			return nil
		}
	}
}

func BenchmarkKaraokeFrame(b *testing.B) {
	for _, size := range benchSizes {
		b.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(b *testing.B) {
			be := startLoopbackCider(b)
			s := playScenario(b, be, scenarioByName("lyrics_synced"), size[0], size[1], nil)
			first := animationFrame(b, s)
			msgType := reflect.TypeOf(first)
			base := reflect.ValueOf(first).Convert(timeType).Interface().(time.Time)
			frames := make([]tea.Msg, 600)
			for i := range frames {
				frames[i] = reflect.ValueOf(base.Add(time.Duration(i) * 200 * time.Millisecond)).Convert(msgType).Interface()
			}
			s.send(frames[0])
			if !strings.Contains(s.view(), "Lyrics · Live") {
				b.Fatal("karaoke view is not live")
			}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				next, _ := s.model.Update(frames[i%len(frames)])
				s.model = next
				_ = s.view()
				i++
			}
		})
	}
}

type pollBudget struct {
	panel   string
	setup   []string
	maxReqs int
}

func TestPollingRequestBudgetSteadyPlayback60s(t *testing.T) {
	for _, pb := range []pollBudget{
		{panel: "queue", maxReqs: 270},
		{panel: "lyrics", setup: []string{"open", "lyrics"}, maxReqs: 270},
	} {
		t.Run(pb.panel, func(t *testing.T) {
			be := startInProcessCider(t)
			synctest.Test(t, func(t *testing.T) {
				s := newSession(t, be)
				s.inline = true
				s.boot(120, 40)
				for _, a := range pb.setup {
					s.do(a)
				}
				before := be.fake.snapshot()
				if be.fake.servedCount() == 0 {
					t.Fatal("startup never reached the fake Cider; the model's HTTP clients no longer go through http.DefaultTransport")
				}
				const window = 60 * time.Second
				start := time.Now()
				results := make(chan tea.Msg)
				pending := 0
				frames := 0
				spawn := func() {
					for _, c := range s.takeTimers() {
						pending++
						go func(c tea.Cmd) { results <- c() }(c)
					}
				}
				spawn()
				for time.Since(start) <= window {
					msg := <-results
					pending--
					if time.Since(start) > window {
						break
					}
					if isAnimationFrame(msg) {
						frames++
					}
					s.send(msg)
					spawn()
				}
				s.timers = nil
				for ; pending > 0; pending-- {
					<-results
				}
				after := be.fake.snapshot()
				delta := make(map[string]int)
				total := 0
				for k, v := range after {
					if d := v - before[k]; d > 0 {
						delta[k] = d
						total += d
					}
				}
				t.Logf("simulated %s of steady playback with the %s panel: %d HTTP requests (%.2f/s), %d karaoke frames", window, pb.panel, total, float64(total)/window.Seconds(), frames)
				for _, line := range sortedCounts(delta) {
					t.Log(line)
				}
				if total > pb.maxReqs {
					t.Fatalf("steady playback made %d requests in 60s, budget is %d", total, pb.maxReqs)
				}
			})
		})
	}
}
