package cider

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var errNetworkDisabled = errors.New("network disabled in tests")

type blockedTransport struct{}

func (blockedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		_ = r.Body.Close()
	}
	return nil, errNetworkDisabled
}

var (
	liveEnv       = map[string]string{}
	liveTransport = http.DefaultTransport
)

func TestMain(m *testing.M) {
	for _, k := range []string{"CIDER_API_BASE", "CIDER_API_TOKEN", "CIDER_API_TOKEN_HEADER"} {
		if v, ok := os.LookupEnv(k); ok {
			liveEnv[k] = v
		}
	}
	os.Exit(runIsolated(m, blockedTransport{}))
}

func useLiveEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("CIDER_API_BASE", "")
	for k, v := range liveEnv {
		t.Setenv(k, v)
	}
	old := http.DefaultTransport
	http.DefaultTransport = liveTransport
	t.Cleanup(func() { http.DefaultTransport = old })
}

var (
	testRoot        string
	realHomeTargets []string
)

type homeMark struct {
	path   string
	exists bool
	mtime  time.Time
	size   int64
}

func realHomePaths() []string { return realHomeTargets }

func markOf(path string) homeMark {
	fi, err := os.Lstat(path)
	if err != nil {
		return homeMark{path: path}
	}
	return homeMark{path: path, exists: true, mtime: fi.ModTime(), size: fi.Size()}
}

func realHomeMarks() []homeMark {
	paths := realHomePaths()
	out := make([]homeMark, 0, len(paths))
	for _, p := range paths {
		out = append(out, markOf(p))
	}
	return out
}

func changedHomeMarks(before []homeMark) []string {
	var changed []string
	for _, b := range before {
		if markOf(b.path) != b {
			changed = append(changed, b.path)
		}
	}
	return changed
}

func recordRealHome() {
	seen := map[string]bool{}
	add := func(dir string, elem ...string) {
		if dir == "" || !filepath.IsAbs(dir) {
			return
		}
		p := filepath.Join(append([]string{dir, "lazycider"}, elem...)...)
		if !seen[p] {
			seen[p] = true
			realHomeTargets = append(realHomeTargets, p)
		}
	}
	if home := os.Getenv("HOME"); home != "" {
		add(filepath.Join(home, ".config"), "state.json")
		add(filepath.Join(home, ".cache"), "artwork")
	}
	add(os.Getenv("XDG_CONFIG_HOME"), "state.json")
	add(os.Getenv("XDG_CACHE_HOME"), "artwork")
}

func isolate() error {
	recordRealHome()
	root, err := os.MkdirTemp("", "lazycider-test-")
	if err != nil {
		return err
	}
	testRoot = root
	for _, kv := range [][2]string{{"HOME", "home"}, {"XDG_CONFIG_HOME", "config"}, {"XDG_CACHE_HOME", "cache"}, {"XDG_RUNTIME_DIR", "runtime"}} {
		dir := filepath.Join(root, kv[1])
		if err := os.Mkdir(dir, 0o700); err != nil {
			return err
		}
		if err := os.Setenv(kv[0], dir); err != nil {
			return err
		}
	}
	for _, k := range []string{"CIDER_API_TOKEN", "CIDER_API_TOKEN_FILE", "CIDER_API_TOKEN_HEADER", "MPD_HOST"} {
		if err := os.Unsetenv(k); err != nil {
			return err
		}
	}
	return os.Setenv("CIDER_API_BASE", "http://cider.invalid")
}

func runIsolated(m *testing.M, guard http.RoundTripper) int {
	err := isolate()
	if testRoot != "" {
		defer os.RemoveAll(testRoot)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "test isolation:", err)
		return 1
	}
	if guard != nil {
		http.DefaultTransport = guard
	}
	before := realHomeMarks()
	code := m.Run()
	if changed := changedHomeMarks(before); len(changed) > 0 {
		fmt.Fprintln(os.Stderr, "tests changed files under the real HOME:", changed)
		code = 1
	}
	return code
}

func TestFS11_EnvironmentPointsIntoTheTestRoot(t *testing.T) {
	if testRoot == "" {
		t.Fatal("TestMain did not isolate the package")
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"} {
		if v := os.Getenv(k); !strings.HasPrefix(v, testRoot+string(filepath.Separator)) {
			t.Errorf("%s=%q is outside the test root %q", k, v, testRoot)
		}
	}
	for _, p := range realHomePaths() {
		if strings.HasPrefix(p, testRoot) {
			t.Errorf("real HOME path %q points into the test root", p)
		}
	}
	probe := filepath.Join(t.TempDir(), "probe")
	before := []homeMark{markOf(probe)}
	if err := os.WriteFile(probe, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if len(changedHomeMarks(before)) != 1 {
		t.Fatal("home marks do not notice a new file")
	}
}

func TestNET17_CiderEnvironmentIsNeutralised(t *testing.T) {
	for _, k := range []string{"CIDER_API_TOKEN", "CIDER_API_TOKEN_FILE", "CIDER_API_TOKEN_HEADER", "MPD_HOST"} {
		if _, set := os.LookupEnv(k); set {
			t.Errorf("%s is still set", k)
		}
	}
	if got := os.Getenv("CIDER_API_BASE"); got != "http://cider.invalid" {
		t.Errorf("CIDER_API_BASE=%q", got)
	}
}

func TestNET17_NewFromEnvCannotReachTheDeveloperCider(t *testing.T) {
	c := NewFromEnv()
	if c.base.Host != "cider.invalid" || c.auth.Cred.Value.IsSet() {
		t.Fatalf("client uses %s with token=%v", c.base, c.auth.Cred.Value.IsSet())
	}
	if _, _, err := c.doGET("/api/v1/playback/active"); !errors.Is(err, errNetworkDisabled) {
		t.Fatalf("request escaped the guard: %v", err)
	}
}
