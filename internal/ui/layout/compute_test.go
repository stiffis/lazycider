package layout

import (
	"testing"

	"github.com/stiffis/lazycider/internal/ui/theme"
)

type tableRow struct {
	w, h      int
	right     bool
	side      SideMode
	sideW     int
	c         int
	rightMode RightMode
	rightW    int
	body      int
	rules     bool
	coverCols int
	coverRows int
}

func uiTable() []tableRow {
	return []tableRow{
		{60, 12, true, SideDrawer, 0, 60, RightStacked, 0, 11, false, 0, 0},
		{60, 24, true, SideDrawer, 0, 60, RightStacked, 0, 21, false, 0, 0},
		{72, 20, true, SideDrawer, 0, 45, RightShown, 26, 17, false, 0, 0},
		{80, 24, true, SideDrawer, 0, 53, RightShown, 26, 21, false, 0, 0},
		{80, 24, false, SideShown, 20, 59, RightClosed, 0, 21, false, 0, 0},
		{100, 30, true, SideShown, 20, 52, RightShown, 26, 25, true, 0, 0},
		{100, 30, false, SideShown, 20, 79, RightClosed, 0, 25, true, 0, 0},
		{120, 40, true, SideShown, 23, 65, RightShown, 30, 35, true, 20, 10},
		{120, 40, false, SideShown, 23, 96, RightClosed, 0, 35, true, 0, 0},
		{160, 48, true, SideShown, 30, 88, RightShown, 40, 43, true, 26, 13},
		{200, 60, true, SideShown, 30, 122, RightShown, 46, 55, true, 32, 16},
		{200, 60, false, SideShown, 30, 169, RightClosed, 0, 55, true, 0, 0},
	}
}

func opts(right bool) Options {
	return Options{ShowSidebar: true, RightOpen: right, HasSong: true, Artwork: true, CoverMode: CoverOn, Focus: RegPage}
}

func TestComputeMatchesTheUITable(t *testing.T) {
	for _, r := range uiTable() {
		l := Compute(Size{r.w, r.h}, opts(r.right))
		if l.Side != r.side || l.Right != r.rightMode {
			t.Errorf("%dx%d right=%v: side %d right %d, want %d %d", r.w, r.h, r.right, l.Side, l.Right, r.side, r.rightMode)
		}
		if got := l.Rects[RegSidebar].W; got != r.sideW {
			t.Errorf("%dx%d right=%v: sidebar %d, want %d", r.w, r.h, r.right, got, r.sideW)
		}
		if got := l.Rects[RegPage].W; got != r.c {
			t.Errorf("%dx%d right=%v: content %d, want %d", r.w, r.h, r.right, got, r.c)
		}
		if got := l.Rects[RegRight].W; got != r.rightW {
			t.Errorf("%dx%d right=%v: right %d, want %d", r.w, r.h, r.right, got, r.rightW)
		}
		if got := l.Rects[RegNavbar].H + l.Rects[RegPage].H; got != r.body {
			t.Errorf("%dx%d right=%v: body %d, want %d", r.w, r.h, r.right, got, r.body)
		}
		if l.Rules != r.rules || l.CoverCols != r.coverCols || l.CoverRows != r.coverRows {
			t.Errorf("%dx%d right=%v: rules %v cover %dx%d", r.w, r.h, r.right, l.Rules, l.CoverCols, l.CoverRows)
		}
	}
}

func rowWidth(l Layout, row Row) int {
	n := 0
	for _, s := range row.Segs {
		if s.Div {
			n += s.Line
			continue
		}
		n += l.Rects[s.Region].W
	}
	return n
}

func checkRows(t *testing.T, l Layout, name string) {
	t.Helper()
	if len(l.Rows) != l.H {
		t.Fatalf("%s: %d rows, want %d", name, len(l.Rows), l.H)
	}
	for i, row := range l.Rows {
		if w := rowWidth(l, row); w != l.W {
			t.Fatalf("%s: row %d covers %d cells, want %d", name, i, w, l.W)
		}
		if row.Last != (i == len(l.Rows)-1) {
			t.Fatalf("%s: row %d Last=%v", name, i, row.Last)
		}
		for _, s := range row.Segs {
			if !s.Div && (s.Line < 0 || s.Line >= l.Rects[s.Region].H) {
				t.Fatalf("%s: row %d references line %d of region %d (height %d)", name, i, s.Line, s.Region, l.Rects[s.Region].H)
			}
		}
	}
}

func TestComputeRowPlanCoversEveryCell(t *testing.T) {
	for w := MinW; w <= 220; w += 7 {
		for h := MinH; h <= 70; h += 3 {
			for _, right := range []bool{false, true} {
				for _, focus := range []Region{RegPage, RegSidebar, RegRight} {
					for _, split := range []bool{false, true} {
						o := opts(right)
						o.Focus = focus
						o.SearchSplit = split
						checkRows(t, Compute(Size{w, h}, o), "grid")
						o.Overlay = OverlayHelp
						checkRows(t, Compute(Size{w, h}, o), "overlay")
					}
				}
			}
		}
	}
}

func TestComputeSmallTerminalHeights(t *testing.T) {
	l := Compute(Size{60, 12}, opts(true))
	if l.TransportRow || l.Rules || !l.MergedStatus || l.Hero != HeroNone {
		t.Fatalf("60x12: transport %v rules %v merged %v hero %d", l.TransportRow, l.Rules, l.MergedStatus, l.Hero)
	}
	if l.Rects[RegBottombar].Y != l.Rects[RegStatusline].Y || l.Rects[RegBottombar].Y != 11 {
		t.Fatalf("60x12: bottombar %+v statusline %+v", l.Rects[RegBottombar], l.Rects[RegStatusline])
	}
	if l := Compute(Size{80, 24}, opts(false)); l.Hero != HeroCompact || l.MergedStatus || !l.TransportRow {
		t.Fatalf("80x24: hero %d merged %v transport %v", l.Hero, l.MergedStatus, l.TransportRow)
	}
	if l := Compute(Size{120, 40}, opts(false)); l.Hero != HeroFull {
		t.Fatalf("120x40: hero %d", l.Hero)
	}
}

func TestComputeTooSmallHasNoRows(t *testing.T) {
	for _, s := range []Size{{59, 40}, {120, 11}, {0, 0}} {
		l := Compute(s, opts(true))
		if !l.TooSmall() || l.Rows != nil {
			t.Fatalf("%v: too small %v rows %d", s, l.TooSmall(), len(l.Rows))
		}
	}
}

func TestComputeStackedAndDrawerTakeTheContentColumnWhenFocused(t *testing.T) {
	o := opts(true)
	o.Focus = RegRight
	l := Compute(Size{60, 24}, o)
	if l.Rects[RegRight].W != 60 || l.Rects[RegRight].X != 0 {
		t.Fatalf("stacked right %+v", l.Rects[RegRight])
	}
	o.Focus = RegSidebar
	l = Compute(Size{80, 24}, o)
	if l.Rects[RegSidebar].W != 53 {
		t.Fatalf("drawer %+v", l.Rects[RegSidebar])
	}
	o.Focus = RegPage
	l = Compute(Size{80, 24}, o)
	if l.Visible(RegSidebar) {
		t.Fatalf("unfocused drawer is visible: %+v", l.Rects[RegSidebar])
	}
}

func TestComputeSettingsRouteSuppressesTheRightPanelBelow160(t *testing.T) {
	o := opts(true)
	o.SettingsRoute = true
	if l := Compute(Size{159, 40}, o); l.Right != RightClosed {
		t.Fatalf("159 wide: right %d", l.Right)
	}
	if l := Compute(Size{160, 40}, o); l.Right != RightShown {
		t.Fatalf("160 wide: right %d", l.Right)
	}
}

func TestComputeIsPure(t *testing.T) {
	a := Compute(Size{120, 40}, opts(true))
	b := Compute(Size{120, 40}, opts(true))
	if a.Rects != b.Rects || len(a.Rows) != len(b.Rows) {
		t.Fatal("Compute is not deterministic")
	}
}

func TestComputeFocusedPaneOwnsTheHeavyRuleSegment(t *testing.T) {
	for _, focus := range []Region{RegSidebar, RegPage, RegRight} {
		o := opts(true)
		o.Focus = focus
		l := Compute(Size{120, 40}, o)
		heavy := -1
		col := 0
		for _, s := range l.Rows[1].Segs {
			if s.Glyph == GlyphFocusRule {
				heavy = col
			}
			if s.Glyph != theme.GlyphTeeDown {
				col++
			}
		}
		want := map[Region]int{RegSidebar: 0, RegPage: 1, RegRight: 2}[focus]
		if heavy != want {
			t.Fatalf("focus %d: heavy segment in column %d, want %d", focus, heavy, want)
		}
		for _, s := range l.Rows[len(l.Rows)-3].Segs {
			if s.Glyph == GlyphFocusRule {
				t.Fatal("the bottom rule never shows focus")
			}
		}
	}
}

func TestComputeCoverIsFollowedByARule(t *testing.T) {
	o := opts(true)
	l := Compute(Size{120, 40}, o)
	cv, rt := l.Rects[RegCover], l.Rects[RegRight]
	if cv.H != 10 || rt.Y != cv.Y+cv.H+1 || rt.Y+rt.H != cv.Y+35 {
		t.Fatalf("cover %+v right %+v", cv, rt)
	}
	row := l.Rows[cv.Y+cv.H]
	last := row.Segs[len(row.Segs)-1]
	if !last.Div || last.Glyph != theme.GlyphHorizontal || last.Line != cv.W {
		t.Fatalf("rule under the cover: %+v", last)
	}
	o.Focus = RegRight
	l = Compute(Size{120, 40}, o)
	row = l.Rows[cv.Y+cv.H]
	if g := row.Segs[len(row.Segs)-1].Glyph; g != GlyphFocusRule {
		t.Fatalf("focused right panel rule glyph %d", g)
	}
}
