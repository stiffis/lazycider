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
)

var benchSizes = [][2]int{{120, 40}, {200, 60}}

func variantName(v *variant, format string, args ...any) string {
	name := fmt.Sprintf(format, args...)

	return v.name + "/" + name
}

var timeType = reflect.TypeOf(time.Time{})

func isAnimationFrame(msg tea.Msg) bool {
	t := reflect.TypeOf(msg)
	return t != nil && t != timeType && t.ConvertibleTo(timeType)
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
			s.do("command")
			s.do("type:set polling=saver")
			s.do("submit")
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
