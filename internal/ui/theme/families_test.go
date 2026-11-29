package theme

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/term/probe"
)

func TestFamilyContrastTable(t *testing.T) {
	for _, f := range []uint8{FamilyGruvbox, FamilyEverforest, FamilyCider} {
		for _, dark := range []bool{true, false} {
			pal, ok := familyPalette(f, dark)
			if !ok {
				t.Fatalf("family %d has no palette", f)
			}
			st := familyStyles(pal, true)
			ensureFamily(&st, pal)
			for r := Role(0); r < RoleCount; r++ {
				s := st[r]
				tier := roleTier(r)
				if s.FG.Kind != ColorRGB || tier == 0 {
					continue
				}
				fg := rgbOf(s.FG)
				if s.BG.Kind == ColorRGB {
					if c := contrast(fg, rgbOf(s.BG)); c < tier {
						t.Errorf("family %d dark=%v role %d fill %.2f < %.1f", f, dark, r, c, tier)
					}
					continue
				}
				for _, bg := range []probe.RGB{pal.bg0, pal.bg1} {
					if c := contrast(fg, bg); c < tier {
						t.Errorf("family %d dark=%v role %d %.2f < %.1f on %v", f, dark, r, c, tier, bg)
					}
				}
			}
		}
	}
}

func TestEnsureContrastKeepsHueAndMovesAway(t *testing.T) {
	green := hex(0x8da101)
	bg := hex(0xfdf6e3)
	got := ensureContrast(green, []probe.RGB{bg}, tierUI)
	if contrast(got, bg) < tierUI || luminance(got) >= luminance(green) {
		t.Fatalf("ensureContrast(%v) = %v", green, got)
	}
	if ensureContrast(hex(0x000000), []probe.RGB{bg}, tierBody) != hex(0x000000) {
		t.Fatal("a passing colour must not move")
	}
}

type kittyPalette struct {
	name   string
	bg     uint32
	colors [16]uint32
}

func fixtures() []kittyPalette {
	return []kittyPalette{
		{"gruvbox", 0x282828, [16]uint32{0x282828, 0xcc241d, 0x98971a, 0xd79921, 0x458588, 0xb16286, 0x689d6a, 0xa89984, 0x928374, 0xfb4934, 0xb8bb26, 0xfabd2d, 0x83a598, 0xd3869b, 0x8ec07c, 0xebdbb2}},
		{"gruvbox-light", 0xfbf1c7, [16]uint32{0xfbf1c7, 0xcc241d, 0x98971a, 0xd79921, 0x458588, 0xb16286, 0x689d6a, 0x7c6f64, 0x928374, 0x9d0006, 0x79740e, 0xb57614, 0x076678, 0x8f3f71, 0x427b58, 0x3c3836}},
		{"everforest", 0x2d353b, [16]uint32{0x475258, 0xe67e80, 0xa7c080, 0xdbbc7f, 0x7fbbb3, 0xd699b6, 0x83c092, 0x9da9a0, 0x859289, 0xe67e80, 0xa7c080, 0xdbbc7f, 0x7fbbb3, 0xd699b6, 0x83c092, 0xd3c6aa}},
		{"everforest-light", 0xfdf6e3, [16]uint32{0x5c6a72, 0xf85552, 0x8da101, 0xdfa000, 0x3a94c5, 0xdf69ba, 0x35a77c, 0x939f91, 0x939f91, 0xf85552, 0x8da101, 0xdfa000, 0x3a94c5, 0xdf69ba, 0x35a77c, 0x5c6a72}},
		{"kanagawa", 0x1f1f28, [16]uint32{0x16161d, 0xc34043, 0x76946a, 0xc0a36e, 0x7e9cd8, 0x957fb8, 0x6a9589, 0xc8c093, 0x727169, 0xe82424, 0x98bb6c, 0xe6c384, 0x7fb4ca, 0x938aa9, 0x7aa89f, 0xdcd7ba}},
		{"xterm", 0x000000, [16]uint32{0x000000, 0xcd0000, 0x00cd00, 0xcdcd00, 0x0000ee, 0xcd00cd, 0x00cdcd, 0xe5e5e5, 0x7f7f7f, 0xff0000, 0x00ff00, 0xffff00, 0x5c5cff, 0xff00ff, 0x00ffff, 0xffffff}},
	}
}

func (k kittyPalette) probe() probe.Result {
	r := probe.Result{Ran: true, HasBG: true, BG: hex(k.bg), PaletteMask: 0xffff, Source: probe.SourceOSC11}
	for i, c := range k.colors {
		r.Palette[i] = hex(c)
	}
	r.Dark = luminance(r.BG) < 0.179
	return r
}

func TestANSIFixturesMeetTheirTier(t *testing.T) {
	for _, k := range fixtures() {
		p := k.probe()
		st := terminal(p.Dark)
		refine(&st, p, p.Dark)
		for _, c := range slotCandidates() {
			s := st[c.role]
			if s.FG.Kind != ColorSlot {
				if c.role == TextMuted && s.Attr&Faint != 0 {
					continue
				}
				t.Fatalf("%s role %d lost its slot", k.name, c.role)
			}
			got := contrast(p.Palette[s.FG.N], p.BG)
			list := c.lite
			if p.Dark {
				list = c.dark
			}
			best := 0.0
			for _, slot := range list {
				best = max(best, contrast(p.Palette[slot], p.BG))
			}
			tier := roleTier(c.role)
			if best >= tier && got < tier {
				t.Errorf("%s role %d: slot %d is %.2f but a candidate reaches %.1f", k.name, c.role, s.FG.N, got, tier)
			}
			if best < tier && got < best {
				t.Errorf("%s role %d: slot %d is %.2f, best candidate %.2f", k.name, c.role, s.FG.N, got, best)
			}
		}
	}
	gl := fixtures()[1].probe()
	st := terminal(false)
	refine(&st, gl, false)
	if st[Playing].FG.N != 10 {
		t.Fatalf("gruvbox-light Playing picked slot %d, want 10", st[Playing].FG.N)
	}
}

func TestStaticMappingNeverFillsSlotZero(t *testing.T) {
	for _, dark := range []bool{true, false} {
		st := terminal(dark)
		for r, s := range st {
			if s.BG.Kind == ColorSlot && s.BG.N == 0 {
				t.Errorf("role %d fills slot 0", r)
			}
			if s.Attr&Reverse != 0 && s.FG.Kind == ColorSlot && s.FG.N == 0 {
				t.Errorf("role %d reverses slot 0", r)
			}
		}
	}
}

func TestTruecolorFamiliesDegrade(t *testing.T) {
	sgr256 := regexp.MustCompile(`38;2|48;2`)
	for _, f := range []uint8{FamilyGruvbox, FamilyEverforest, FamilyCider} {
		tc := Compile(Spec{Mode: ModeDark, Family: f}, termenv.TrueColor)
		if !strings.Contains(tc.Open(Accent), "38;2;") || tc.Fallback() {
			t.Fatalf("family %d truecolor accent %q", f, tc.Open(Accent))
		}
		c256 := Compile(Spec{Mode: ModeDark, Family: f}, termenv.ANSI256)
		for r := Role(0); r < RoleCount; r++ {
			if sgr256.MatchString(c256.Open(r)) {
				t.Fatalf("family %d role %d kept truecolor at 256: %q", f, r, c256.Open(r))
			}
		}
		c16 := Compile(Spec{Mode: ModeDark, Family: f}, termenv.ANSI)
		if !c16.Fallback() || c16.Open(Accent) != Compile(Spec{Mode: ModeDark}, termenv.ANSI).Open(Accent) {
			t.Fatalf("family %d at 16 colours must fall back to terminal", f)
		}
		if tc.Rev() == Compile(Spec{Mode: ModeLight, Family: f}, termenv.TrueColor).Rev() {
			t.Fatalf("family %d dark and light share a rev", f)
		}
	}
	if Compile(Spec{Family: FamilyGruvbox}, termenv.TrueColor).Open(Surface) != "" {
		t.Fatal("background=terminal must not paint the surface")
	}
	if !strings.Contains(Compile(Spec{Family: FamilyGruvbox, Background: BackgroundPalette}, termenv.TrueColor).Open(Surface), "48;2;40;40;40") {
		t.Fatal("background=palette paints bg0")
	}
}

func TestPaintRoundTripKeepsWidth(t *testing.T) {
	for _, f := range []uint8{FamilyTerminal, FamilyGruvbox} {
		th := Compile(Spec{Mode: ModeDark, Family: f}, termenv.TrueColor)
		in := "a\x1b[0mb 東京"
		out := th.Paint(Playing, in)
		if ansi.StringWidth(out) != ansi.StringWidth(in) {
			t.Fatalf("width changed: %q", out)
		}
		if !strings.Contains(out, "\x1b[0m"+th.Open(Playing)+"b") {
			t.Fatalf("inner reset not reopened: %q", out)
		}
	}
}

func BenchmarkCompile(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = Compile(Spec{Mode: ModeDark, Family: FamilyEverforest}, termenv.TrueColor)
	}
}
