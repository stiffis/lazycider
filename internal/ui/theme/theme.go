package theme

import (
	"strconv"
	"strings"

	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/term/probe"
)

const (
	ModeSystem uint8 = iota
	ModeDark
	ModeLight
)

const (
	FamilyTerminal uint8 = iota
	FamilyGruvbox
	FamilyEverforest
	FamilyCider
)

const (
	GlyphVertical uint8 = iota
	GlyphHorizontal
	GlyphCross
	GlyphTeeDown
	GlyphTeeUp
	GlyphTeeRight
	GlyphTeeLeft
	GlyphCount
)

const reset = "\x1b[0m"

type Spec struct {
	Mode       uint8
	Family     uint8
	Background uint8
	Overrides  map[Role]Color
	Probe      probe.Result
}

type Theme struct {
	rev      uint64
	dark     bool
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

func Compile(s Spec, p termenv.Profile) *Theme {
	t := &Theme{dark: dark(s)}
	styles := terminal(t.dark)
	if p == termenv.Ascii {
		styles = mono()
	}
	for r, c := range s.Overrides {
		if r < RoleCount && p != termenv.Ascii {
			styles[r].FG = c
		}
	}
	h := uint64(14695981039346656037)
	for r := range styles {
		t.open[r] = sgr(styles[r], p)
		for i := 0; i < len(t.open[r]); i++ {
			h = (h ^ uint64(t.open[r][i])) * 1099511628211
		}
	}
	t.rev = h | 1
	for g := uint8(0); g < GlyphCount; g++ {
		t.dividers[g] = t.Paint(Divider, glyph(g))
	}
	return t
}

func (t *Theme) Rev() uint64 { return t.rev }

func (t *Theme) Dark() bool { return t.dark }

func (t *Theme) Open(r Role) string {
	if r >= RoleCount {
		return ""
	}
	return t.open[r]
}

func (t *Theme) Paint(r Role, s string) string {
	open := t.Open(r)
	if open == "" {
		return s
	}
	return string(t.AppendPaint(make([]byte, 0, len(open)+len(s)+len(reset)), r, s))
}

func (t *Theme) AppendPaint(dst []byte, r Role, s string) []byte {
	open := t.Open(r)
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

func (t *Theme) Divider(g uint8) string {
	if g >= GlyphCount {
		return " "
	}
	return t.dividers[g]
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
		if p < termenv.ANSI256 {
			return ""
		}
		if bg {
			return "48;5;" + strconv.Itoa(int(c.N))
		}
		return "38;5;" + strconv.Itoa(int(c.N))
	case ColorRGB:
		if p != termenv.TrueColor {
			return ""
		}
		pre := "38;2;"
		if bg {
			pre = "48;2;"
		}
		return pre + strconv.Itoa(int(c.R)) + ";" + strconv.Itoa(int(c.G)) + ";" + strconv.Itoa(int(c.B))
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
