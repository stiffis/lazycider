package app

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/memo"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

func (a *App) quitCmd() tea.Cmd { return tea.Quit }

func (a *App) box(r layout.Region) comp.Box {
	rc := a.lay.Rects[r]
	return comp.Box{W: rc.W, H: rc.H, Focused: a.focus.pane == r}
}

func (a *App) lines(r layout.Region) []string {
	c := a.comps[r]
	box := a.box(r)
	if c == nil {
		return blank(box)
	}
	key := memo.LinesKey{Rev: c.Rev(), W: box.W, H: box.H, Focused: box.Focused, Env: a.env.Rev}
	return a.memo[r].Get(key, func() []string { return c.View(&a.env, box) })
}

func blank(box comp.Box) []string {
	out := make([]string, box.H)
	pad := text.Pad("", box.W)
	for i := range out {
		out[i] = pad
	}
	return out
}

func (a *App) frameKey() memo.FrameKey {
	var k memo.FrameKey
	i := 0
	for r := layout.Region(0); r < layout.RegionCount; r++ {
		box := a.box(r)
		if c := a.comps[r]; c != nil {
			k[i] = c.Rev()
		}
		k[i+1] = uint64(box.W)<<32 | uint64(uint32(box.H))
		if box.Focused {
			k[i+2] = 1
		}
		i += 3
	}
	k[i] = a.env.Rev
	k[i+1] = a.lay.Rev
	k[i+2] = uint64(a.mode)
	k[i+3] = uint64(a.size.W)<<32 | uint64(uint32(a.size.H))
	return k
}

func (a *App) compose() string {
	if a.size.W <= 0 || a.size.H <= 0 {
		return ""
	}
	if a.deps.Strict {
		a.verify()
	}
	key := a.frameKey()
	if s, ok := a.frame.Get(key); ok {
		return s
	}
	buf := a.frame.Buffer()
	if a.lay.TooSmall() {
		msg := a.env.Text.T(i18n.CoreTerminalTooSmall) + " · " + strconv.Itoa(a.size.W) + "x" + strconv.Itoa(a.size.H)
		buf = text.AppendFit(buf, msg, a.size.W)
		return a.frame.Put(key, buf)
	}
	for _, row := range a.lay.Rows {
		for _, seg := range row.Segs {
			if seg.Div {
				buf = a.appendDivider(buf, seg.Glyph, seg.Line)
				continue
			}
			ls := a.lines(seg.Region)
			if seg.Line < len(ls) {
				buf = append(buf, ls[seg.Line]...)
			} else {
				buf = append(buf, text.Pad("", a.lay.Rects[seg.Region].W)...)
			}
		}
		if !row.Last {
			buf = append(buf, '\n')
		}
	}
	return a.frame.Put(key, buf)
}

func (a *App) appendDivider(buf []byte, g uint8, n int) []byte {
	if n <= 1 {
		return append(buf, a.env.Theme.Divider(g)...)
	}
	return a.env.Theme.AppendPaint(buf, theme.Divider, strings.Repeat(ansi.Strip(a.env.Theme.Divider(g)), n))
}

func (a *App) verify() {
	for r := layout.Region(0); r < layout.RegionCount; r++ {
		c := a.comps[r]
		if c == nil || !a.lay.Visible(r) {
			continue
		}
		cached := a.lines(r)
		if err := memo.Verify(strconv.Itoa(int(r)), cached, c.View(&a.env, a.box(r))); err != nil {
			panic(err)
		}
	}
}
