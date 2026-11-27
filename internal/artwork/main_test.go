package artwork

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) { os.Exit(runIsolated(m, nil)) }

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

func TestFS11_ArtworkCacheLivesInTheTestRoot(t *testing.T) {
	dir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dir, testRoot+string(filepath.Separator)) {
		t.Fatalf("cache dir %q is outside the test root", dir)
	}
}
