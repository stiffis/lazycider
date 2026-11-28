package help

import (
	"strings"
	"unicode"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const (
	maxBoxW  = 100
	keyCols  = 12
	minBoxW  = 20
	twoColsW = 100
)

type Item struct {
	Keys string
	Text string
}

type Group struct {
	Title string
	Items []Item
}

type Content struct {
	Title  string
	Groups []Group
}

type cell struct {
	keys   string
	text   string
	header bool
}

type row struct {
	left, right cell
	two         bool
}

type Model struct {
	rev     uint64
	content Content
	rows    []row
	rowsW   int
	built   bool
	top     int
	page    int
	pattern string
	match   int
}

func New(env *comp.Env) *Model { return &Model{rev: 1, match: -1} }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Set(c Content) {
	m.content = c
	m.built = false
	m.top = 0
	m.pattern, m.match = "", -1
	m.rev++
}

func (m *Model) Content() Content { return m.content }

func (m *Model) Top() int { return m.top }

func (m *Model) Rows() int { return len(m.rows) }

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect { return comp.Effect{} }

func (m *Model) Kinds() []event.Kind { return nil }

func (m *Model) Context() keymap.Context { return keymap.CtxHelp }

func boxSize(w, h int) (bw, bh int) {
	bw = min(w-4, maxBoxW)
	if bw < minBoxW {
		bw = w
	}
	bh = h - 4
	if bh < 3 {
		bh = h
	}
	return bw, bh
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	bw, bh := boxSize(box.W, box.H)
	m.layout(bw - 4)
	m.page = max(bh-2, 1)
	m.clamp()
}

func (m *Model) clamp() {
	m.top = min(max(m.top, 0), max(len(m.rows)-m.page, 0))
}

func groupCells(g Group) []cell {
	out := make([]cell, 0, len(g.Items)+1)
	out = append(out, cell{text: g.Title, header: true})
	for _, it := range g.Items {
		out = append(out, cell{keys: it.Keys, text: it.Text})
	}
	return out
}

func (m *Model) layout(iw int) {
	if m.built && m.rowsW == iw {
		return
	}
	m.built, m.rowsW = true, iw
	m.rows = m.rows[:0]
	total := 0
	for _, g := range m.content.Groups {
		total += len(g.Items) + 1
	}
	if iw+4 < twoColsW {
		for _, g := range m.content.Groups {
			for _, c := range groupCells(g) {
				m.rows = append(m.rows, row{left: c})
			}
		}
		return
	}
	var left, right []cell
	for _, g := range m.content.Groups {
		cs := groupCells(g)
		if len(left) < (total+1)/2 {
			left = append(left, cs...)
		} else {
			right = append(right, cs...)
		}
	}
	for i := 0; i < max(len(left), len(right)); i++ {
		r := row{two: true}
		if i < len(left) {
			r.left = left[i]
		}
		if i < len(right) {
			r.right = right[i]
		}
		m.rows = append(m.rows, r)
	}
}

func (m *Model) scroll(n int) {
	m.top += n
	m.clamp()
	m.rev++
}

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	n := inv.N()
	switch inv.Action {
	case keymap.ActDown:
		m.scroll(n)
	case keymap.ActUp:
		m.scroll(-n)
	case keymap.ActHalfDown:
		m.scroll(n * max(m.page/2, 1))
	case keymap.ActHalfUp:
		m.scroll(-n * max(m.page/2, 1))
	case keymap.ActPageDown:
		m.scroll(n * m.page)
	case keymap.ActPageUp:
		m.scroll(-n * m.page)
	case keymap.ActFirst:
		m.top = 0
		m.scroll(max(inv.Count-1, 0))
	case keymap.ActLast:
		m.top = len(m.rows)
		m.scroll(0)
	case keymap.ActMatchNext:
		return comp.Outcome{Handled: m.next(n, false)}
	case keymap.ActMatchPrev:
		return comp.Outcome{Handled: m.next(n, true)}
	default:
		return comp.Outcome{}
	}
	return comp.Outcome{Handled: true}
}

func fold(s string, smart bool) string {
	if smart && strings.IndexFunc(s, unicode.IsUpper) >= 0 {
		return s
	}
	return strings.ToLower(s)
}

func (m *Model) hit(i int, pat string, exact bool) bool {
	r := m.rows[i]
	for _, c := range []cell{r.left, r.right} {
		hay := c.keys + " " + c.text
		if !exact {
			hay = strings.ToLower(hay)
		}
		if strings.Contains(hay, pat) {
			return true
		}
	}
	return false
}

func (m *Model) Find(pattern string, backward bool) bool {
	m.pattern = pattern
	m.match = m.top - 1
	if backward {
		m.match = m.top + 1
	}
	return m.next(1, backward)
}

func (m *Model) next(n int, backward bool) bool {
	if m.pattern == "" || len(m.rows) == 0 {
		return false
	}
	pat := fold(m.pattern, true)
	exact := pat == m.pattern && strings.IndexFunc(m.pattern, unicode.IsUpper) >= 0
	step := 1
	if backward {
		step = -1
	}
	at := m.match
	for found := 0; found < n; {
		hit := false
		for k := 1; k <= len(m.rows); k++ {
			i := ((at+step*k)%len(m.rows) + len(m.rows)) % len(m.rows)
			if m.hit(i, pat, exact) {
				at, hit = i, true
				break
			}
		}
		if !hit {
			return false
		}
		found++
	}
	m.match = at
	if at < m.top || at >= m.top+m.page {
		m.top = at
		m.clamp()
	}
	m.rev++
	return true
}

func (m *Model) Pattern() string { return m.pattern }

func paint(env *comp.Env, r theme.Role, s string) string {
	if env == nil || env.Theme == nil {
		return s
	}
	return env.Theme.Paint(r, s)
}

func (m *Model) cellText(env *comp.Env, c cell, w int) string {
	if w <= 0 {
		return ""
	}
	if c.header {
		return paint(env, theme.SectionHeader, text.Fit(c.text, w))
	}
	if c.keys == "" && c.text == "" {
		return text.Pad("", w)
	}
	kw := min(keyCols, w)
	keys := paint(env, theme.TextStrong, text.Fit(" "+fitKeys(c.keys, kw-1), kw))
	return keys + text.Fit(" "+c.text, w-kw)
}

func fitKeys(keys string, w int) string {
	var b strings.Builder
	for i, k := range strings.Fields(keymap.Display(keys)) {
		if i > 0 && b.Len()+1+text.Width(k) > w {
			break
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(k)
	}
	return b.String()
}

func hint(env *comp.Env, a keymap.Action) string {
	if env == nil {
		return ""
	}
	return env.Hints.For(keymap.CtxHelp, a)
}

func (m *Model) footer(env *comp.Env, cat *i18n.Catalog) string {
	f := cat.F(i18n.InputHelpFooter, hint(env, keymap.ActSearchForward), hint(env, keymap.ActClose))
	if len(m.rows) <= m.page {
		return f
	}
	pages := (len(m.rows) + m.page - 1) / m.page
	at := min(m.top/m.page+1, pages)
	if m.top+m.page >= len(m.rows) {
		at = pages
	}
	return cat.F(i18n.InputHelpMore, itoa(at), itoa(pages), hint(env, keymap.ActPageDown)) + " · " + f
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (m *Model) edge(env *comp.Env, left, label, right string, bw int) string {
	if bw < 4 {
		return text.Pad("", bw)
	}
	label = text.Truncate(label, max(bw-6, 0))
	lw := text.Width(label)
	fill := max(bw-lw-5, 0)
	if lw == 0 {
		return paint(env, theme.Divider, left+strings.Repeat("─", bw-2)+right)
	}
	return paint(env, theme.Divider, left+"─ ") + paint(env, theme.FocusMark, label) + paint(env, theme.Divider, " "+strings.Repeat("─", fill)+right)
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, box.H)
	blank := text.Pad("", box.W)
	for i := range out {
		out[i] = blank
	}
	if box.W <= 0 {
		return out
	}
	var cat *i18n.Catalog
	if env != nil {
		cat = env.Text
	}
	if cat == nil {
		cat = i18n.Load("en")
	}
	bw, bh := boxSize(box.W, box.H)
	iw := bw - 4
	m.layout(iw)
	page := max(bh-2, 1)
	top := min(max(m.top, 0), max(len(m.rows)-page, 0))
	x := (box.W - bw) / 2
	y := (box.H - bh) / 2
	lpad, rpad := text.Pad("", x), text.Pad("", box.W-bw-x)
	saved := m.page
	m.page = page
	foot := m.footer(env, cat)
	m.page = saved
	out[y] = lpad + m.edge(env, "╭", m.content.Title, "╮", bw) + rpad
	bar := paint(env, theme.Divider, "│")
	for i := 0; i < bh-2; i++ {
		var body string
		if r := top + i; r < len(m.rows) {
			rw := m.rows[r]
			if rw.two {
				lw := (iw - 1) / 2
				body = m.cellText(env, rw.left, lw) + " " + m.cellText(env, rw.right, iw-lw-1)
			} else {
				body = m.cellText(env, rw.left, iw)
			}
		} else {
			body = text.Pad("", max(iw, 0))
		}
		out[y+1+i] = lpad + bar + " " + body + " " + bar + rpad
	}
	if bh >= 2 {
		out[y+bh-1] = lpad + m.edge(env, "╰", foot, "╯", bw) + rpad
	}
	return out
}

var (
	_ comp.Subscriber = (*Model)(nil)
	_ comp.Actor      = (*Model)(nil)
	_ comp.Resizer    = (*Model)(nil)
)
