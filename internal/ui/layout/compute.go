package layout

import (
	"math"

	"github.com/stiffis/lazycider/internal/ui/theme"
)

const (
	sideMin, sideMax   = 20, 30
	rightMin, rightMax = 26, 46
	contentMin         = 44
	defaultSidePct     = 19
	defaultRightPct    = 25
	settingsRightMinW  = 160
	coverMinBody       = 32
	coverMinRight      = 28
	heroFullBody       = 24
	heroCompactBody    = 12
	splitMinBody       = 16
	shelfMinBody       = 14
)

const (
	GlyphFocusRule uint8 = theme.GlyphCount + iota
	GlyphFocusEdge
)

func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }

func width(w, pct, cols, lo, hi, def int) int {
	if cols > 0 {
		return clamp(cols, lo, hi)
	}
	if pct <= 0 {
		pct = def
	}
	return clamp(int(math.Round(float64(w)*float64(pct)/100)), lo, hi)
}

func Compute(s Size, o Options) Layout {
	l := Layout{Size: s, Rev: o.Rev}
	if l.TooSmall() {
		return l
	}
	sw := width(s.W, o.SidebarPct, o.SidebarCols, sideMin, sideMax, defaultSidePct)
	rw := width(s.W, o.RightPct, o.RightCols, rightMin, rightMax, defaultRightPct)
	showSide := o.ShowSidebar
	showRight := o.RightOpen && !(o.SettingsRoute && s.W < settingsRightMinW)
	cw := func() int {
		c := s.W
		if showSide {
			c -= sw + 1
		}
		if showRight {
			c -= rw + 1
		}
		return c
	}
	if showSide {
		l.Side = SideShown
	}
	if showRight {
		l.Right = RightShown
	}
	if cw() < contentMin && showSide {
		showSide = false
		l.Side = SideDrawer
	}
	if cw() < contentMin && showRight {
		showRight = false
		l.Right = RightStacked
	}
	c := cw()

	l.TransportRow = s.H >= 16
	l.Rules = s.H >= 30
	l.MergedStatus = s.H < 20
	body := s.H - 1
	if l.TransportRow {
		body--
	}
	if l.Rules {
		body -= 2
	}
	if !l.MergedStatus {
		body--
	}

	y := 0
	if l.TransportRow {
		l.Rects[RegTransport] = Rect{0, y, s.W, 1}
		y++
	}
	if l.Rules {
		y++
	}
	bodyY := y

	cx := 0
	if showSide {
		l.Rects[RegSidebar] = Rect{0, bodyY, sw, body}
		cx = sw + 1
	}
	l.Rects[RegNavbar] = Rect{cx, bodyY, c, 1}
	pageH := body - 1
	if o.SearchSplit && body >= splitMinBody {
		top := (pageH + 1) / 2
		l.Rects[RegPage] = Rect{cx, bodyY + 1, c, top}
		l.Rects[RegPageDetail] = Rect{cx, bodyY + 1 + top, c, pageH - top}
	} else {
		l.Rects[RegPage] = Rect{cx, bodyY + 1, c, pageH}
	}
	rx := cx + c + 1
	if showRight {
		top := 0
		if o.CoverMode != CoverOff && o.Artwork && o.HasSong && body >= coverMinBody && rw >= coverMinRight {
			l.CoverRows = min(int(math.RoundToEven(float64(body)*0.30)), (rw-2)/2)
			l.CoverCols = 2 * l.CoverRows
			top = l.CoverRows + 1
			l.Rects[RegCover] = Rect{rx, bodyY, rw, l.CoverRows}
		}
		l.Rects[RegRight] = Rect{rx, bodyY + top, rw, body - top}
	}

	stackedRight := l.Right == RightStacked && o.Focus == RegRight
	drawer := l.Side == SideDrawer && o.Focus == RegSidebar
	switch {
	case stackedRight:
		l.Rects[RegRight] = Rect{cx, bodyY, c, body}
	case drawer:
		l.Rects[RegSidebar] = Rect{cx, bodyY, c, body}
	}

	switch {
	case body >= heroFullBody:
		l.Hero = HeroFull
	case body >= heroCompactBody:
		l.Hero = HeroCompact
	}
	l.ListRows = l.Rects[RegPage].H
	if body >= shelfMinBody {
		l.ShelfRows = l.Rects[RegPage].H
	}

	if o.Overlay != OverlayNone {
		l.Rects[RegOverlay] = Rect{0, bodyY, s.W, body}
	}

	y = bodyY + body
	if l.Rules {
		y++
	}
	l.Rects[RegBottombar] = Rect{0, y, s.W, 1}
	if l.MergedStatus {
		l.Rects[RegStatusline] = Rect{0, y, s.W, 1}
	} else {
		l.Rects[RegStatusline] = Rect{0, y + 1, s.W, 1}
	}

	rows := make([]Row, 0, s.H)
	if l.TransportRow {
		rows = append(rows, Row{Segs: []Seg{{Region: RegTransport}}})
	}
	cols := l.columns(showSide, showRight, stackedRight, drawer, sw, c, rw)
	if l.Rules {
		rows = append(rows, ruleRow(cols, theme.GlyphTeeDown, o.Focus))
	}
	for i := 0; i < body; i++ {
		rows = append(rows, l.bodyRow(i, bodyY, cols, o.Focus))
	}
	if l.Rules {
		rows = append(rows, ruleRow(cols, theme.GlyphTeeUp, RegionCount))
	}
	rows = append(rows, Row{Segs: []Seg{{Region: RegBottombar}}})
	if !l.MergedStatus {
		rows = append(rows, Row{Segs: []Seg{{Region: RegStatusline}}})
	}
	rows[len(rows)-1].Last = true
	l.Rows = rows
	return l
}

type column struct {
	w       int
	regions []Region
}

func (l *Layout) columns(side, right, stacked, drawer bool, sw, c, rw int) []column {
	cols := make([]column, 0, 3)
	if side {
		cols = append(cols, column{sw, []Region{RegSidebar}})
	}
	switch {
	case stacked:
		cols = append(cols, column{c, []Region{RegRight}})
	case drawer:
		cols = append(cols, column{c, []Region{RegSidebar}})
	default:
		cols = append(cols, column{c, []Region{RegNavbar, RegPage, RegPageDetail}})
	}
	if right {
		cols = append(cols, column{rw, []Region{RegCover, RegRight}})
	}
	return cols
}

func (c column) holds(r Region) bool {
	for _, x := range c.regions {
		if x == r {
			return true
		}
	}
	return false
}

func ruleGlyph(focused bool) uint8 {
	if focused {
		return GlyphFocusRule
	}
	return theme.GlyphHorizontal
}

func ruleRow(cols []column, tee uint8, focus Region) Row {
	segs := make([]Seg, 0, 2*len(cols))
	for i, col := range cols {
		if i > 0 {
			segs = append(segs, Seg{Div: true, Glyph: tee, Line: 1})
		}
		segs = append(segs, Seg{Div: true, Glyph: ruleGlyph(col.holds(focus)), Line: col.w})
	}
	return Row{Segs: segs}
}

func (l *Layout) bodyRow(i, bodyY int, cols []column, focus Region) Row {
	if l.Rects[RegOverlay].H > 0 {
		return Row{Segs: []Seg{{Region: RegOverlay, Line: i}}}
	}
	y := bodyY + i
	segs := make([]Seg, 0, 2*len(cols))
	for n, col := range cols {
		if n > 0 {
			segs = append(segs, Seg{Div: true, Glyph: theme.GlyphVertical, Line: 1})
		}
		if cv := l.Rects[RegCover]; col.holds(RegCover) && cv.H > 0 && y == cv.Y+cv.H {
			segs = append(segs, Seg{Div: true, Glyph: ruleGlyph(focus == RegRight), Line: col.w})
			continue
		}
		for _, r := range col.regions {
			rc := l.Rects[r]
			if rc.H > 0 && y >= rc.Y && y < rc.Y+rc.H {
				segs = append(segs, Seg{Region: r, Line: y - rc.Y})
				break
			}
		}
	}
	return Row{Segs: segs}
}
