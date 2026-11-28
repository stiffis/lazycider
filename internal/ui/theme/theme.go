package theme

import (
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

type Spec struct {
	Mode       uint8
	Family     uint8
	Background uint8
	Overrides  map[Role]Color
	Probe      probe.Result
}

type Theme struct{ c compiled }

func Compile(s Spec, p termenv.Profile) *Theme { return compile(s, p) }

func (t *Theme) Rev() uint64 { return t.rev() }

func (t *Theme) Dark() bool { return t.isDark() }

func (t *Theme) Open(r Role) string { return t.open(r) }

func (t *Theme) Paint(r Role, s string) string { return t.paint(r, s) }

func (t *Theme) AppendPaint(dst []byte, r Role, s string) []byte { return t.appendPaint(dst, r, s) }

func (t *Theme) Divider(g uint8) string { return t.divider(g) }
