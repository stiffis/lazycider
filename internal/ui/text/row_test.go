package text

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/ui/theme"
)

func TestRowIsExactWidth(t *testing.T) {
	th := theme.Compile(theme.Spec{Mode: theme.ModeDark}, termenv.ANSI)
	r := NewRow(nil, 12)
	r.Space(1)
	r.Paint(th, theme.Accent, "Tokyo Jihen", 6)
	r.Text("x", 2)
	r.PaintRight(th, theme.TextMuted, "3:39", 10)
	got := r.String()
	if ansi.StringWidth(got) != 12 || ansi.Strip(got) != " Tokyo…x 3:…" {
		t.Fatalf("row = %q (%q)", got, ansi.Strip(got))
	}
	r = NewRow(nil, 6)
	r.Styled(th.Paint(theme.Accent, "ab"), 2)
	r.Styled("toolong", 7)
	if ansi.Strip(r.String()) != "ab    " {
		t.Fatalf("styled overflow kept: %q", r.String())
	}
}

func TestRowASCIIDoesNotAllocate(t *testing.T) {
	th := theme.Compile(theme.Spec{Mode: theme.ModeDark}, termenv.ANSI)
	buf := make([]byte, 0, 256)
	n := testing.AllocsPerRun(100, func() {
		r := NewRow(buf, 40)
		r.Space(1)
		r.Paint(th, theme.Text, "Lemon", 20)
		r.TextRight("3:39", 5)
		buf = r.Bytes()
	})
	if n != 0 {
		t.Fatalf("row allocates %v", n)
	}
}

func TestFitRightAlignsAndTruncates(t *testing.T) {
	if got := string(appendFitRight(nil, "42", 5)); got != "   42" {
		t.Fatalf("%q", got)
	}
	if got := string(appendFitRight(nil, "東京事変", 5)); ansi.StringWidth(got) != 5 {
		t.Fatalf("%q", got)
	}
}
