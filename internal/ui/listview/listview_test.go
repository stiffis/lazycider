package listview

import "testing"

func view(n, h int) *View {
	v := &View{Height: h}
	v.SetLen(n)
	return v
}

func TestMotionsKeepTheScrolloff(t *testing.T) {
	v := view(100, 10)
	v.Down(8)
	if v.Cursor != 8 || v.Top != 1 {
		t.Fatalf("cursor %d top %d", v.Cursor, v.Top)
	}
	v.Last(0)
	if v.Cursor != 99 || v.Top != 90 {
		t.Fatalf("G: cursor %d top %d", v.Cursor, v.Top)
	}
	v.First(0)
	if v.Cursor != 0 || v.Top != 0 {
		t.Fatalf("gg: cursor %d top %d", v.Cursor, v.Top)
	}
	v.First(42)
	if v.Cursor != 41 {
		t.Fatalf("42gg: cursor %d", v.Cursor)
	}
}

func TestCountsAreClamped(t *testing.T) {
	v := view(5, 10)
	v.Down(1 << 30)
	if v.Cursor != 4 {
		t.Fatalf("cursor %d", v.Cursor)
	}
	v.Up(-3)
	if v.Cursor != 3 {
		t.Fatalf("a non-positive count must mean one, cursor %d", v.Cursor)
	}
}

func TestHeroRowSitsAboveTheFirstItem(t *testing.T) {
	v := &View{Height: 10, Min: -1}
	v.SetLen(3)
	v.Up(1)
	if v.Cursor != -1 {
		t.Fatalf("k on row 0 must select PLAY, cursor %d", v.Cursor)
	}
	v.First(0)
	if v.Cursor != -1 {
		t.Fatalf("gg must select PLAY, cursor %d", v.Cursor)
	}
}

func TestPercentUsesTheVimFormula(t *testing.T) {
	v := view(64, 10)
	if !v.Percent(50) || v.Cursor != 31 {
		t.Fatalf("50%%: cursor %d", v.Cursor)
	}
	if v.Percent(0) || v.Percent(101) {
		t.Fatal("percent outside 1..100 must be refused")
	}
}

func TestScreenRowsAndRepositioning(t *testing.T) {
	v := view(100, 10)
	v.GoTo(50)
	v.ScreenTop(1)
	if v.Cursor != v.Top+Scrolloff {
		t.Fatalf("H: cursor %d top %d", v.Cursor, v.Top)
	}
	v.ScreenBottom(1)
	if v.Cursor != v.Top+v.Height-1-Scrolloff {
		t.Fatalf("L: cursor %d top %d", v.Cursor, v.Top)
	}
	v.ScreenMiddle()
	if v.Cursor != v.Top+4 {
		t.Fatalf("M: cursor %d top %d", v.Cursor, v.Top)
	}
	v.Center(0)
	if v.Top != v.Cursor-5 {
		t.Fatalf("zz: cursor %d top %d", v.Cursor, v.Top)
	}
	v.ToTop(0)
	if v.Top != v.Cursor-Scrolloff {
		t.Fatalf("zt: cursor %d top %d", v.Cursor, v.Top)
	}
	v.ToBottom(0)
	if v.Top != v.Cursor-v.Height+1+Scrolloff {
		t.Fatalf("zb: cursor %d top %d", v.Cursor, v.Top)
	}
}

func TestScrollingMovesTheCursorOnlyWhenItLeavesTheScreen(t *testing.T) {
	v := view(100, 10)
	v.GoTo(5)
	v.ScrollDown(1)
	if v.Top != 1 || v.Cursor != 5 {
		t.Fatalf("C-e: cursor %d top %d", v.Cursor, v.Top)
	}
	v.ScrollDown(10)
	if v.Cursor != v.Top+Scrolloff {
		t.Fatalf("C-e past the cursor: cursor %d top %d", v.Cursor, v.Top)
	}
	v.HalfDown(0)
	v.PageUp(1)
	from, to := v.Visible()
	if v.Cursor < from || v.Cursor >= to {
		t.Fatalf("cursor %d outside [%d,%d)", v.Cursor, from, to)
	}
}

func TestGridMotions(t *testing.T) {
	g := &Grid{}
	g.SetSize(10, 4, 2)
	g.Right(9)
	if g.Cursor != 3 {
		t.Fatalf("l stops at the row end, cursor %d", g.Cursor)
	}
	g.Down(1)
	g.Down(1)
	if g.Cursor != 7 {
		t.Fatalf("j past the last full row, cursor %d", g.Cursor)
	}
	g.RowStart()
	if g.Cursor != 4 {
		t.Fatalf("0: cursor %d", g.Cursor)
	}
	g.Next(5)
	if g.Cursor != 9 || g.Top != 1 {
		t.Fatalf("w: cursor %d top %d", g.Cursor, g.Top)
	}
}

func TestSectionHeaders(t *testing.T) {
	h := []int{0, 5, 9}
	if NextHeader(h, 1, 1) != 5 || NextHeader(h, 1, 2) != 9 || NextHeader(h, 9, 1) != 9 {
		t.Fatal("NextHeader")
	}
	if PrevHeader(h, 7, 1) != 5 || PrevHeader(h, 7, 5) != 0 {
		t.Fatal("PrevHeader")
	}
	if HeaderOf(h, 7) != 5 || HeaderOf([]int{3}, 1) != -1 {
		t.Fatal("HeaderOf")
	}
}
