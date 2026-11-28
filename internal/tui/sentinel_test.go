package tui_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stiffis/lazycider/internal/backend/cider"
)

const sentinelToken = "SENTINEL-7f3a9c"

type logTB struct {
	testing.TB
	mu    sync.Mutex
	lines []string
}

func (l *logTB) record(s string) {
	l.mu.Lock()
	l.lines = append(l.lines, s)
	l.mu.Unlock()
}

func (l *logTB) Log(args ...any) { l.record(fmt.Sprint(args...)); l.TB.Log(args...) }
func (l *logTB) Logf(format string, args ...any) {
	l.record(fmt.Sprintf(format, args...))
	l.TB.Logf(format, args...)
}
func (l *logTB) Error(args ...any) { l.record(fmt.Sprint(args...)); l.TB.Error(args...) }
func (l *logTB) Errorf(format string, args ...any) {
	l.record(fmt.Sprintf(format, args...))
	l.TB.Errorf(format, args...)
}
func (l *logTB) Fatal(args ...any) { l.record(fmt.Sprint(args...)); l.TB.Fatal(args...) }
func (l *logTB) Fatalf(format string, args ...any) {
	l.record(fmt.Sprintf(format, args...))
	l.TB.Fatalf(format, args...)
}
func (l *logTB) Skip(args ...any) { l.record(fmt.Sprint(args...)); l.TB.Skip(args...) }
func (l *logTB) Skipf(format string, args ...any) {
	l.record(fmt.Sprintf(format, args...))
	l.TB.Skipf(format, args...)
}

func (l *logTB) recorded() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

func startSentinelCider(tb testing.TB) *backend {
	tb.Helper()
	be := startLoopbackCider(tb)
	be.fake.token = sentinelToken
	tb.Setenv("CIDER_API_TOKEN", sentinelToken)
	tb.Setenv("CIDER_API_BASE", be.fake.base)
	be.client = cider.NewFromEnv()
	return be
}

func filesContaining(t *testing.T, root, needle string) []string {
	t.Helper()
	if root == "" {
		return nil
	}
	var hits []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), needle) {
			hits = append(hits, path)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return hits
}

func TestNET06_SentinelTokenNeverLeaves(t *testing.T) {
	for _, sc := range scenarios {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			t.Run(goldenName(sc.name, w, h), func(t *testing.T) {
				lt := &logTB{TB: t}
				be := startSentinelCider(lt)
				lt.Logf("client %+v %#v", be.client, be.client)
				var frames []string
				s := playScenario(lt, be, sc, w, h, func(_, view string) { frames = append(frames, view) })
				frames = append(frames, s.view())
				for i, f := range frames {
					if strings.Contains(f, sentinelToken) {
						t.Errorf("frame %d shows the token", i)
					}
				}
				for _, l := range lt.recorded() {
					if strings.Contains(l, sentinelToken) {
						t.Errorf("a test log line carries the token: %q", l)
					}
				}
				for _, dir := range []string{os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_CACHE_HOME")} {
					if hits := filesContaining(t, dir, sentinelToken); len(hits) > 0 {
						t.Errorf("files carry the token: %v", hits)
					}
				}
				counts := be.fake.snapshot()
				if counts["GET /api/v1/playback/now-playing"] == 0 {
					t.Fatal("the fake never served an authorized request")
				}
				for k := range counts {
					if strings.Contains(k, "unauthorized") {
						t.Errorf("the fake refused %s, so the sentinel token was not sent", k)
					}
				}
			})
		}
	}
}

func TestNET06_GoldenFilesNeverCarryASentinel(t *testing.T) {
	if hits := filesContaining(t, filepath.Dir(v1.goldenDir), "SENTINEL-"); len(hits) > 0 {
		t.Fatalf("golden files carry a sentinel: %v", hits)
	}
}

func TestNET03_TokenEchoedInA401BodyNeverReachesTheScreen(t *testing.T) {
	if !net03Typed {
		t.Skip("NET-03: owned by WP1")
	}
	for _, size := range goldenSizes {
		be := startSentinelCider(t)
		be.fake.echoHeaders = true
		s := playScenario(t, be, scenarioByName("startup"), size[0], size[1], func(label, view string) {
			if strings.Contains(view, sentinelToken) {
				t.Errorf("%dx%d frame %q shows the echoed token", size[0], size[1], label)
			}
		})
		if strings.Contains(s.view(), sentinelToken) {
			t.Errorf("%dx%d final frame shows the echoed token", size[0], size[1])
		}
	}
}
