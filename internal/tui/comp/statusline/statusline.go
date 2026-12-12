package statusline

import (
	"strconv"
	"time"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	core "github.com/stiffis/lazycider/internal/text"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const (
	MaxRunes   = 256
	maxArgs    = 4
	errorTTL   = 8 * time.Second
	infoTTL    = 4 * time.Second
	stackDepth = 4
)

type Message struct {
	Source   string
	Severity event.Severity
	Key      i18n.Key
	Args     []string
	Expiry   time.Time
	Text     string
}

type Prompt struct {
	Active bool
	Prefix string
	Line   *lineinput.Model
	Rev    uint64
}

type Input struct {
	Mode     keymap.Mode
	Prompt   Prompt
	Confirm  string
	WhichKey string
	Showcmd  string
	Ruler    string
	Trailer  string
}

type conn struct {
	known     bool
	connected bool
	ever      bool
	backend   string
	retry     time.Time
	secs      int
}

type Model struct {
	rev   uint64
	in    Input
	msgs  []Message
	conn  conn
	now   time.Time
	buf   []byte
	trail []byte
}

func New(env *comp.Env) *Model { return &Model{rev: 1} }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Messages() []Message { return m.msgs }

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindNotice, event.KindConnectionChanged, event.KindModeChanged, event.KindKeysPending, event.KindStateSaved, event.KindControlFailed}
}

func (m *Model) SetInput(in Input) {
	if in != m.in {
		m.in = in
		m.rev++
	}
}

func (m *Model) Active() bool {
	in := m.in
	return in.Prompt.Active || in.Confirm != "" || in.Mode != keymap.ModeNormal && in.Mode != keymap.ModeOperator ||
		in.WhichKey != "" || in.Showcmd != "" || len(m.msgs) > 0 || m.conn.known && !m.conn.connected
}

func ttl(sev event.Severity, d time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	if sev >= event.SevWarn {
		return errorTTL
	}
	return infoTTL
}

func capArg(s string) string { return core.Clean(core.Truncate(s, MaxRunes*4), MaxRunes) }

func Store(cat *i18n.Catalog, n event.Notice, now time.Time) Message {
	args := n.Args
	if len(args) > maxArgs {
		args = args[:maxArgs]
	}
	clean := make([]string, len(args))
	for i, a := range args {
		clean[i] = capArg(a)
	}
	msg := Message{Source: capArg(n.Source), Severity: n.Severity, Key: n.Key, Args: clean, Expiry: now.Add(ttl(n.Severity, n.TTL))}
	switch {
	case n.Severity == event.SevBug:
		msg.Text = cat.T(i18n.ChromeInternalError)
	default:
		msg.Text = cat.F(n.Key, clean...)
		if len(clean) > 0 {
			if count, err := strconv.Atoi(clean[0]); err == nil {
				msg.Text = cat.P(n.Key, count, clean...)
			}
		}
	}
	msg.Text = core.Clean(msg.Text, MaxRunes)
	return msg
}

func (m *Model) push(msg Message) {
	if len(m.msgs) == stackDepth {
		copy(m.msgs, m.msgs[1:])
		m.msgs = m.msgs[:stackDepth-1]
	}
	m.msgs = append(m.msgs, msg)
	m.rev++
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	now := env.Clock.Now()
	switch e := ev.(type) {
	case event.Notice:
		m.push(Store(env.Text, e, now))
	case event.ControlFailed:
		m.push(Store(env.Text, event.Notice{Source: "playback", Severity: event.SevError, Key: i18n.ChromeControlFailed, Args: []string{e.Action}}, now))
	case event.StateSaved:
		if e.Err != nil {
			m.push(Store(env.Text, event.Notice{Source: "persist", Severity: event.SevError, Key: i18n.ChromeSaveFailed}, now))
		}
	case event.ConnectionChanged:
		c := conn{known: true, connected: e.Health.Connected, ever: e.Health.EverConnected, backend: capArg(e.Backend), retry: e.Health.RetryAt}
		c.secs = retrySecs(c, now)
		if c != m.conn {
			m.conn = c
			m.rev++
		}
	case event.ModeChanged:
		in := m.in
		in.Mode = keymap.Mode(e.Mode)
		m.SetInput(in)
	case event.KeysPending:
		in := m.in
		in.Showcmd = capArg(e.Text)
		m.SetInput(in)
	}
	return comp.Effect{}
}

func retrySecs(c conn, now time.Time) int {
	if c.connected || c.retry.IsZero() || !c.retry.After(now) {
		return 0
	}
	return int((c.retry.Sub(now) + time.Second - 1) / time.Second)
}

func (m *Model) Deadline() (time.Time, bool) {
	var at time.Time
	ok := false
	for _, msg := range m.msgs {
		if !ok || msg.Expiry.Before(at) {
			at, ok = msg.Expiry, true
		}
	}
	if m.conn.secs > 0 {
		next := m.conn.retry.Add(-time.Duration(m.conn.secs-1) * time.Second)
		if !ok || next.Before(at) {
			at, ok = next, true
		}
	}
	return at, ok
}

func (m *Model) Tick(env *comp.Env, now time.Time) {
	kept := m.msgs[:0]
	for _, msg := range m.msgs {
		if msg.Expiry.After(now) {
			kept = append(kept, msg)
		}
	}
	if len(kept) != len(m.msgs) {
		clear(m.msgs[len(kept):])
		m.msgs = kept
		m.rev++
	}
	if s := retrySecs(m.conn, now); s != m.conn.secs {
		m.conn.secs = s
		m.rev++
	}
}

func (m *Model) DismissErrors() {
	kept := m.msgs[:0]
	for _, msg := range m.msgs {
		if msg.Severity < event.SevWarn {
			kept = append(kept, msg)
		}
	}
	if len(kept) != len(m.msgs) {
		clear(m.msgs[len(kept):])
		m.msgs = kept
		m.rev++
	}
}

func sevRole(s event.Severity) theme.Role {
	switch s {
	case event.SevSuccess:
		return theme.Success
	case event.SevWarn:
		return theme.Warning
	case event.SevError, event.SevBug:
		return theme.Error
	}
	return theme.Info
}

func (m *Model) chip(env *comp.Env, short bool) (string, theme.Role) {
	c := m.conn
	switch {
	case !c.known:
		return "", theme.Text
	case c.connected:
		if short || c.backend == "" {
			return "●", theme.Success
		}
		return "● " + c.backend, theme.Success
	case !c.ever && c.secs == 0:
		return "◌ " + env.Text.T(i18n.ChromeConnecting), theme.Warning
	case c.secs > 0:
		return "○ " + env.Text.F(i18n.ChromeOfflineRetry, strconv.Itoa(c.secs)), theme.Error
	}
	return "○ " + env.Text.T(i18n.ChromeOffline), theme.Error
}

func (m *Model) left(env *comp.Env) (string, theme.Role) {
	in := m.in
	switch {
	case in.Prompt.Active:
		return in.Prompt.Prefix, theme.Text
	case in.Confirm != "":
		return in.Confirm, theme.Warning
	case in.Mode == keymap.ModeInsert:
		return env.Text.T(i18n.ChromeModeInsert), theme.TextStrong
	case in.Mode == keymap.ModeVisual:
		return env.Text.T(i18n.ChromeModeVisual), theme.TextStrong
	case in.Mode == keymap.ModeConfirm:
		return env.Text.T(i18n.ChromeModeConfirm), theme.Warning
	case in.WhichKey != "":
		return in.WhichKey, theme.TextMuted
	case len(m.msgs) > 0:
		msg := m.msgs[len(m.msgs)-1]
		return msg.Text, sevRole(msg.Severity)
	}
	return "", theme.Text
}

type part struct {
	s    string
	role theme.Role
}

func (m *Model) rights(env *comp.Env, w int) []part {
	in := m.in
	chip, chipRole := m.chip(env, false)
	parts := []part{{in.Showcmd, theme.PendingKeys}, {chip, chipRole}, {in.Ruler, theme.TextMuted}, {in.Trailer, theme.TextMuted}}
	budget := w / 2
	total := func() int {
		n := 0
		for _, p := range parts {
			if p.s != "" {
				n += text.Width(p.s) + 2
			}
		}
		return n
	}
	if total() > budget && parts[2].s != "" {
		parts[2].s = ""
	}
	if total() > budget && m.conn.connected {
		parts[1].s, parts[1].role = m.chip(env, true)
	}
	return parts
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	r := text.NewRow(m.buf, box.W)
	r.Space(1)
	rights := m.rights(env, box.W)
	rw := 0
	for _, p := range rights {
		if p.s != "" {
			rw += text.Width(p.s) + 2
		}
	}
	rw = min(rw, max(box.W-1, 0))
	s, role := m.left(env)
	lw := max(r.Left()-rw-1, 0)
	if m.in.Prompt.Active {
		m.prompt(env, &r, lw)
	} else {
		r.Paint(env.Theme, role, s, lw)
	}
	r.Space(r.Left() - rw)
	for _, p := range rights {
		if p.s == "" {
			continue
		}
		pw := min(text.Width(p.s), r.Left()-2)
		if pw <= 0 {
			break
		}
		r.Paint(env.Theme, p.role, p.s, pw)
		r.Space(2)
	}
	line := r.Bytes()
	m.buf = line[:0]
	out := make([]string, box.H)
	out[0] = string(line)
	pad := text.Pad("", box.W)
	for i := 1; i < len(out); i++ {
		out[i] = pad
	}
	return out
}

func (m *Model) prompt(env *comp.Env, r *text.Row, w int) {
	p := m.in.Prompt
	pw := min(text.Width(p.Prefix), w)
	r.Paint(env.Theme, theme.TextStrong, p.Prefix, pw)
	w -= pw
	if w <= 0 || p.Line == nil {
		r.Space(w)
		return
	}
	value, caret := p.Line.View(w)
	rs := []rune(value)
	caret = min(max(caret, 0), len(rs))
	before := string(rs[:caret])
	bw := min(text.Width(before), w)
	r.Paint(env.Theme, theme.Text, before, bw)
	w -= bw
	if w <= 0 {
		return
	}
	at, after := " ", ""
	if caret < len(rs) {
		at, after = string(rs[caret]), string(rs[caret+1:])
	}
	aw := min(max(text.Width(at), 1), w)
	r.Paint(env.Theme, theme.Selection, at, aw)
	w -= aw
	r.Paint(env.Theme, theme.Text, after, w)
}

var (
	_ comp.Subscriber = (*Model)(nil)
	_ comp.Ticker     = (*Model)(nil)
)
