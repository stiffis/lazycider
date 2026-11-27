package tui_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var update = flag.Bool("update", false, "rewrite golden snapshots in testdata/golden")

type step struct {
	label   string
	actions []string
	frame   bool
}

type scenario struct {
	name  string
	steps []step
}

var goldenSizes = [][2]int{{60, 12}, {80, 24}, {120, 40}, {200, 60}}

var scenarios = []scenario{
	{"startup", []step{
		{label: "playlists loaded", frame: true},
	}},
	{"playlist_open", []step{
		{label: "playlist opened, PLAY selected", actions: []string{"open"}, frame: true},
	}},
	{"selection", []step{
		{actions: []string{"open"}},
		{label: "j j j", actions: []string{"down", "down", "down"}, frame: true},
		{label: "G", actions: []string{"bottom"}, frame: true},
		{label: "gg", actions: []string{"top"}, frame: true},
	}},
	{"search", []step{
		{label: "search mode", actions: []string{"search"}, frame: true},
		{label: "query typed", actions: []string{"type:tokyo"}, frame: true},
		{label: "grouped results", actions: []string{"submit"}, frame: true},
	}},
	{"album_detail", []step{
		{actions: []string{"search", "type:tokyo", "submit"}},
		{label: "album detail", actions: []string{"down", "down", "down", "down", "down", "down", "down", "down", "down", "open"}, frame: true},
	}},
	{"lyrics_synced", []step{
		{actions: []string{"open"}},
		{label: "synced lyrics at fixed position", actions: []string{"lyrics"}, frame: true},
	}},
	{"queue", []step{
		{label: "queue focused, second row selected", actions: []string{"focus-right", "focus-right", "down"}, frame: true},
	}},
	{"command", []step{
		{label: "colon", actions: []string{"command"}, frame: true},
		{label: "colon q", actions: []string{"type:q"}, frame: true},
	}},
}

func scenarioByName(name string) scenario {
	for _, sc := range scenarios {
		if sc.name == name {
			return sc
		}
	}
	panic("unknown scenario " + name)
}

func playScenario(tb testing.TB, be *backend, sc scenario, w, h int, frame func(label, view string)) *session {
	tb.Helper()
	s := newSession(tb, be)
	s.boot(w, h)
	for _, st := range sc.steps {
		for _, a := range st.actions {
			s.do(a)
		}
		if st.frame && frame != nil {
			frame(st.label, s.view())
		}
	}
	if len(s.stalled) > 0 {
		tb.Fatalf("commands blocked longer than %s and were not recognised as timers: %v", cmdWatchdog, s.stalled)
	}
	if s.quit {
		tb.Fatalf("scenario %s quit the program", sc.name)
	}
	return s
}

func TestGoldenScenarios(t *testing.T) {
	for _, sc := range scenarios {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			name := goldenName(sc.name, w, h)
			t.Run(name, func(t *testing.T) {
				be := startLoopbackCider(t)
				var out strings.Builder
				n := 0
				playScenario(t, be, sc, w, h, func(label, view string) {
					n++
					if got := lipgloss.Width(view); got > w {
						t.Errorf("frame %q is %d columns wide, terminal has %d", label, got, w)
					}
					if got := lipgloss.Height(view); got > h {
						t.Errorf("frame %q is %d rows tall, terminal has %d", label, got, h)
					}
					if strings.Contains(view, be.host) || strings.Contains(view, "127.0.0.1") {
						t.Errorf("frame %q leaks the test server address", label)
					}
					fmt.Fprintf(&out, "=== frame %d: %s ===\n%s\n", n, label, view)
				})
				compareGolden(t, name, out.String())
			})
		}
	}
}

func goldenName(scenario string, w, h int) string {
	return fmt.Sprintf("%s_%dx%d", scenario, w, h)
}

const goldenDir = "testdata/golden"

const regenerateHint = "go test ./internal/tui -run TestGoldenScenarios -update -count=1"

func TestGoldenFilesMatchScenarios(t *testing.T) {
	expected := make(map[string]bool)
	for _, sc := range scenarios {
		for _, size := range goldenSizes {
			base := goldenName(sc.name, size[0], size[1])
			expected[base+".golden"] = true
			expected[base+".txt"] = true
		}
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		if *update && os.IsNotExist(err) {
			return
		}
		t.Fatal(err)
	}
	var orphans []string
	for _, e := range entries {
		if !expected[e.Name()] {
			orphans = append(orphans, filepath.Join(goldenDir, e.Name()))
		}
	}
	if len(orphans) > 0 {
		t.Errorf("golden files that no scenario produces (renamed or removed scenario or size); delete them by hand:\n  %s", strings.Join(orphans, "\n  "))
	}
}

func compareGolden(t *testing.T, name, raw string) {
	t.Helper()
	rawPath := filepath.Join(goldenDir, name+".golden")
	txtPath := filepath.Join(goldenDir, name+".txt")
	plain := ansi.Strip(raw)
	if *update {
		if err := os.MkdirAll(goldenDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rawPath, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(txtPath, []byte(plain), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(rawPath)
	if err != nil {
		t.Fatalf("missing golden %s (regenerate with: %s): %v", rawPath, regenerateHint, err)
	}
	wantTxt, err := os.ReadFile(txtPath)
	if err != nil {
		t.Fatalf("missing companion %s (regenerate with: %s): %v", txtPath, regenerateHint, err)
	}
	if string(wantTxt) != ansi.Strip(string(want)) {
		t.Errorf("%s is out of sync with %s; regenerate with: %s", txtPath, rawPath, regenerateHint)
	}
	if string(want) == raw {
		return
	}
	wantPlain := ansi.Strip(string(want))
	if wantPlain != plain {
		t.Fatalf("%s: visible text differs from %s\n%s\nIf the change is intended, regenerate with: %s", name, txtPath, describeDiff(wantPlain, plain), regenerateHint)
	}
	t.Fatalf("%s: styling differs from %s (visible text identical)\n%s\nIf the change is intended, regenerate with: %s", name, rawPath, describeDiff(string(want), raw), regenerateHint)
}

const maxReportedDiffs = 8

func describeDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	frame, row, diffs := "(before first frame)", 0, 0
	for i := 0; i < max(len(wl), len(gl)); i++ {
		a, aok := lineAt(wl, i)
		c, cok := lineAt(gl, i)
		header := a
		if !aok {
			header = c
		}
		if strings.HasPrefix(ansi.Strip(header), "=== frame ") {
			frame, row = ansi.Strip(header), 0
		} else {
			row++
		}
		if aok && cok && a == c {
			continue
		}
		diffs++
		if diffs > maxReportedDiffs {
			continue
		}
		col := firstDiffByte(a, c)
		fmt.Fprintf(&b, "%s row %d (file line %d, byte %d):\n  want: %s\n   got: %s\n", frame, row, i+1, col, excerpt(a, aok, col), excerpt(c, cok, col))
	}
	if len(wl) != len(gl) {
		fmt.Fprintf(&b, "golden has %d lines, output has %d\n", len(wl), len(gl))
	}
	if diffs > maxReportedDiffs {
		fmt.Fprintf(&b, "... %d more differing lines not shown\n", diffs-maxReportedDiffs)
	}
	fmt.Fprintf(&b, "%d differing lines in total", diffs)
	return b.String()
}

func lineAt(lines []string, i int) (string, bool) {
	if i < len(lines) {
		return lines[i], true
	}
	return "", false
}

func firstDiffByte(a, b string) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			for i > 0 && !utf8.RuneStart(a[i]) {
				i--
			}
			return i
		}
	}
	return n
}

const excerptRadius = 48

func excerpt(s string, ok bool, at int) string {
	if !ok {
		return "(no such line)"
	}
	lo, hi := max(0, at-excerptRadius), min(len(s), at+excerptRadius)
	for lo > 0 && !utf8.RuneStart(s[lo]) {
		lo--
	}
	for hi < len(s) && !utf8.RuneStart(s[hi]) {
		hi++
	}
	out := fmt.Sprintf("%q", s[lo:hi])
	if lo > 0 {
		out = "…" + out
	}
	if hi < len(s) {
		out += "…"
	}
	return out
}
