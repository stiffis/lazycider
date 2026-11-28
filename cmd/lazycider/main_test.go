package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/term/probe"
)

const sentinel = "SENTINEL-cmd-token-5c1d"

func isolated(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"} {
		dir := filepath.Join(root, strings.ToLower(k))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(k, dir)
	}
	for _, k := range []string{"CIDER_API_TOKEN", "CIDER_API_TOKEN_FILE", "CIDER_API_TOKEN_HEADER", "CIDER_API_BASE", "CIDER_STOREFRONT",
		"LAZYCIDER_BACKEND", "LAZYCIDER_LANG", "LAZYCIDER_THEME", "LAZYCIDER_THEME_FAMILY", "LAZYCIDER_POLLING", "LAZYCIDER_ARTWORK", "MPD_HOST"} {
		t.Setenv(k, "")
	}
	t.Setenv("LAZYCIDER_TERM_PROBE", "off")
	return filepath.Join(root, "xdg_config_home", "lazycider")
}

func writeSecrets(t *testing.T, dir, origin, mode string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, secret.DirName), 0o700); err != nil {
		t.Fatal(err)
	}
	perm := os.FileMode(0o600)
	if mode == "exposed" {
		perm = 0o644
	}
	body := `{"origin":"` + origin + `","token":"` + sentinel + `"}`
	path := filepath.Join(dir, secret.DirName, secret.TokenFile)
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, perm); err != nil {
		t.Fatal(err)
	}
}

type tokenSpy struct {
	mu    sync.Mutex
	seen  []string
	calls int
}

func (s *tokenSpy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.calls++
	for _, h := range []string{"apptoken", "apitoken", "Authorization"} {
		if v := r.Header.Get(h); v != "" {
			s.seen = append(s.seen, h+"="+v)
		}
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok","info":{}}`))
}

func composeFor(t *testing.T) (backend.Backend, stores) {
	t.Helper()
	s := loadStores(os.Getenv)
	d, err := compose(context.Background(), os.Getenv, s, probe.Result{Dark: true}, termenv.Ascii, clock.Real{})
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	t.Cleanup(func() { _ = d.Backend.Close() })
	if d.Config == nil || d.Store == nil || d.Secrets == nil || d.Lyrics == nil || d.Image == nil || len(d.Backends) == 0 {
		t.Fatalf("incomplete deps: %+v", d)
	}
	return d.Backend, s
}

func TestComposeOpensTheConfiguredBackendWithoutTheNetwork(t *testing.T) {
	isolated(t)
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("compose reached the network: %s", r.URL)
		return nil, http.ErrUseLastResponse
	})
	b, s := composeFor(t)
	if b.Info().Kind != "cider" || s.eff.Backend.Kind != "cider" {
		t.Fatalf("backend %+v", b.Info())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNET05_ComposedBackendSendsNoTokenToAnotherOrigin(t *testing.T) {
	dir := isolated(t)
	spy := &tokenSpy{}
	srv := httptest.NewServer(spy)
	t.Cleanup(srv.Close)
	writeSecrets(t, dir, "http://localhost:10767", "private")
	t.Setenv("CIDER_API_BASE", srv.URL)
	b, s := composeFor(t)
	if s.secrets.Source() != secret.SourceFile {
		t.Fatalf("secrets file not loaded: %v", s.secrets.Problems())
	}
	_, _ = b.Facets().Player.Status(context.Background(), backend.StatusRequest{})
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if spy.calls == 0 {
		t.Fatal("the backend never reached the test server")
	}
	if len(spy.seen) != 0 {
		t.Fatalf("token sent to a different origin: %v", spy.seen)
	}
}

func TestNET05_ComposedBackendSendsTheTokenToItsOrigin(t *testing.T) {
	dir := isolated(t)
	spy := &tokenSpy{}
	srv := httptest.NewServer(spy)
	t.Cleanup(srv.Close)
	writeSecrets(t, dir, srv.URL, "private")
	t.Setenv("CIDER_API_BASE", srv.URL)
	b, _ := composeFor(t)
	_, _ = b.Facets().Player.Status(context.Background(), backend.StatusRequest{})
	spy.mu.Lock()
	defer spy.mu.Unlock()
	if len(spy.seen) == 0 || !strings.Contains(strings.Join(spy.seen, ","), sentinel) {
		t.Fatalf("bound origin did not get the token: %v (calls %d)", spy.seen, spy.calls)
	}
}

func TestREQ03FS_ExposedTokenFileWarnsAfterExit(t *testing.T) {
	dir := isolated(t)
	writeSecrets(t, dir, "http://localhost:10767", "exposed")
	s := session{stores: loadStores(os.Getenv)}
	var out strings.Builder
	warnings(&out, s)
	if out.String() != exposedWarning || strings.Contains(out.String(), sentinel) {
		t.Fatalf("warning %q", out.String())
	}
	fi, err := os.Stat(filepath.Join(dir, secret.DirName, secret.TokenFile))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("token file not tightened: %v %v", fi.Mode(), err)
	}
}

func TestFinishTurnsSchemeReportsOffOnlyOnATerminal(t *testing.T) {
	isolated(t)
	var tty, pipe strings.Builder
	finish(&tty, session{}, true)
	finish(&pipe, session{}, false)
	if !strings.Contains(tty.String(), schemeReportsOff) || pipe.Len() != 0 {
		t.Fatalf("tty %q pipe %q", tty.String(), pipe.String())
	}
}
