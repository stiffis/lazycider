package tui_test

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

var benchSizes = [][2]int{{120, 40}, {200, 60}}

func variantName(v *variant, format string, args ...any) string {
	name := fmt.Sprintf(format, args...)
	if v == v1 {
		return name
	}
	return v.name + "/" + name
}

func BenchmarkView(b *testing.B) {
	for _, v := range variants {
		for _, sc := range scenarios {
			for _, size := range benchSizes {
				b.Run(variantName(v, "%s/%dx%d", sc.name, size[0], size[1]), func(b *testing.B) {
					be := startLoopbackCider(b)
					s := playVariant(b, be, v, sc, size[0], size[1], nil)
					_ = s.view()
					b.ReportAllocs()
					for b.Loop() {
						_ = s.view()
					}
				})
			}
		}
	}
}

func BenchmarkViewCold(b *testing.B) {
	for _, v := range variants {
		for _, sc := range scenarios {
			for _, size := range benchSizes {
				b.Run(variantName(v, "%s/%dx%d", sc.name, size[0], size[1]), func(b *testing.B) {
					be := startLoopbackCider(b)
					s := playVariant(b, be, v, sc, size[0], size[1], nil)
					sizes := [2]tea.WindowSizeMsg{{Width: size[0] - 1, Height: size[1]}, {Width: size[0], Height: size[1]}}
					i := 0
					b.ReportAllocs()
					for b.Loop() {
						next, _ := s.model.Update(sizes[i&1])
						s.model = next
						_ = s.view()
						i++
					}
				})
			}
		}
	}
}

func BenchmarkKeyNavigation(b *testing.B) {
	for _, v := range variants {
		for _, size := range benchSizes {
			b.Run(variantName(v, "%dx%d", size[0], size[1]), func(b *testing.B) {
				be := startLoopbackCider(b)
				s := playVariant(b, be, v, scenarioByName("playlist_open"), size[0], size[1], nil)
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
	for _, v := range variants {
		for _, pb := range []pollBudget{
			{panel: "queue", maxReqs: 270},
			{panel: "lyrics", setup: []string{"open", "lyrics"}, maxReqs: 270},
		} {
			t.Run(variantName(v, "%s", pb.panel), func(t *testing.T) {
				runPollingBudget(t, v, pb)
			})
		}
	}
}

func runPollingBudget(t *testing.T, v *variant, pb pollBudget) {
	be := startInProcessCider(t)
	synctest.Test(t, func(t *testing.T) {
		s := newVariantSession(t, be, v)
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
		closed := make(chan map[string]int, 1)
		time.AfterFunc(window+time.Nanosecond, func() { closed <- be.fake.snapshot() })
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
		after := <-closed
		delta := make(map[string]int)
		total := 0
		for k, n := range after {
			if d := n - before[k]; d > 0 {
				delta[k] = d
				total += d
			}
		}
		t.Logf("simulated %s of steady playback with the %s panel: %d HTTP requests (%.2f/s), %d karaoke frames", window, pb.panel, total, float64(total)/window.Seconds(), frames)
		perEndpoint := endpointLog(delta, window)
		for _, line := range perEndpoint {
			t.Log(line)
		}
		if total > pb.maxReqs {
			t.Fatalf("steady playback made %d requests in 60s, budget is %d:\n%s", total, pb.maxReqs, strings.Join(perEndpoint, "\n"))
		}
	})
}

func endpointLog(delta map[string]int, window time.Duration) []string {
	lines := sortedCounts(delta)
	keys := make([]string, 0, len(delta))
	for k := range delta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		lines[i] += fmt.Sprintf("  %6.3f/s", float64(delta[k])/window.Seconds())
	}
	return lines
}
