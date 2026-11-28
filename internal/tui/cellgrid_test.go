package tui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

type cellStyle struct {
	fg, bg    string
	bold      bool
	faint     bool
	italic    bool
	underline bool
	reverse   bool
}

type cell struct {
	text  string
	width int
	style cellStyle
}

type cellGrid [][]cell

func sgrColor(p ansi.Params, i int, base string) (string, int) {
	mode, _, _ := p.Param(i+1, -1)
	switch mode {
	case 5:
		n, _, _ := p.Param(i+2, 0)
		return "256:" + strconv.Itoa(n), i + 2
	case 2:
		r, _, _ := p.Param(i+2, 0)
		g, _, _ := p.Param(i+3, 0)
		b, _, _ := p.Param(i+4, 0)
		return fmt.Sprintf("rgb:%d/%d/%d", r, g, b), i + 4
	}
	return base, i + 1
}

func applySGR(st *cellStyle, p ansi.Params) {
	if len(p) == 0 {
		*st = cellStyle{}
		return
	}
	for i := 0; i < len(p); i++ {
		v, _, _ := p.Param(i, 0)
		switch {
		case v == 0:
			*st = cellStyle{}
		case v == 1:
			st.bold = true
		case v == 2:
			st.faint = true
		case v == 3:
			st.italic = true
		case v == 4:
			st.underline = true
		case v == 7:
			st.reverse = true
		case v == 22:
			st.bold, st.faint = false, false
		case v == 23:
			st.italic = false
		case v == 24:
			st.underline = false
		case v == 27:
			st.reverse = false
		case v >= 30 && v <= 37:
			st.fg = "16:" + strconv.Itoa(v-30)
		case v >= 90 && v <= 97:
			st.fg = "16:" + strconv.Itoa(v-90+8)
		case v == 38:
			st.fg, i = sgrColor(p, i, st.fg)
		case v == 39:
			st.fg = ""
		case v >= 40 && v <= 47:
			st.bg = "16:" + strconv.Itoa(v-40)
		case v >= 100 && v <= 107:
			st.bg = "16:" + strconv.Itoa(v-100+8)
		case v == 48:
			st.bg, i = sgrColor(p, i, st.bg)
		case v == 49:
			st.bg = ""
		}
	}
}

func decodeCells(s string) (cellGrid, error) {
	grid := cellGrid{nil}
	var st cellStyle
	var state byte
	p := ansi.NewParser()
	for i := 0; i < len(s); {
		seq, width, n, next := ansi.DecodeSequence(s[i:], state, p)
		if n <= 0 {
			return nil, fmt.Errorf("decoder stalled at byte %d", i)
		}
		state = next
		switch {
		case seq == "\n":
			grid = append(grid, nil)
		case ansi.HasCsiPrefix(seq):
			cmd := ansi.Cmd(p.Command())
			switch cmd.Final() {
			case 'm':
				applySGR(&st, p.Params())
			case 'K':
			default:
				return nil, fmt.Errorf("unexpected CSI %q at byte %d", seq, i)
			}
		case ansi.HasEscPrefix(seq) || ansi.HasOscPrefix(seq) || ansi.HasDcsPrefix(seq) || ansi.HasApcPrefix(seq):
			return nil, fmt.Errorf("unexpected escape %q at byte %d", seq, i)
		default:
			row := len(grid) - 1
			grid[row] = append(grid[row], cell{text: seq, width: width, style: st})
		}
		i += n
	}
	return grid, nil
}

func diffCellGrids(want, got cellGrid) string {
	if len(want) != len(got) {
		return fmt.Sprintf("row count %d != %d", len(want), len(got))
	}
	for r := range want {
		if len(want[r]) != len(got[r]) {
			return fmt.Sprintf("row %d: %d cells != %d cells", r+1, len(want[r]), len(got[r]))
		}
		for c := range want[r] {
			if want[r][c] != got[r][c] {
				return fmt.Sprintf("row %d cell %d: want %+v, got %+v", r+1, c+1, want[r][c], got[r][c])
			}
		}
	}
	return ""
}

func sameCellGrid(want, got string) (bool, string) {
	wg, err := decodeCells(want)
	if err != nil {
		return false, "golden: " + err.Error()
	}
	gg, err := decodeCells(got)
	if err != nil {
		return false, "output: " + err.Error()
	}
	if d := diffCellGrids(wg, gg); d != "" {
		return false, d
	}
	return true, ""
}

func TestCellGridIgnoresSGREncoding(t *testing.T) {
	for _, tc := range [][2]string{
		{"\x1b[1;38;5;214mab\x1b[0m", "\x1b[1m\x1b[38;5;214ma\x1b[38;5;214mb\x1b[m"},
		{"\x1b[40m\x1b[40mx\x1b[0m\x1b[0m", "\x1b[40mx\x1b[0m"},
		{"\x1b[1;2mx\x1b[22my", "\x1b[2;1mx\x1b[0my"},
		{"東京\nab", "東京\nab"},
	} {
		if ok, d := sameCellGrid(tc[0], tc[1]); !ok {
			t.Errorf("%q vs %q: %s", tc[0], tc[1], d)
		}
	}
}

func TestCellGridSeesStyleChanges(t *testing.T) {
	for _, tc := range [][2]string{
		{"\x1b[1mx", "x"},
		{"\x1b[38;5;214mx", "\x1b[38;5;215mx"},
		{"\x1b[40mx", "\x1b[100mx"},
		{"\x1b[7mx", "\x1b[4mx"},
		{"ab", "a b"},
		{"a\nb", "ab"},
		{"\x1b[48;2;1;2;3mx", "\x1b[48;2;1;2;4mx"},
	} {
		if ok, _ := sameCellGrid(tc[0], tc[1]); ok {
			t.Errorf("%q and %q decode to the same grid", tc[0], tc[1])
		}
	}
	if ok, _ := sameCellGrid("x", "\x1b]52;c;AA\x07x"); ok {
		t.Error("an OSC sequence decoded as plain text")
	}
}

func (g cellGrid) text() string {
	var b strings.Builder
	for r, row := range g {
		if r > 0 {
			b.WriteByte('\n')
		}
		for _, c := range row {
			b.WriteString(c.text)
		}
	}
	return b.String()
}

func TestGoldenFilesDecodeToCellGrids(t *testing.T) {
	for _, v := range variants {
		paths, err := filepath.Glob(filepath.Join(v.goldenDir, "*.golden"))
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) == 0 && !*update {
			t.Errorf("%s has no golden files", v.goldenDir)
		}
		for _, p := range paths {
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			g, err := decodeCells(string(raw))
			if err != nil {
				t.Errorf("%s: %v", p, err)
				continue
			}
			if g.text() != ansi.Strip(string(raw)) {
				t.Errorf("%s: cell grid text differs from the stripped golden", p)
			}
		}
	}
}

type recordTB struct {
	testing.TB
	failed bool
	logs   []string
}

func (r *recordTB) Helper() {}
func (r *recordTB) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}
func (r *recordTB) Errorf(format string, args ...any) { r.failed = true }
func (r *recordTB) Fatalf(format string, args ...any) {
	r.failed = true
	runtime.Goexit()
}

func compareInto(t *testing.T, v *variant, name, raw string) *recordTB {
	t.Helper()
	r := &recordTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		compareGolden(r, v, name, raw)
	}()
	<-done
	return r
}

func TestGoldenFallbackAcceptsSGROnlyDrift(t *testing.T) {
	v := &variant{name: "grid", goldenDir: t.TempDir(), goldenTest: "TestGrid"}
	want := "=== frame 1: x ===\n\x1b[40m\x1b[40m\x1b[1mab\x1b[0m\x1b[0m\n"
	if err := os.WriteFile(filepath.Join(v.goldenDir, "g.golden"), []byte(want), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.goldenDir, "g.txt"), []byte(ansi.Strip(want)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := compareInto(t, v, "g", "=== frame 1: x ===\n\x1b[1;40mab\x1b[m\n")
	if r.failed || len(r.logs) != 1 || !strings.Contains(r.logs[0], "SGR-only drift") {
		t.Fatalf("SGR-only drift was not accepted: failed=%v logs=%q", r.failed, r.logs)
	}
	if r := compareInto(t, v, "g", "=== frame 1: x ===\n\x1b[2;40mab\x1b[m\n"); !r.failed {
		t.Fatal("a real style change passed the grid fallback")
	}
	if r := compareInto(t, v, "g", "=== frame 1: x ===\n\x1b[1;40mac\x1b[m\n"); !r.failed {
		t.Fatal("a text change passed the grid fallback")
	}
	if r := compareInto(t, v, "g", want); r.failed || len(r.logs) != 0 {
		t.Fatalf("an identical frame did not pass silently: %q", r.logs)
	}
}
