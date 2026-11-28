package theme

import (
	"regexp"
	"strings"
	"testing"

	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/term/probe"
)

func TestTerminalFamilyEmitsOnlyANSISlots(t *testing.T) {
	allowed := regexp.MustCompile(`^\x1b\[((1|2|3|4|7|3[0-7]|9[0-7]|4[0-7]|10[0-7]);?)+m$`)
	for _, m := range []uint8{ModeDark, ModeLight, ModeSystem} {
		th := Compile(Spec{Mode: m}, termenv.TrueColor)
		for r := Role(0); r < RoleCount; r++ {
			if o := th.Open(r); o != "" && !allowed.MatchString(o) {
				t.Errorf("mode %d role %d opens %q", m, r, o)
			}
		}
		if th.Open(Surface) != "" || th.Open(Text) != "" {
			t.Error("Surface and Text must inherit the terminal defaults")
		}
	}
}

func TestPolarityPicksSlots(t *testing.T) {
	d := Compile(Spec{Mode: ModeSystem, Probe: probe.Result{Dark: true, Source: probe.SourceOSC11}}, termenv.ANSI)
	l := Compile(Spec{Mode: ModeSystem, Probe: probe.Result{Dark: false, Source: probe.SourceOSC11}}, termenv.ANSI)
	if d.Open(Playing) != "\x1b[1;92m" || l.Open(Playing) != "\x1b[1;32m" || d.Rev() == l.Rev() {
		t.Fatalf("playing dark %q light %q", d.Open(Playing), l.Open(Playing))
	}
}

func TestPaintReopensAfterInnerReset(t *testing.T) {
	th := Compile(Spec{Mode: ModeDark}, termenv.ANSI)
	got := th.Paint(Accent, "a\x1b[0mb")
	if got != "\x1b[91ma\x1b[0m\x1b[91mb\x1b[0m" {
		t.Fatalf("Paint = %q", got)
	}
	if th.Paint(Text, "x") != "x" {
		t.Fatal("an empty role must not wrap")
	}
	if !strings.Contains(th.Divider(GlyphVertical), "│") {
		t.Fatal("divider glyph")
	}
}

func TestMonoAndOverrides(t *testing.T) {
	m := Compile(Spec{Mode: ModeDark, Overrides: map[Role]Color{Accent: Slot(4)}}, termenv.Ascii)
	if m.Open(Selection) != "\x1b[7m" || m.Open(Playing) != "" || m.Open(Accent) != "\x1b[1m" {
		t.Fatalf("mono: %q %q %q", m.Open(Selection), m.Open(Playing), m.Open(Accent))
	}
	o := Compile(Spec{Mode: ModeDark, Overrides: map[Role]Color{Accent: Slot(4)}}, termenv.ANSI)
	if o.Open(Accent) != "\x1b[34m" {
		t.Fatalf("override: %q", o.Open(Accent))
	}
}

func TestAppendPaintDoesNotAllocate(t *testing.T) {
	th := Compile(Spec{Mode: ModeDark}, termenv.ANSI)
	buf := make([]byte, 0, 128)
	if n := testing.AllocsPerRun(100, func() { buf = th.AppendPaint(buf[:0], Accent, "Tokyo") }); n != 0 {
		t.Fatalf("AppendPaint allocates %v", n)
	}
}
