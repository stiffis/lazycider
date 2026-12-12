package listview

const (
	Scrolloff = 2
	MaxCount  = 9999
)

type View struct {
	Cursor int
	Top    int
	Len    int
	Height int
	Min    int
	Visual bool
	Anchor int
	prev   [2]int
	hasSel bool
}

func count(n int) int { return min(max(n, 1), MaxCount) }

func (v *View) last() int { return max(v.Min, v.Len-1) }

func (v *View) so() int { return min(Scrolloff, max(0, (v.Height-1)/2)) }

func (v *View) maxTop() int { return max(v.Min, v.Len-v.Height) }

func (v *View) clampTop() {
	v.Top = max(v.Min, min(v.Top, v.maxTop()))
}

func (v *View) follow() {
	if v.Height <= 0 {
		v.Top = v.Cursor
		return
	}
	so := v.so()
	if v.Cursor-so < v.Top {
		v.Top = v.Cursor - so
	}
	if v.Cursor+so > v.Top+v.Height-1 {
		v.Top = v.Cursor + so - v.Height + 1
	}
	v.clampTop()
}

func (v *View) GoTo(i int) {
	v.Cursor = max(v.Min, min(i, v.last()))
	v.follow()
}

func (v *View) SetLen(n int) {
	v.Len = max(0, n)
	v.GoTo(v.Cursor)
	v.Anchor = max(v.Min, min(v.Anchor, v.last()))
	if v.Len == 0 {
		v.Visual = false
	}
}

func (v *View) StartVisual() bool {
	if v.Len == 0 {
		return false
	}
	v.Visual, v.Anchor = true, v.Cursor
	return true
}

func (v *View) StopVisual() {
	if !v.Visual {
		return
	}
	v.Visual = false
	v.prev, v.hasSel = [2]int{v.Anchor, v.Cursor}, true
}

func (v *View) Reselect() bool {
	if !v.hasSel || v.Len == 0 {
		return false
	}
	v.Visual = true
	v.Anchor = max(v.Min, min(v.prev[0], v.last()))
	v.GoTo(v.prev[1])
	return true
}

func (v *View) SwapEnds() {
	if v.Visual {
		a := v.Anchor
		v.Anchor = v.Cursor
		v.GoTo(a)
	}
}

func (v *View) Span() (lo, hi int) {
	if !v.Visual {
		return v.Cursor, v.Cursor
	}
	return min(v.Anchor, v.Cursor), max(v.Anchor, v.Cursor)
}

func (v *View) Selected(i int) bool {
	if !v.Visual {
		return false
	}
	lo, hi := v.Span()
	return i >= lo && i <= hi
}

func (v *View) SetHeight(h int) {
	v.Height = max(0, h)
	v.GoTo(v.Cursor)
}

func (v *View) Down(n int) { v.GoTo(v.Cursor + count(n)) }

func (v *View) Up(n int) { v.GoTo(v.Cursor - count(n)) }

func (v *View) First(n int) {
	if n <= 0 {
		v.GoTo(v.Min)
		return
	}
	v.GoTo(min(n, MaxCount) - 1)
}

func (v *View) Last(n int) {
	if n <= 0 {
		v.GoTo(v.last())
		return
	}
	v.GoTo(min(n, MaxCount) - 1)
}

func (v *View) Percent(n int) bool {
	if n <= 0 || n > 100 || v.Len == 0 {
		return false
	}
	v.GoTo((n*v.Len+99)/100 - 1)
	return true
}

func (v *View) bottom() int { return min(v.Top+v.Height-1, v.last()) }

func (v *View) ScreenTop(n int) {
	t := v.Top + count(n) - 1
	if v.Top > v.Min {
		t = max(t, v.Top+v.so())
	}
	v.GoTo(min(t, v.bottom()))
}

func (v *View) ScreenMiddle() {
	v.GoTo(v.Top + (v.bottom()-v.Top)/2)
}

func (v *View) ScreenBottom(n int) {
	b := v.bottom()
	t := b - count(n) + 1
	if b < v.last() {
		t = min(t, b-v.so())
	}
	v.GoTo(max(t, v.Top))
}

func (v *View) half(n int) int {
	if n > 0 {
		return min(n, MaxCount)
	}
	return max(1, v.Height/2)
}

func (v *View) page() int { return max(1, v.Height-2) }

func (v *View) shift(d int) {
	v.Top += d
	v.clampTop()
	v.Cursor = max(v.Min, min(v.Cursor+d, v.last()))
	v.follow()
}

func (v *View) HalfDown(n int) { v.shift(v.half(n)) }

func (v *View) HalfUp(n int) { v.shift(-v.half(n)) }

func (v *View) PageDown(n int) { v.shift(count(n) * v.page()) }

func (v *View) PageUp(n int) { v.shift(-count(n) * v.page()) }

func (v *View) keepCursor() {
	if v.Height <= 0 {
		return
	}
	so := v.so()
	lo := v.Top + so
	if v.Top == v.Min {
		lo = v.Min
	}
	hi := v.Top + v.Height - 1 - so
	if v.Top == v.maxTop() {
		hi = v.last()
	}
	v.Cursor = max(lo, min(v.Cursor, hi, v.last()))
}

func (v *View) ScrollDown(n int) {
	v.Top += count(n)
	v.clampTop()
	v.keepCursor()
}

func (v *View) ScrollUp(n int) {
	v.Top -= count(n)
	v.clampTop()
	v.keepCursor()
}

func (v *View) jump(n int) {
	if n > 0 {
		v.Cursor = max(v.Min, min(min(n, MaxCount)-1, v.last()))
	}
}

func (v *View) Center(n int) {
	v.jump(n)
	v.Top = v.Cursor - v.Height/2
	v.clampTop()
}

func (v *View) ToTop(n int) {
	v.jump(n)
	v.Top = v.Cursor - v.so()
	v.clampTop()
}

func (v *View) ToBottom(n int) {
	v.jump(n)
	v.Top = v.Cursor - v.Height + 1 + v.so()
	v.clampTop()
}

func (v *View) Visible() (from, to int) {
	return v.Top, min(v.Top+v.Height, v.last()+1)
}

type Grid struct {
	Cursor int
	Top    int
	Len    int
	Cols   int
	Height int
}

func (g *Grid) cols() int { return max(1, g.Cols) }

func (g *Grid) rows() int { return (g.Len + g.cols() - 1) / g.cols() }

func (g *Grid) row() int { return g.Cursor / g.cols() }

func (g *Grid) GoTo(i int) {
	g.Cursor = max(0, min(i, g.Len-1))
	r := g.row()
	if r < g.Top {
		g.Top = r
	}
	if g.Height > 0 && r >= g.Top+g.Height {
		g.Top = r - g.Height + 1
	}
	g.Top = max(0, min(g.Top, g.rows()-g.Height))
}

func (g *Grid) SetSize(n, cols, height int) {
	g.Len, g.Cols, g.Height = max(0, n), max(1, cols), max(0, height)
	g.GoTo(g.Cursor)
}

func (g *Grid) Down(n int) {
	t := g.Cursor + count(n)*g.cols()
	if t >= g.Len {
		t = g.Cursor
		for t+g.cols() < g.Len {
			t += g.cols()
		}
	}
	g.GoTo(t)
}

func (g *Grid) Up(n int) {
	t := g.Cursor - count(n)*g.cols()
	for t < 0 {
		t += g.cols()
	}
	g.GoTo(t)
}

func (g *Grid) Left(n int) {
	start := g.row() * g.cols()
	g.GoTo(max(start, g.Cursor-count(n)))
}

func (g *Grid) Right(n int) {
	end := min(g.row()*g.cols()+g.cols()-1, g.Len-1)
	g.GoTo(min(end, g.Cursor+count(n)))
}

func (g *Grid) Next(n int) { g.GoTo(g.Cursor + count(n)) }

func (g *Grid) Prev(n int) { g.GoTo(g.Cursor - count(n)) }

func (g *Grid) RowStart() { g.GoTo(g.row() * g.cols()) }

func (g *Grid) RowEnd() { g.GoTo(min(g.row()*g.cols()+g.cols()-1, g.Len-1)) }

func NextHeader(headers []int, cursor, n int) int {
	n = count(n)
	out := cursor
	for _, h := range headers {
		if h > cursor {
			out = h
			n--
			cursor = h
			if n == 0 {
				break
			}
		}
	}
	return out
}

func PrevHeader(headers []int, cursor, n int) int {
	n = count(n)
	out := cursor
	for i := len(headers) - 1; i >= 0; i-- {
		if h := headers[i]; h < cursor {
			out = h
			n--
			cursor = h
			if n == 0 {
				break
			}
		}
	}
	return out
}

func HeaderOf(headers []int, cursor int) int {
	out := -1
	for _, h := range headers {
		if h > cursor {
			break
		}
		out = h
	}
	return out
}
