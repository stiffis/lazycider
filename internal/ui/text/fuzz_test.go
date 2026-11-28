package text

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func FuzzFit(f *testing.F) {
	for _, s := range []string{"", "abc", "\x1b[2J", "東京", "❤️", "a\tb", "\U0001F1EF\U0001F1F5", "é́́́"} {
		f.Add(s, 8)
	}
	f.Fuzz(func(t *testing.T, s string, w int) {
		w = ((w % 200) + 200) % 200
		got := Fit(s, w)
		if ansi.StringWidth(got) != w || Width(got) != w {
			t.Fatalf("Fit(%q, %d) = %q is %d cells", s, w, got, ansi.StringWidth(got))
		}
		if strings.ContainsAny(got, "\x1b\x07\t\n\r\x7f") {
			t.Fatalf("Fit(%q, %d) kept a control: %q", s, w, got)
		}
		if tr := Truncate(s, w); ansi.StringWidth(tr) > w {
			t.Fatalf("Truncate(%q, %d) = %q is wider", s, w, tr)
		}
		b := appendFit(nil, s, w)
		if ansi.StringWidth(string(b)) != w {
			t.Fatalf("AppendFit(%q, %d) = %q", s, w, b)
		}
	})
}
