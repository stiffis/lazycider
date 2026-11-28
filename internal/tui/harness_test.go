package tui_test

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/tui"
)

const (
	fakeToken     = sentinelToken
	inProcessHost = "cider.test"
	cmdWatchdog   = 5 * time.Second
)

type variant struct {
	name       string
	goldenDir  string
	goldenTest string
	Strict     bool
	newModel   func(*cider.Client) tea.Model
	actions    map[string][]tea.KeyMsg
}

var v1 = &variant{
	name:       "v1",
	goldenDir:  "testdata/golden",
	goldenTest: "TestGoldenScenarios",
	newModel:   func(c *cider.Client) tea.Model { return tui.NewModelWithClient(c) },
	actions:    v1Actions,
}

var variants = []*variant{v1}

var envHooks []func(testing.TB)

var pinnedEnv = [][2]string{
	{"LAZYCIDER_LANG", "en"},
	{"LAZYCIDER_THEME", "system"},
	{"LAZYCIDER_THEME_FAMILY", ""},
	{"LAZYCIDER_BACKEND", ""},
	{"LAZYCIDER_POLLING", ""},
	{"LAZYCIDER_TERM_PROBE", "off"},
	{"NO_COLOR", ""},
	{"COLORFGBG", ""},
	{"CIDER_API_TOKEN_FILE", ""},
	{"CIDER_API_TOKEN", sentinelToken},
	{"LAZYCIDER_ARTWORK", "blocks"},
}

func isolateEnvironment(tb testing.TB) {
	tb.Helper()
	for _, kv := range pinnedEnv {
		tb.Setenv(kv[0], kv[1])
	}
	tb.Setenv("KITTY_WINDOW_ID", "")
	tb.Setenv("TERM", "xterm-256color")
	tb.Setenv("TMUX", "")
	tb.Setenv("STY", "")
	tb.Setenv("LAZYCIDER_FORCE_UNICODE_PLACEHOLDER", "")
	tb.Setenv("CIDER_STOREFRONT", "us")
	tb.Setenv("XDG_CONFIG_HOME", tb.TempDir())
	tb.Setenv("XDG_CACHE_HOME", tb.TempDir())
	oldProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	oldEastAsian := runewidth.DefaultCondition.EastAsianWidth
	runewidth.DefaultCondition.EastAsianWidth = false
	tb.Cleanup(func() {
		lipgloss.SetColorProfile(oldProfile)
		runewidth.DefaultCondition.EastAsianWidth = oldEastAsian
	})
	for _, hook := range envHooks {
		hook(tb)
	}
}

type backend struct {
	fake      *fakeCider
	transport *routedTransport
	client    *cider.Client
	host      string
}

func checkHermetic(tb testing.TB, be *backend) {
	tb.Helper()
	home := realHomeMarks()
	tb.Cleanup(func() {
		if changed := changedHomeMarks(home); len(changed) > 0 {
			tb.Errorf("test changed files under the real HOME: %v", changed)
		}
		if hosts := be.transport.blockedHosts(); len(hosts) > 0 {
			tb.Errorf("tried to reach external hosts: %v", hosts)
		}
		if miss := be.fake.unknownRequests(); len(miss) > 0 {
			tb.Errorf("fake Cider received requests it does not emulate: %v", miss)
		}
		if served, routed := be.fake.servedCount(), be.transport.routedCount(); served > routed {
			tb.Errorf("fake Cider served %d requests but only %d went through http.DefaultTransport; some HTTP client bypasses the network guard", served, routed)
		}
	})
}

func installTransport(tb testing.TB, rt *routedTransport) {
	tb.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = rt
	tb.Cleanup(func() {
		http.DefaultTransport = old
		rt.real.CloseIdleConnections()
	})
}

func startLoopbackCider(tb testing.TB) *backend {
	tb.Helper()
	isolateEnvironment(tb)
	srv := httptest.NewUnstartedServer(nil)
	fake := newFakeCider("http://" + srv.Listener.Addr().String())
	srv.Config.Handler = fake
	srv.Start()
	tb.Cleanup(srv.Close)
	host := srv.Listener.Addr().String()
	rt := &routedTransport{loopback: map[string]bool{host: true}, real: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4}}
	installTransport(tb, rt)
	be := &backend{fake: fake, transport: rt, client: cider.New(fake.base, fakeToken), host: srv.Listener.Addr().(*net.TCPAddr).IP.String()}
	checkHermetic(tb, be)
	return be
}

func startInProcessCider(tb testing.TB) *backend {
	tb.Helper()
	isolateEnvironment(tb)
	fake := newFakeCider("https://" + inProcessHost)
	rt := &routedTransport{inProcess: map[string]http.Handler{inProcessHost: fake}, real: &http.Transport{Proxy: nil}}
	installTransport(tb, rt)
	be := &backend{fake: fake, transport: rt, client: cider.New(fake.base, fakeToken), host: inProcessHost}
	checkHermetic(tb, be)
	return be
}

type session struct {
	tb      testing.TB
	variant *variant
	model   tea.Model
	timers  []tea.Cmd
	inline  bool
	quit    bool
	stalled []string
}

func newSession(tb testing.TB, be *backend) *session {
	return newVariantSession(tb, be, v1)
}

func newVariantSession(tb testing.TB, be *backend, v *variant) *session {
	return &session{tb: tb, variant: v, model: v.newModel(be.client)}
}

func (s *session) boot(w, h int) {
	s.send(tea.WindowSizeMsg{Width: w, Height: h})
	s.run(s.model.Init())
}

func (s *session) send(msg tea.Msg) {
	next, cmd := s.model.Update(msg)
	s.model = next
	s.run(cmd)
}

func (s *session) press(keys ...tea.KeyMsg) {
	for _, k := range keys {
		s.send(k)
	}
}

func (s *session) view() string { return s.model.View() }

func cmdName(cmd tea.Cmd) string {
	fn := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer())
	if fn == nil {
		return ""
	}
	return fn.Name()
}

func isTimerCmd(cmd tea.Cmd) bool {
	name := cmdName(cmd)
	return strings.Contains(name, ".Tick.func") || strings.Contains(name, ".Every.func")
}

var cmdSliceType = reflect.TypeOf([]tea.Cmd(nil))

func (s *session) run(cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		if isTimerCmd(c) {
			s.timers = append(s.timers, c)
			continue
		}
		msg, ok := s.exec(c)
		if !ok || msg == nil {
			continue
		}
		switch v := msg.(type) {
		case tea.BatchMsg:
			queue = append(queue, v...)
			continue
		case tea.QuitMsg:
			s.quit = true
			continue
		}
		if rv := reflect.ValueOf(msg); rv.Kind() == reflect.Slice && rv.Type().ConvertibleTo(cmdSliceType) {
			for _, sub := range rv.Convert(cmdSliceType).Interface().([]tea.Cmd) {
				s.run(sub)
			}
			continue
		}
		next, out := s.model.Update(msg)
		s.model = next
		queue = append(queue, out)
	}
}

func (s *session) exec(c tea.Cmd) (tea.Msg, bool) {
	if s.inline {
		return c(), true
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- c() }()
	select {
	case msg := <-done:
		return msg, true
	case <-time.After(cmdWatchdog):
		s.stalled = append(s.stalled, cmdName(c))
		return nil, false
	}
}

func (s *session) takeTimers() []tea.Cmd {
	t := s.timers
	s.timers = nil
	return t
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var v1Actions = map[string][]tea.KeyMsg{
	"open":        {{Type: tea.KeyEnter}},
	"submit":      {{Type: tea.KeyEnter}},
	"down":        {runes("j")},
	"up":          {runes("k")},
	"bottom":      {runes("G")},
	"top":         {runes("g"), runes("g")},
	"search":      {{Type: tea.KeyCtrlS}},
	"lyrics":      {runes("y")},
	"focus-right": {{Type: tea.KeyCtrlL}},
	"command":     {runes(":")},
}

func (s *session) do(action string) {
	s.tb.Helper()
	if text, ok := strings.CutPrefix(action, "type:"); ok {
		for _, r := range text {
			s.send(runes(string(r)))
		}
		return
	}
	keys, ok := s.variant.actions[action]
	if !ok {
		s.tb.Fatalf("unknown %s action %q", s.variant.name, action)
	}
	s.press(keys...)
}

func sortedCounts(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, fmt.Sprintf("%-55s %d", k, m[k]))
	}
	return out
}
