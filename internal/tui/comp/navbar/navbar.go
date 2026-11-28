package navbar

import (
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Chrome struct {
	Drawer  bool
	Stacked intent.RightMode
	Rules   bool
}

type state struct {
	title         string
	back, forward bool
	offline       bool
	facts         string
	chrome        Chrome
}

type Model struct {
	rev uint64
	st  state
	buf []byte
}

func New(env *comp.Env) *Model { return &Model{rev: 1} }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) set(st state) {
	if st != m.st {
		m.st = st
		m.rev++
	}
}

func (m *Model) SetChrome(c Chrome) {
	st := m.st
	st.chrome = c
	m.set(st)
}

func (m *Model) SetFacts(s string) {
	st := m.st
	st.facts = s
	m.set(st)
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindRouteChanged, event.KindConnectionChanged}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	st := m.st
	switch e := ev.(type) {
	case event.RouteChanged:
		st.title, st.back, st.forward = e.Title, e.CanBack, e.CanForward
		st.facts = ""
	case event.ConnectionChanged:
		st.offline = !e.Health.Connected
	}
	m.set(st)
	return comp.Effect{}
}

func arrow(ok bool) theme.Role {
	if ok {
		return theme.TextStrong
	}
	return theme.TextDisabled
}

func (m *Model) facts(env *comp.Env) (string, theme.Role) {
	st := m.st
	switch {
	case st.chrome.Stacked == intent.RightUpNext:
		return env.Text.T(i18n.ChromeUpNext) + " ›", theme.TextMuted
	case st.chrome.Stacked == intent.RightLyrics:
		return env.Text.T(i18n.ChromeLyrics) + " ›", theme.TextMuted
	case st.offline:
		return env.Text.T(i18n.ChromeOffline), theme.Warning
	}
	return st.facts, theme.TextMuted
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	st := m.st
	r := text.NewRow(m.buf, box.W)
	r.Space(1)
	if st.chrome.Drawer {
		r.Paint(env.Theme, theme.TextMuted, "≡", 1)
		r.Space(1)
	}
	r.Paint(env.Theme, arrow(st.back), "‹", 1)
	r.Space(1)
	r.Paint(env.Theme, arrow(st.forward), "›", 1)
	r.Space(2)
	facts, role := m.facts(env)
	fw := 0
	if facts != "" {
		fw = min(text.Width(facts), max(r.Left()/2-1, 0))
	}
	tw := r.Left() - 1
	if fw > 0 {
		tw -= fw + 2
	}
	titleRole := theme.TextStrong
	if box.Focused && !st.chrome.Rules {
		titleRole = theme.FocusMark
	}
	r.Paint(env.Theme, titleRole, st.title, max(tw, 0))
	if fw > 0 {
		r.Space(r.Left() - fw - 1)
		r.Paint(env.Theme, role, facts, fw)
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

var _ comp.Subscriber = (*Model)(nil)
