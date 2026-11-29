package tui_test

import (
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/svc/playback"
	"github.com/stiffis/lazycider/internal/tui"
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

type budgetMode uint8

const (
	modePlaying budgetMode = iota
	modePaused
	modeStopped
	modeDead
)

type modeCider struct {
	fake *fakeCider
	mode budgetMode
}

func (h *modeCider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case h.mode == modeDead:
		h.fake.count(r.Method + " " + path + " (dead)")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case h.mode >= modePaused && r.Method == http.MethodGet && path == "/api/v1/playback/is-playing":
		h.fake.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "is_playing": false})
		return
	case h.mode == modeStopped && r.Method == http.MethodGet && path == "/api/v1/playback/now-playing":
		h.fake.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "info": map[string]any{}})
		return
	}
	h.fake.ServeHTTP(w, r)
}

type countingModel struct {
	tea.Model
	updates *int
}

func (c countingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	*c.updates++
	next, cmd := c.Model.Update(msg)
	return countingModel{Model: next, updates: c.updates}, cmd
}

type pollBudget struct {
	name       string
	panel      string
	setup      []string
	mode       budgetMode
	saver      bool
	maxReqs    int
	maxUpdates int
}

func TestPollingRequestBudgetSteadyPlayback60s(t *testing.T) {
	for _, v := range variants {
		for _, pb := range []pollBudget{
			{name: "queue", panel: "queue", maxReqs: 136, maxUpdates: 135},
			{name: "lyrics", panel: "lyrics", setup: []string{"open", "lyrics"}, maxReqs: 132},
		} {
			t.Run(variantName(v, "%s", pb.name), func(t *testing.T) {
				runPollingBudget(t, v, pb)
			})
		}
	}
}

func TestPollingRequestBudgetSubCases(t *testing.T) {
	for _, v := range variants {
		for _, pb := range []pollBudget{
			{name: "paused", panel: "queue", mode: modePaused, maxReqs: 60},
			{name: "stopped", panel: "queue", mode: modeStopped, maxReqs: 40},
			{name: "saver", panel: "queue", saver: true, maxReqs: 50},
			{name: "disconnected", panel: "queue", mode: modeDead, maxReqs: 8},
		} {
			t.Run(variantName(v, "%s", pb.name), func(t *testing.T) {
				runPollingBudget(t, v, pb)
			})
		}
		t.Run(variantName(v, "burst-volume"), func(t *testing.T) {
			runVolumeBurst(t, v, 6)
		})
	}
}

func runVolumeBurst(t *testing.T, v *variant, maxReqs int) {
	be := startInProcessCider(t)
	s := newVariantSession(t, be, v)
	s.inline = true
	s.boot(120, 40)
	s.timers = nil
	before := be.fake.snapshot()
	var cmds []tea.Cmd
	for range 30 {
		next, cmd := s.model.Update(runes("+"))
		s.model = next
		cmds = append(cmds, cmd)
	}
	for _, c := range cmds {
		s.run(c)
	}
	s.timers = nil
	delta, total := countDelta(before, be.fake.snapshot())
	perEndpoint := sortedCounts(delta)
	t.Logf("30 presses of + made %d HTTP requests", total)
	for _, line := range perEndpoint {
		t.Log(line)
	}
	if total > maxReqs {
		t.Fatalf("30 presses of + made %d requests, budget is %d:\n%s", total, maxReqs, strings.Join(perEndpoint, "\n"))
	}
}

func countDelta(before, after map[string]int) (map[string]int, int) {
	delta := make(map[string]int)
	total := 0
	for k, n := range after {
		if d := n - before[k]; d > 0 {
			delta[k] = d
			total += d
		}
	}
	return delta, total
}

func runPollingBudget(t *testing.T, v *variant, pb pollBudget) {
	be := startInProcessCider(t)
	if pb.mode != modePlaying {
		be.transport.inProcess[inProcessHost] = &modeCider{fake: be.fake, mode: pb.mode}
	}
	synctest.Test(t, func(t *testing.T) {
		s := newVariantSession(t, be, v)
		updates := 0
		s.model = countingModel{Model: s.model, updates: &updates}
		s.inline = true
		s.boot(120, 40)
		for _, a := range pb.setup {
			s.do(a)
		}
		if pb.saver {
			inner := s.model.(countingModel)
			next, cmd, ok := tui.SetPlaybackProfileForTest(inner.Model, playback.Saver())
			if !ok {
				t.Skipf("%s has no legacy playback profile switch", v.name)
			}
			s.model = countingModel{Model: next, updates: &updates}
			s.run(cmd)
		}
		before := be.fake.snapshot()
		if pb.mode == modeDead {
			if be.transport.routedCount() == 0 {
				t.Fatal("startup never reached the dead fake Cider")
			}
		} else if be.fake.servedCount() == 0 {
			t.Fatal("startup never reached the fake Cider; the model's HTTP clients no longer go through http.DefaultTransport")
		}
		const window = 60 * time.Second
		start := time.Now()
		closed := make(chan map[string]int, 1)
		time.AfterFunc(window+time.Nanosecond, func() { closed <- be.fake.snapshot() })
		results := make(chan tea.Msg)
		pending := 0
		frames := 0
		updates = 0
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
		delta, total := countDelta(before, <-closed)
		t.Logf("simulated %s of %s with the %s panel: %d HTTP requests (%.2f/s), %d updates, %d karaoke frames", window, pb.name, pb.panel, total, float64(total)/window.Seconds(), updates, frames)
		perEndpoint := endpointLog(delta, window)
		for _, line := range perEndpoint {
			t.Log(line)
		}
		if total > pb.maxReqs {
			t.Fatalf("%s made %d requests in 60s, budget is %d:\n%s", pb.name, total, pb.maxReqs, strings.Join(perEndpoint, "\n"))
		}
		if pb.maxUpdates > 0 && updates > pb.maxUpdates {
			t.Fatalf("%s ran %d updates in 60s, budget is %d", pb.name, updates, pb.maxUpdates)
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
