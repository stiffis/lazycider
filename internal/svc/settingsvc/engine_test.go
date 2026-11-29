package settingsvc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/svc"
)

const sentinel = "SENTINEL-settingsvc-0b7e"

func configDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lazycider")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func boundStore(t *testing.T, dir, origin string) *secret.Store {
	t.Helper()
	s := secret.Load(secret.Options{Dir: dir})
	v, err := secret.New(sentinel)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(secret.Bound{Origin: origin, Value: v}); err != nil {
		t.Fatal(err)
	}
	return secret.Load(secret.Options{Dir: dir})
}

type tokenServer struct {
	*httptest.Server
	mu      sync.Mutex
	headers []string
}

func newTokenServer(t *testing.T) *tokenServer {
	ts := &tokenServer{}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.mu.Lock()
		ts.headers = append(ts.headers, r.Header.Get("apptoken"))
		ts.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","info":{},"is_playing":false,"volume":0.5,"value":0}`))
	}))
	t.Cleanup(ts.Close)
	return ts
}

func (ts *tokenServer) seen() []string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append([]string(nil), ts.headers...)
}

func engine(t *testing.T, dir string, getenv func(string) string, secrets *secret.Store, ds ...backend.Descriptor) *Engine {
	t.Helper()
	st := config.OpenStore(filepath.Dir(dir), getenv)
	return NewEngine(Deps{Ctx: context.Background(), Store: st, Eff: st.Load(), Secrets: secrets, Backends: ds})
}

func eventOf[T event.Event](out svc.Out) (T, bool) {
	for _, e := range out.Events {
		if v, ok := e.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func poke(t *testing.T, b backend.Backend) {
	t.Helper()
	_, _ = b.Facets().Player.Status(context.Background(), backend.StatusRequest{Want: music.FieldsAll})
}

func TestNET05_OriginMismatchSendsNoToken(t *testing.T) {
	dir := configDir(t)
	ts := newTokenServer(t)
	secrets := boundStore(t, dir, "http://localhost:10767")
	e := engine(t, dir, nil, secrets, cider.Descriptor())
	before := e.Effective().Backend.Cider.APIBase

	out := e.Apply(config.Patch{Path: config.PathCiderAPIBase, Value: ts.URL})
	ask, ok := eventOf[event.ConfirmRequested](out)
	if !ok || out.Cmd != nil || ask.Key != event.NoticeConfirmSendToken || len(ask.Args) != 1 || !strings.HasPrefix(ask.Args[0], "127.0.0.1:") {
		t.Fatalf("a different origin did not ask first: %+v", out)
	}
	if e.Effective().Backend.Cider.APIBase != before {
		t.Fatal("the base changed before the confirmation")
	}
	origin, _ := secret.NormalizeOrigin(ts.URL)
	if s, _ := SecretFor(secrets, origin)("token"); s.IsSet() {
		t.Fatal("the supervisor would hand the token to a foreign origin")
	}
	opts := map[string]string{"apiBase": ts.URL, "tokenHeader": "apptoken", "storefront": "auto"}
	b, err := cider.Descriptor().Open(context.Background(), opts, backend.Env{Secret: SecretFor(secrets, origin)})
	if err != nil {
		t.Fatal(err)
	}
	poke(t, b)
	b.Close()
	seen := ts.seen()
	if len(seen) == 0 {
		t.Fatal("the probe request never reached the server")
	}
	for _, h := range seen {
		if h != "" {
			t.Fatalf("a request to %s carried the token", ts.URL)
		}
	}

	out = e.Confirm(ask.Token, true)
	if ch, ok := eventOf[event.ConfigChanged](out); !ok || !ch.Areas.Has(config.AreaBackend) {
		t.Fatalf("confirmed change not applied: %+v", out)
	}
	if secrets.BoundOrigin() != origin {
		t.Fatalf("token not re-bound: %q", secrets.BoundOrigin())
	}
	if again := secret.Load(secret.Options{Dir: dir}); again.BoundOrigin() != origin {
		t.Fatalf("re-binding not saved: %q", again.BoundOrigin())
	}
	ready := e.rebuild()().(backendReady)
	swapped := e.Handle(ready)
	sw, ok := eventOf[event.BackendSwapped](swapped)
	if !ok {
		t.Fatalf("no swap: %+v", swapped)
	}
	poke(t, sw.B)
	e.Stop()
	seen = ts.seen()
	if seen[len(seen)-1] != sentinel {
		t.Fatal("the re-bound origin did not receive the token")
	}
}

func TestNET05_CancelKeepsOldBase(t *testing.T) {
	dir := configDir(t)
	secrets := boundStore(t, dir, "http://localhost:10767")
	e := engine(t, dir, nil, secrets, cider.Descriptor())
	out := e.Apply(config.Patch{Path: config.PathCiderAPIBase, Value: "http://127.0.0.1:9"})
	ask, ok := eventOf[event.ConfirmRequested](out)
	if !ok {
		t.Fatal("no confirmation")
	}
	if stale := e.Confirm(ask.Token+1, true); len(stale.Events) != 0 || stale.Cmd != nil {
		t.Fatal("a stale answer was accepted")
	}
	out = e.Confirm(ask.Token, false)
	n, ok := eventOf[event.Notice](out)
	if !ok || n.Key != event.NoticeKeptBase || out.Cmd != nil {
		t.Fatalf("cancel: %+v", out)
	}
	if got := e.Effective().Backend.Cider.APIBase; got != secret.DefaultBase {
		t.Fatalf("base = %q after cancel", got)
	}
	if secrets.BoundOrigin() != "http://localhost:10767" || e.deps.Store.Dirty() {
		t.Fatal("cancel changed the binding or the file layer")
	}
	if _, ok := e.Pending(); ok {
		t.Fatal("the question is still pending")
	}
}

func TestNET05_StartupMismatchWithholdsTheToken(t *testing.T) {
	dir := configDir(t)
	secrets := boundStore(t, dir, "http://localhost:10767")
	e := engine(t, dir, envOf(map[string]string{"CIDER_API_BASE": "http://127.0.0.1:10999"}), secrets)
	out := e.Start()
	tok, _ := eventOf[event.TokenChanged](out)
	if !tok.Withheld || tok.Source != event.TokenSecrets {
		t.Fatalf("token event %+v", tok)
	}
	if _, ok := eventOf[event.ConfirmRequested](out); !ok {
		t.Fatal("startup mismatch did not ask")
	}
}

func TestNET05_EnvLockedBaseIsRefused(t *testing.T) {
	dir := configDir(t)
	e := engine(t, dir, envOf(map[string]string{"CIDER_API_BASE": "http://localhost:10767"}), nil)
	n, ok := eventOf[event.Notice](e.Apply(config.Patch{Path: config.PathCiderAPIBase, Value: "http://127.0.0.1:1"}))
	if !ok || n.Key != event.NoticeEnvLocked || n.Args[0] != "CIDER_API_BASE" {
		t.Fatalf("env lock: %+v", n)
	}
}

type stub struct {
	mu     sync.Mutex
	closed int
	id     int
}

func (s *stub) Info() backend.Info {
	return backend.Info{Kind: "cider", Name: "stub" + strconv.Itoa(s.id)}
}
func (s *stub) Facets() backend.Facets { return backend.Facets{} }
func (s *stub) Caps() caps.Set         { return 0 }
func (s *stub) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed++
	return nil
}

func TestSECFS20_StaleBackendIsClosedNeverMutated(t *testing.T) {
	var made []*stub
	d := backend.Descriptor{Kind: "cider", Name: "Cider", Open: func(ctx context.Context, opts map[string]string, env backend.Env) (backend.Backend, error) {
		s := &stub{id: len(made)}
		made = append(made, s)
		return s, nil
	}}
	e := engine(t, configDir(t), nil, nil, d)
	first, second := e.rebuild(), e.rebuild()
	late := first().(backendReady)
	cur := second().(backendReady)
	if out := e.Handle(cur); len(out.Events) == 0 {
		t.Fatal("current backend not swapped in")
	}
	if out := e.Handle(late); len(out.Events) != 0 {
		t.Fatal("a stale backend was swapped in")
	}
	if made[0].closed != 1 || made[1].closed != 0 || e.Backend() != backend.Backend(made[1]) {
		t.Fatalf("closed %d/%d", made[0].closed, made[1].closed)
	}
	third := e.rebuild()().(backendReady)
	e.Handle(third)
	if made[1].closed != 1 || e.Backend() != backend.Backend(made[2]) {
		t.Fatal("the replaced backend was not closed")
	}
	e.Stop()
	if made[2].closed != 1 {
		t.Fatal("Stop did not close the current backend")
	}
}

func TestSECFS20_SentinelInNoFileOrError(t *testing.T) {
	dir := configDir(t)
	secrets := boundStore(t, dir, "http://localhost:10767")
	e := engine(t, dir, nil, secrets, cider.Descriptor())
	for _, p := range []config.Patch{
		{Path: config.PathCiderAPIBase, Value: "http://user:" + sentinel + "@localhost:10767"},
		{Path: config.PathCiderStorefront, Value: sentinel},
		{Path: config.PathKeysTimeoutLen, Value: "1500"},
	} {
		for _, ev := range e.Apply(p).Events {
			if n, ok := ev.(event.Notice); ok && strings.Contains(strings.Join(n.Args, " "), sentinel) {
				t.Fatalf("notice for %v carries the token: %v", p.Path, n.Args)
			}
		}
	}
	if out := e.Flush(); len(out.Events) != 0 {
		t.Fatalf("flush: %+v", out.Events)
	}
	b, err := os.ReadFile(filepath.Join(dir, config.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), sentinel) || strings.Contains(string(b), "token\"") {
		t.Fatalf("config.json holds the token: %s", b)
	}
}

func TestDebouncedSaveFiresOnceForFiveSteps(t *testing.T) {
	dir := configDir(t)
	e := engine(t, dir, nil, nil)
	for i := 1; i <= 5; i++ {
		out := e.Apply(config.Patch{Path: config.PathKeysTimeoutLen, Value: strconv.Itoa(1000 + 100*i)})
		if out.Cmd == nil {
			t.Fatalf("step %d armed no save", i)
		}
	}
	saves := 0
	for rev := uint64(1); rev <= 5; rev++ {
		out := e.Handle(saveDue{rev: rev})
		if out.Cmd == nil {
			continue
		}
		saves++
		e.Handle(out.Cmd().(saveDone))
	}
	if saves != 1 || e.SaveCount() != 5 {
		t.Fatalf("%d saves, saved rev %d", saves, e.SaveCount())
	}
	if out := e.Flush(); out.Cmd != nil || len(out.Events) != 0 {
		t.Fatal("flush after the debounced save did more work")
	}
	b, err := os.ReadFile(filepath.Join(dir, config.FileName))
	if err != nil || !strings.Contains(string(b), "1500") {
		t.Fatalf("config.json %q %v", b, err)
	}
}

func TestFlushSavesAPendingChangeAtOnce(t *testing.T) {
	dir := configDir(t)
	e := engine(t, dir, nil, nil)
	e.Apply(config.Patch{Path: config.PathPollingProfile, Value: "saver"})
	e.Flush()
	if b, err := os.ReadFile(filepath.Join(dir, config.FileName)); err != nil || !strings.Contains(string(b), "saver") {
		t.Fatalf("flush did not save: %q %v", b, err)
	}
	if out := e.Handle(saveDue{rev: 1}); out.Cmd != nil {
		t.Fatal("the debounced tick saved again after the flush")
	}
}

func TestApplyWithoutChangeArmsNothing(t *testing.T) {
	e := engine(t, configDir(t), nil, nil)
	if out := e.Apply(config.Patch{Path: config.PathThemeMode, Value: "system"}); out.Cmd != nil || len(out.Events) != 0 {
		t.Fatalf("no-op apply: %+v", out)
	}
	out := e.Apply(config.Patch{Path: config.PathThemeMode, Value: "plaid"})
	if n, ok := eventOf[event.Notice](out); !ok || n.Key != event.NoticeInvalid {
		t.Fatalf("invalid value: %+v", out)
	}
	if _, ok := tea.Msg(saveDue{}).(svc.Addressed); !ok {
		t.Fatal("saveDue is not addressed")
	}
}

func TestEmptyVersionPatchReannouncesTheConfig(t *testing.T) {
	e := engine(t, configDir(t), nil, nil)
	out := e.Apply(config.Patch{Path: config.PathVersion})
	if ch, ok := eventOf[event.ConfigChanged](out); !ok || ch.Eff != e.Effective() || ch.Areas != 0 {
		t.Fatalf("announce: %+v", out)
	}
	if _, ok := eventOf[event.TokenChanged](out); !ok || out.Cmd != nil {
		t.Fatalf("announce: %+v", out)
	}
}

func TestSECFS20_StorefrontChangeBuildsANewBackend(t *testing.T) {
	var opts []map[string]string
	d := backend.Descriptor{Kind: "cider", Name: "Cider", Open: func(ctx context.Context, o map[string]string, env backend.Env) (backend.Backend, error) {
		opts = append(opts, o)
		return &stub{id: len(opts)}, nil
	}}
	e := engine(t, configDir(t), nil, nil, d)
	out := e.Apply(config.Patch{Path: config.PathCiderStorefront, Value: "jp"})
	if out.Cmd == nil {
		t.Fatal("storefront change armed nothing")
	}
	if _, ok := eventOf[event.TokenChanged](out); ok {
		t.Fatal("storefront change re-announced the token")
	}
	runAll(t, e, out.Cmd)
	if len(opts) != 1 || opts[0]["storefront"] != "jp" {
		t.Fatalf("backend options %v", opts)
	}
}

func runAll(t *testing.T, e *Engine, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range m {
			runAll(t, e, c)
		}
	case backendReady:
		e.Handle(m)
	}
}
