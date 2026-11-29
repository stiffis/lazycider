package app

import (
	"strconv"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/statusline"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/memo"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const clearDelay = 30 * time.Millisecond

type clearTickMsg struct{}

func clearTick(time.Time) tea.Msg { return clearTickMsg{} }

func (a *App) startClear(once bool) {
	if a.env.Img == nil {
		return
	}
	a.clock.clearing, a.clock.clearOnce = a.env.Img.Clear(), once
	a.frame.Reset()
}

func (a *App) quitCmd() tea.Cmd {
	a.startClear(false)
	return tea.Sequence(tea.Tick(clearDelay, clearTick), tea.Quit)
}

func (a *App) suspendCmd() tea.Cmd {
	a.startClear(true)
	return tea.Sequence(tea.Tick(clearDelay, clearTick), tea.Suspend)
}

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
	if a.clock.clearing != "" {
		k[i+2] |= 1 << 8
	}
	k[i+3] = uint64(a.size.W)<<32 | uint64(uint32(a.size.H))
	return k
}

func (a *App) shared() layout.Region {
	if a.lay.MergedStatus {
		if sl, ok := a.comps[layout.RegStatusline].(*statusline.Model); ok && sl.Active() {
			return layout.RegStatusline
		}
	}
	return layout.RegBottombar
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
	buf := append(a.frame.Buffer(), a.clock.clearing...)
	if a.clock.clearOnce {
		a.clock.clearing, a.clock.clearOnce = "", false
	}
	if a.lay.TooSmall() {
		return a.frame.Put(key, a.appendTooSmall(buf))
	}
	shared := a.shared()
	for _, row := range a.lay.Rows {
		for _, seg := range row.Segs {
			if seg.Div {
				buf = a.appendDivider(buf, seg.Glyph, seg.Line)
				continue
			}
			r := seg.Region
			if r == layout.RegBottombar {
				r = shared
			}
			ls := a.lines(r)
			if seg.Line < len(ls) {
				buf = append(buf, ls[seg.Line]...)
			} else {
				buf = text.AppendFit(buf, "", a.lay.Rects[r].W)
			}
		}
		if !row.Last {
			buf = append(buf, '\n')
		}
	}
	return a.frame.Put(key, buf)
}

func (a *App) appendTooSmall(buf []byte) []byte {
	w, h := a.size.W, a.size.H
	t := a.env.Text
	need := strconv.Itoa(layout.MinW) + "×" + strconv.Itoa(layout.MinH)
	now := strconv.Itoa(w) + "×" + strconv.Itoa(h)
	msgs := []struct {
		s    string
		role theme.Role
	}{
		{t.T(i18n.CoreTerminalTooSmall), theme.TextStrong},
		{t.F(i18n.ChromeTooSmallNeeds, need, now), theme.TextMuted},
		{t.T(i18n.ChromeQuitHint), theme.KeyHint},
	}
	step := 2
	if h < 2*len(msgs)-1 {
		step = 1
	}
	n := min(len(msgs), (h+step-1)/step)
	top := (h - (n-1)*step) / 2
	for y := 0; y < h; y++ {
		if y > 0 {
			buf = append(buf, '\n')
		}
		at := y - top
		if at < 0 || at%step != 0 || at/step >= n {
			buf = text.AppendFit(buf, "", w)
			continue
		}
		m := msgs[at/step]
		mw := min(text.Width(m.s), w)
		left := (w - mw) / 2
		buf = text.AppendFit(buf, "", left)
		buf = a.env.Theme.AppendPaint(buf, m.role, text.Fit(m.s, mw))
		buf = text.AppendFit(buf, "", w-left-mw)
	}
	return buf
}

func (a *App) dividerRole(g uint8) (theme.Role, string) {
	switch g {
	case layout.GlyphFocusRule:
		return theme.FocusMark, "━"
	case layout.GlyphFocusEdge:
		return theme.FocusMark, "┃"
	case theme.GlyphHorizontal:
		return theme.Divider, "─"
	}
	return theme.Divider, ""
}

func (a *App) appendDivider(buf []byte, g uint8, n int) []byte {
	role, glyph := a.dividerRole(g)
	if glyph == "" {
		for i := 0; i < max(n, 1); i++ {
			buf = append(buf, a.env.Theme.Divider(g)...)
		}
		return buf
	}
	open := a.env.Theme.Open(role)
	buf = append(buf, open...)
	for i := 0; i < n; i++ {
		buf = append(buf, glyph...)
	}
	if open != "" {
		buf = append(buf, "\x1b[0m"...)
	}
	return buf
}

func (a *App) verify() {
	shared := a.shared()
	for r := layout.Region(0); r < layout.RegionCount; r++ {
		c := a.comps[r]
		if c == nil || !a.lay.Visible(r) {
			continue
		}
		if a.lay.MergedStatus && (r == layout.RegBottombar || r == layout.RegStatusline) && r != shared {
			continue
		}
		cached := a.lines(r)
		if err := memo.Verify(strconv.Itoa(int(r)), cached, c.View(&a.env, a.box(r))); err != nil {
			panic(err)
		}
	}
}
