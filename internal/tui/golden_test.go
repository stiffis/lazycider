package tui_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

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
		{label: "playlist opened, PLAY selected", actions: []string{"pane-left", "open", "focus-right"}, frame: true},
	}},
	{"selection", []step{
		{actions: []string{"pane-left", "open", "focus-right"}},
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
		{label: "album detail", actions: []string{"down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "open"}, frame: true},
	}},
	{"lyrics_synced", []step{
		{actions: []string{"pane-left", "open", "focus-right"}},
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

var extraScenarios = map[string][]scenario{}

func variantScenarios(v *variant) []scenario {
	return append(append([]scenario(nil), scenarios...), extraScenarios[v.name]...)
}

func playScenario(tb testing.TB, be *backend, sc scenario, w, h int, frame func(label, view string)) *session {
	tb.Helper()
	return playVariant(tb, be, v2, sc, w, h, frame)
}

func playVariant(tb testing.TB, be *backend, v *variant, sc scenario, w, h int, frame func(label, view string)) *session {
	tb.Helper()
	s := newVariantSession(tb, be, v)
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

func frameLines(view string) []string {
	if view == "" {
		return nil
	}
	return strings.Split(view, "\n")
}

func frameFits(view string, w, h int) error {
	lines := frameLines(view)
	if len(lines) > max(h, 0) {
		return fmt.Errorf("%d rows, terminal has %d", len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got > max(w, 0) {
			return fmt.Errorf("row %d is %d columns, terminal has %d", i+1, got, w)
		}
	}
	return nil
}

func frameExact(view string, w, h int) error {
	lines := frameLines(view)
	if len(lines) != h {
		return fmt.Errorf("%d rows, want exactly %d", len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			return fmt.Errorf("row %d is %d columns, want exactly %d", i+1, got, w)
		}
	}
	return nil
}

func TestGoldenScenarios(t *testing.T) {
	v := *v2
	v.goldenTest = "TestGoldenScenarios"
	runGoldens(t, &v)
}

func runGoldens(t *testing.T, v *variant) {
	for _, sc := range variantScenarios(v) {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			name := goldenName(sc.name, w, h)
			t.Run(name, func(t *testing.T) {
				be := startLoopbackCider(t)
				var out strings.Builder
				n := 0
				playVariant(t, be, v, sc, w, h, func(label, view string) {
					n++
					if err := frameExact(view, w, h); err != nil {
						t.Errorf("frame %q: %v", label, err)
					}
					if strings.Contains(view, be.host) || strings.Contains(view, "127.0.0.1") {
						t.Errorf("frame %q leaks the test server address", label)
					}
					fmt.Fprintf(&out, "=== frame %d: %s ===\n%s\n", n, label, view)
				})
				compareGolden(t, v, name, out.String())
			})
		}
	}
}

func goldenName(scenario string, w, h int) string {
	return fmt.Sprintf("%s_%dx%d", scenario, w, h)
}

func regenerateHint(v *variant) string {
	return fmt.Sprintf("go test ./internal/tui -run %s -update -count=1", v.goldenTest)
}

func TestGoldenFilesMatchScenarios(t *testing.T) {
	for _, v := range variants {
		expected := make(map[string]bool)
		for _, sc := range variantScenarios(v) {
			for _, size := range goldenSizes {
				base := goldenName(sc.name, size[0], size[1])
				expected[base+".golden"] = true
				expected[base+".txt"] = true
			}
		}
		entries, err := os.ReadDir(v.goldenDir)
		if err != nil {
			if *update && os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		var orphans []string
		for _, cs := range contentScenarios {
			addGoldenNames(expected, cs.name)
		}
		for _, sc := range chromeScenarios {
			addGoldenNames(expected, sc.name)
		}
		for _, sc := range inputScenarios {
			addGoldenNames(expected, sc.name)
		}
		for _, sc := range settingsCases {
			addGoldenNames(expected, sc.name)
		}
		addGoldenNames(expected, "boot")
		for _, e := range entries {
			if !expected[e.Name()] {
				orphans = append(orphans, filepath.Join(v.goldenDir, e.Name()))
			}
		}
		if len(orphans) > 0 {
			t.Errorf("golden files that no %s scenario produces (renamed or removed scenario or size); delete them by hand:\n  %s", v.name, strings.Join(orphans, "\n  "))
		}
	}
}

func compareGolden(t testing.TB, v *variant, name, raw string) {
	t.Helper()
	rawPath := filepath.Join(v.goldenDir, name+".golden")
	txtPath := filepath.Join(v.goldenDir, name+".txt")
	plain := ansi.Strip(raw)
	hint := regenerateHint(v)
	if *update {
		if err := os.MkdirAll(v.goldenDir, 0o755); err != nil {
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
		t.Fatalf("missing golden %s (regenerate with: %s): %v", rawPath, hint, err)
	}
	wantTxt, err := os.ReadFile(txtPath)
	if err != nil {
		t.Fatalf("missing companion %s (regenerate with: %s): %v", txtPath, hint, err)
	}
	if string(wantTxt) != ansi.Strip(string(want)) {
		t.Errorf("%s is out of sync with %s; regenerate with: %s", txtPath, rawPath, hint)
	}
	if string(want) == raw {
		return
	}
	wantPlain := ansi.Strip(string(want))
	if wantPlain != plain {
		t.Fatalf("%s: visible text differs from %s\n%s\nIf the change is intended, regenerate with: %s", name, txtPath, describeDiff(wantPlain, plain), hint)
	}
	same, why := sameCellGrid(string(want), raw)
	if same {
		t.Logf("%s: SGR-only drift against %s (cell grid identical)", name, rawPath)
		return
	}
	t.Fatalf("%s: styling differs from %s (visible text identical; %s)\n%s\nIf the change is intended, regenerate with: %s", name, rawPath, why, describeDiff(string(want), raw), hint)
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

func addGoldenNames(expected map[string]bool, sc string) {
	for _, size := range goldenSizes {
		base := goldenName(sc, size[0], size[1])
		expected[base+".golden"], expected[base+".txt"] = true, true
	}
}
