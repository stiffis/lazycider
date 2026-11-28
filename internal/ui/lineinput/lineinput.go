package lineinput

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/text"
	uitext "github.com/stiffis/lazycider/internal/ui/text"
)

const (
	MaxRunes    = 256
	HistorySize = 100
	maskRune    = '•'
)

type Source interface {
	Complete(line string) []string
}

type History struct {
	items  []string
	max    int
	reject func(string) bool
}

func NewHistory(n int) *History {
	if n <= 0 {
		n = HistorySize
	}
	return &History{max: n}
}

func (h *History) Add(s string) {
	if h == nil || strings.TrimSpace(s) == "" || h.reject != nil && h.reject(s) {
		return
	}
	if n := len(h.items); n > 0 && h.items[n-1] == s {
		return
	}
	h.items = append(h.items, s)
	if len(h.items) > h.max {
		h.items = append(h.items[:0], h.items[len(h.items)-h.max:]...)
	}
}

func (h *History) Len() int {
	if h == nil {
		return 0
	}
	return len(h.items)
}

func (h *History) At(i int) string { return h.items[len(h.items)-1-i] }

type Options struct {
	Masked          bool
	History         *History
	Source          Source
	CancelOnEmptyBS bool
	Max             int
}

type Event uint8

const (
	EventNone Event = iota
	EventChanged
	EventSubmit
	EventEscape
	EventCancel
	EventNextMatch
	EventPrevMatch
)

type Result struct {
	Event Event
	Value string
}

type Model struct {
	buf    []rune
	cur    int
	opts   Options
	rev    uint64
	hist   int
	prefix string
	cands  []string
	cand   int
	base   []rune
}

func New() *Model { return &Model{hist: -1} }

func (m *Model) max() int {
	if m.opts.Max > 0 {
		return min(m.opts.Max, MaxRunes)
	}
	return MaxRunes
}

func (m *Model) Reset(value string, o Options) {
	m.opts = o
	m.buf = m.buf[:0]
	m.cur = 0
	m.hist = -1
	m.cands, m.base = nil, nil
	m.insert(value)
	m.rev++
}

func (m *Model) Value() string { return string(m.buf) }

func (m *Model) Cursor() int { return m.cur }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Masked() bool { return m.opts.Masked }

func (m *Model) Candidates() ([]string, int) { return m.cands, m.cand }

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
	return text.Truncate(text.Sanitize(s), MaxRunes)
}

func (m *Model) insert(s string) bool {
	rs := []rune(clean(s))
	if room := m.max() - len(m.buf); len(rs) > room {
		rs = rs[:max(0, room)]
	}
	if len(rs) == 0 {
		return false
	}
	m.buf = append(m.buf[:m.cur], append(rs, m.buf[m.cur:]...)...)
	m.cur += len(rs)
	return true
}

func (m *Model) Insert(s string) Result {
	if m.insert(s) {
		return m.changed()
	}
	return Result{}
}

func (m *Model) changed() Result {
	m.rev++
	m.hist = -1
	m.cands, m.base = nil, nil
	return Result{Event: EventChanged, Value: string(m.buf)}
}

func (m *Model) moved() Result {
	m.rev++
	return Result{}
}

func word(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

func (m *Model) wordLeft() int {
	i := m.cur
	for i > 0 && !word(m.buf[i-1]) {
		i--
	}
	for i > 0 && word(m.buf[i-1]) {
		i--
	}
	return i
}

func (m *Model) wordRight() int {
	i := m.cur
	for i < len(m.buf) && word(m.buf[i]) {
		i++
	}
	for i < len(m.buf) && !word(m.buf[i]) {
		i++
	}
	return i
}

func (m *Model) set(rs []rune) Result {
	m.buf = append(m.buf[:0], rs...)
	m.cur = len(m.buf)
	m.rev++
	return Result{Event: EventChanged, Value: string(m.buf)}
}

func (m *Model) history(step int, filtered bool) Result {
	h := m.opts.History
	if m.opts.Masked || h.Len() == 0 {
		return Result{}
	}
	if m.hist == -1 {
		m.prefix = string(m.buf)
	}
	for i := m.hist + step; i >= -1 && i < h.Len(); i += step {
		if i == -1 {
			m.hist = -1
			return m.set([]rune(m.prefix))
		}
		if s := h.At(i); !filtered || strings.HasPrefix(s, m.prefix) {
			m.hist = i
			return m.set([]rune(s))
		}
	}
	return Result{}
}

func (m *Model) complete(step int) Result {
	if m.opts.Source == nil || m.opts.Masked {
		return Result{}
	}
	if m.cands == nil {
		m.base = append([]rune(nil), m.buf...)
		m.cands = m.opts.Source.Complete(string(m.buf))
		if len(m.cands) == 0 {
			m.cands = nil
			return Result{}
		}
		m.cand = -1
	}
	m.cand = (m.cand + step + len(m.cands) + 1) % (len(m.cands) + 1)
	if m.cand == len(m.cands) {
		m.cand = -1
	}
	if m.cand == -1 {
		return m.keepCands(m.base)
	}
	return m.keepCands([]rune(clean(m.cands[m.cand])))
}

func (m *Model) keepCands(rs []rune) Result {
	cands, cand, base := m.cands, m.cand, m.base
	r := m.set(rs)
	m.cands, m.cand, m.base = cands, cand, base
	return r
}

func (m *Model) Update(msg tea.KeyMsg) Result {
	if msg.Paste {
		return m.Insert(string(msg.Runes))
	}
	switch msg.Type {
	case tea.KeyRunes:
		return m.Insert(string(msg.Runes))
	case tea.KeySpace:
		return m.Insert(" ")
	case tea.KeyEnter, tea.KeyCtrlJ:
		v := string(m.buf)
		if !m.opts.Masked {
			m.opts.History.Add(v)
		}
		m.rev++
		return Result{Event: EventSubmit, Value: v}
	case tea.KeyEsc:
		m.rev++
		return Result{Event: EventEscape, Value: string(m.buf)}
	case tea.KeyBackspace, tea.KeyCtrlH:
		if len(m.buf) == 0 {
			if m.opts.CancelOnEmptyBS {
				m.rev++
				return Result{Event: EventCancel}
			}
			return Result{}
		}
		if m.cur == 0 {
			return Result{}
		}
		m.buf = append(m.buf[:m.cur-1], m.buf[m.cur:]...)
		m.cur--
		return m.changed()
	case tea.KeyDelete:
		if m.cur >= len(m.buf) {
			return Result{}
		}
		m.buf = append(m.buf[:m.cur], m.buf[m.cur+1:]...)
		return m.changed()
	case tea.KeyCtrlW:
		i := m.wordLeft()
		if i == m.cur {
			return Result{}
		}
		m.buf = append(m.buf[:i], m.buf[m.cur:]...)
		m.cur = i
		return m.changed()
	case tea.KeyCtrlU:
		if m.cur == 0 {
			return Result{}
		}
		m.buf = append(m.buf[:0], m.buf[m.cur:]...)
		m.cur = 0
		return m.changed()
	case tea.KeyLeft:
		if m.cur > 0 {
			m.cur--
			return m.moved()
		}
	case tea.KeyRight:
		if m.cur < len(m.buf) {
			m.cur++
			return m.moved()
		}
	case tea.KeyCtrlLeft:
		m.cur = m.wordLeft()
		return m.moved()
	case tea.KeyCtrlRight:
		m.cur = m.wordRight()
		return m.moved()
	case tea.KeyCtrlB, tea.KeyHome:
		m.cur = 0
		return m.moved()
	case tea.KeyCtrlE, tea.KeyEnd:
		m.cur = len(m.buf)
		return m.moved()
	case tea.KeyUp:
		return m.history(1, true)
	case tea.KeyDown:
		return m.history(-1, true)
	case tea.KeyCtrlP:
		if m.cands != nil {
			return m.complete(-1)
		}
		return m.history(1, false)
	case tea.KeyCtrlN:
		if m.cands != nil {
			return m.complete(1)
		}
		return m.history(-1, false)
	case tea.KeyTab:
		return m.complete(1)
	case tea.KeyShiftTab:
		return m.complete(-1)
	case tea.KeyCtrlG:
		return Result{Event: EventNextMatch, Value: string(m.buf)}
	case tea.KeyCtrlT:
		return Result{Event: EventPrevMatch, Value: string(m.buf)}
	}
	return Result{}
}

func cells(rs []rune) int {
	n := 0
	for _, r := range rs {
		n += uitext.Width(string(r))
	}
	return n
}

func (m *Model) View(w int) (string, int) {
	return window(m.buf, m.cur, w, m.opts.Masked)
}

func Window(value string, cursor, w int, masked bool) (string, int) {
	rs := []rune(value)
	return window(rs, min(max(cursor, 0), len(rs)), w, masked)
}

func window(rs []rune, cur, w int, masked bool) (string, int) {
	if w <= 0 {
		return "", 0
	}
	if masked {
		rs = []rune(strings.Repeat(string(maskRune), len(rs)))
	}
	start := 0
	for start < cur && cells(rs[start:cur]) >= w {
		start++
	}
	end, used := start, 0
	for end < len(rs) {
		cw := uitext.Width(string(rs[end]))
		if used+cw > w {
			break
		}
		used += cw
		end++
	}
	return string(rs[start:end]), cells(rs[start:cur])
}
