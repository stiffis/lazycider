package theme

import (
	"strconv"
	"strings"

	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/term/probe"
)

const reset = "\x1b[0m"

type compiled struct {
	rev      uint64
	dark     bool
	fallback bool
	low      bool
	open     [RoleCount]string
	dividers [GlyphCount]string
}

func glyph(g uint8) string {
	switch g {
	case GlyphVertical:
		return "│"
	case GlyphHorizontal:
		return "─"
	case GlyphCross:
		return "┼"
	case GlyphTeeDown:
		return "┬"
	case GlyphTeeUp:
		return "┴"
	case GlyphTeeRight:
		return "├"
	case GlyphTeeLeft:
		return "┤"
	}
	return " "
}

func dark(s Spec) bool {
	switch s.Mode {
	case ModeDark:
		return true
	case ModeLight:
		return false
	}
	return s.Probe.Dark || s.Probe.Source == probe.SourceNone
}

const BackgroundPalette uint8 = 1

func styles(s Spec, p termenv.Profile, c *compiled) [RoleCount]Style {
	if p == termenv.Ascii {
		return mono()
	}
	if pal, ok := familyPalette(s.Family, c.dark); ok {
		if p <= termenv.ANSI256 {
			st := familyStyles(pal, s.Background == BackgroundPalette)
			ensureFamily(&st, pal)
			return st
		}
		c.fallback = true
	}
	st := terminal(c.dark)
	c.low = refine(&st, s.Probe, c.dark)
	return st
}

func compile(s Spec, p termenv.Profile) *Theme {
	t := &Theme{c: compiled{dark: dark(s)}}
	st := styles(s, p, &t.c)
	for r, c := range s.Overrides {
		if r < RoleCount && p != termenv.Ascii {
			st[r].FG = c
		}
	}
	h := uint64(14695981039346656037)
	for r := range st {
		t.c.open[r] = sgr(st[r], p)
		for i := 0; i < len(t.c.open[r]); i++ {
			h = (h ^ uint64(t.c.open[r][i])) * 1099511628211
		}
	}
	if t.c.dark {
		h = (h ^ 1) * 1099511628211
	}
	t.c.rev = h | 1
	for g := uint8(0); g < GlyphCount; g++ {
		t.c.dividers[g] = t.paint(Divider, glyph(g))
	}
	return t
}

func (t *Theme) Fallback() bool { return t.c.fallback }

func (t *Theme) LowContrast() bool { return t.c.low }

func (t *Theme) rev() uint64 { return t.c.rev }

func (t *Theme) isDark() bool { return t.c.dark }

func (t *Theme) open(r Role) string {
	if r >= RoleCount {
		return ""
	}
	return t.c.open[r]
}

func (t *Theme) paint(r Role, s string) string {
	open := t.open(r)
	if open == "" {
		return s
	}
	return string(t.appendPaint(make([]byte, 0, len(open)+len(s)+len(reset)), r, s))
}

func (t *Theme) appendPaint(dst []byte, r Role, s string) []byte {
	open := t.open(r)
	if open == "" {
		return append(dst, s...)
	}
	dst = append(dst, open...)
	for {
		i := strings.Index(s, reset)
		if i < 0 {
			break
		}
		dst = append(dst, s[:i+len(reset)]...)
		dst = append(dst, open...)
		s = s[i+len(reset):]
	}
	dst = append(dst, s...)
	return append(dst, reset...)
}

func (t *Theme) divider(g uint8) string {
	if g >= GlyphCount {
		return " "
	}
	return t.c.dividers[g]
}

func colorCode(c Color, bg bool, p termenv.Profile) string {
	switch c.Kind {
	case ColorSlot:
		n := int(c.N & 15)
		base := 30
		if n >= 8 {
			base, n = 90, n-8
		}
		if bg {
			base += 10
		}
		return strconv.Itoa(base + n)
	case ColorIndex256:
		if p > termenv.ANSI256 {
			return ""
		}
		if bg {
			return "48;5;" + strconv.Itoa(int(c.N))
		}
		return "38;5;" + strconv.Itoa(int(c.N))
	case ColorRGB:
		pre := "38;"
		if bg {
			pre = "48;"
		}
		switch {
		case p == termenv.TrueColor:
			return pre + "2;" + strconv.Itoa(int(c.R)) + ";" + strconv.Itoa(int(c.G)) + ";" + strconv.Itoa(int(c.B))
		case p == termenv.ANSI256:
			return pre + "5;" + strconv.Itoa(nearest256(c))
		}
		return ""
	}
	return ""
}

func sgr(s Style, p termenv.Profile) string {
	var parts []string
	attrs := [...]struct {
		a    Attrs
		code string
	}{{Bold, "1"}, {Faint, "2"}, {Italic, "3"}, {Underline, "4"}, {Reverse, "7"}}
	for _, a := range attrs {
		if s.Attr&a.a != 0 {
			parts = append(parts, a.code)
		}
	}
	if p != termenv.Ascii {
		if c := colorCode(s.FG, false, p); c != "" {
			parts = append(parts, c)
		}
		if c := colorCode(s.BG, true, p); c != "" {
			parts = append(parts, c)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

func cubeLevel(v uint8) (int, int) {
	levels := [6]int{0, 95, 135, 175, 215, 255}
	best, bi := 1<<30, 0
	for i, l := range levels {
		if d := (int(v) - l) * (int(v) - l); d < best {
			best, bi = d, i
		}
	}
	return bi, levels[bi]
}

func nearest256(c Color) int {
	ri, rv := cubeLevel(c.R)
	gi, gv := cubeLevel(c.G)
	bi, bv := cubeLevel(c.B)
	dist := func(r, g, b int) int {
		dr, dg, db := int(c.R)-r, int(c.G)-g, int(c.B)-b
		return dr*dr + dg*dg + db*db
	}
	idx, best := 16+36*ri+6*gi+bi, dist(rv, gv, bv)
	avg := (int(c.R) + int(c.G) + int(c.B)) / 3
	gray := min(max((avg-8+5)/10, 0), 23)
	gl := 8 + 10*gray
	if d := dist(gl, gl, gl); d < best {
		idx = 232 + gray
	}
	return idx
}
