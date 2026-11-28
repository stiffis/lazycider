package text

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/rivo/uniseg"

	core "github.com/stiffis/lazycider/internal/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

func clusters(s string) []string {
	var out []string
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		out = append(out, g.Str())
	}
	return out
}

func clusterPrefix(t *testing.T, in, out string) {
	t.Helper()
	body := strings.TrimRight(strings.TrimSuffix(strings.TrimRight(out, " "), ellipsis), " ")
	src := clusters(core.Sanitize(in))
	got := clusters(body)
	if len(got) > len(src) {
		t.Fatalf("%q: output has more clusters than the input", in)
	}
	for i := range got {
		if got[i] != src[i] {
			t.Fatalf("%q: cluster %d is %q, want %q (cut inside a grapheme)", in, i, got[i], src[i])
		}
	}
}

func TestTERM04_EmojiColumnsAligned(t *testing.T) {
	titles := []string{
		"Plain title",
		"Heart ❤️ beat",
		"\U0001F1EF\U0001F1F5 Tokyo flag",
		"Family \U0001F468‍\U0001F469‍\U0001F467 song",
		"東京事変 教育",
		"tab\there and\ttwice",
		"aaaaaaaaaaaaaaaaa\U0001F468‍\U0001F469‍\U0001F467\U0001F468‍\U0001F469‍\U0001F467",
		"aaaaaaaaaaaaaaaaaa❤️❤️",
		"aaaaaaaaaaaaaaaaaaa\U0001F1EF\U0001F1F5",
		"ＶａｐｏｒｗａｖｅＶａｐｏｒｗａｖｅ",
		"é́́́́ combining",
	}
	th := theme.Compile(theme.Spec{Mode: theme.ModeDark}, termenv.ANSI)
	var col int
	for i, title := range titles {
		r := NewRow(nil, 32)
		r.Space(1)
		r.Paint(th, theme.Text, title, 20)
		r.Space(1)
		r.TextRight("3:39", 5)
		line := r.String()
		if w := ansi.StringWidth(line); w != 32 {
			t.Fatalf("%q: row is %d cells", title, w)
		}
		plain := ansi.Strip(line)
		at := ansi.StringWidth(plain[:strings.LastIndex(plain, "3:39")])
		if i == 0 {
			col = at
		} else if at != col {
			t.Fatalf("%q: time column starts at %d, want %d", title, at, col)
		}
		fitted := Fit(title, 20)
		if Width(fitted) != 20 || ansi.StringWidth(fitted) != 20 {
			t.Fatalf("%q: Fit width %d", title, ansi.StringWidth(fitted))
		}
		clusterPrefix(t, title, fitted)
		if strings.ContainsRune(fitted, '\t') {
			t.Fatalf("%q: tab survived", title)
		}
	}
}

func TestTERM04_OneWidthOracle(t *testing.T) {
	for _, s := range []string{"abc", "❤️", "\U0001F1EF\U0001F1F5", "\U0001F468‍\U0001F469‍\U0001F467", "東京", "a\tb"} {
		if Width(s) != ansi.StringWidth(core.Sanitize(s)) {
			t.Errorf("%q: Width %d, oracle %d", s, Width(s), ansi.StringWidth(core.Sanitize(s)))
		}
	}
	if Width("❤️") != 2 || Width("\U0001F1EF\U0001F1F5") != 2 || Width("\U0001F468‍\U0001F469‍\U0001F467") != 2 {
		t.Fatal("VS16, flags and ZWJ sequences are one wide cluster")
	}
}

func TestRES05_FitCutsHugeInputBeforeSanitizing(t *testing.T) {
	huge := strings.Repeat("\x1b[31mé", 1<<20)
	if got := Fit(huge, 10); Width(got) != 10 || strings.ContainsRune(got, 0x1b) {
		t.Fatalf("Fit = %q", got)
	}
	n := testing.AllocsPerRun(5, func() { _ = Fit(huge, 10) })
	if n > 8 {
		t.Fatalf("Fit on 8 MB allocates %v times", n)
	}
}

func TestTERM04_WidthSkipsOnlySGR(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
	}{
		{"\x1b[1;38;2;1;2;3m東京\x1b[0m ab", 7},
		{"\x1b[31m", 0},
		{"\x1b[2Jx", 4},
		{"\x1b]52;c;SGVsbG8=\x07ok", 16},
		{"\x1b[", 1},
		{"a\x1b[0m\x1b[90m❤️\x1b[0m", 3},
	} {
		if got := Width(tc.in); got != tc.want {
			t.Errorf("Width(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
