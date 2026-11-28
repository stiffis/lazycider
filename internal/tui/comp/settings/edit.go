package settings

import (
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
)

const editMax = 512

type Editor interface {
	Editing() bool
	EditKey(env *comp.Env, msg tea.KeyMsg) comp.Outcome
}

type stage struct {
	on    bool
	line  int
	path  config.Path
	value string
}

type editor struct {
	in    *lineinput.Model
	open  bool
	draft bool
	line  int
	path  config.Path
	err   string
}

func staged(p config.Path) bool { return p == config.PathBackendKind }

func (m *Model) textRow(l line) bool {
	return !l.header && l.field.Kind == rowField && config.SpecOf(l.field.Path).Kind == config.KindString
}

func (m *Model) locked(p config.Path) bool { return m.eff.SourceOf(p) == config.SourceEnv }

func (m *Model) drop() {
	if m.stage.on || m.ed.open || m.ed.draft {
		m.stage = stage{}
		m.ed.open, m.ed.draft, m.ed.err = false, false, ""
		m.touch()
	}
}

func (m *Model) stageStep(l line, n int) comp.Outcome {
	spec := config.SpecOf(l.field.Path)
	cur := config.Format(&m.eff.Settings, l.field.Path)
	if m.stage.on && m.stage.line == m.cursor {
		cur = m.stage.value
	}
	i := 0
	for j, v := range spec.Values {
		if v == cur {
			i = j
		}
	}
	k := len(spec.Values)
	next := spec.Values[((i+n)%k+k)%k]
	m.stage = stage{on: next != config.Format(&m.eff.Settings, l.field.Path), line: m.cursor, path: l.field.Path, value: next}
	m.touch()
	return comp.Outcome{Handled: true}
}

func (m *Model) applyStage() comp.Outcome {
	p := config.Patch{Path: m.stage.path, Value: m.stage.value}
	m.stage = stage{}
	m.touch()
	return set(p)
}

func (m *Model) openEditor(l line, empty bool) comp.Outcome {
	if !m.textRow(l) || m.locked(l.field.Path) {
		return comp.Outcome{Handled: true}
	}
	if m.ed.in == nil {
		m.ed.in = lineinput.New()
	}
	v := config.Format(&m.eff.Settings, l.field.Path)
	if m.ed.draft && m.ed.line == m.cursor {
		v = m.ed.in.Value()
	}
	if empty {
		v = ""
	}
	m.ed.in.Reset(v, lineinput.Options{Max: editMax})
	m.ed.open, m.ed.draft, m.ed.err = true, false, ""
	m.ed.line, m.ed.path = m.cursor, l.field.Path
	m.touch()
	return comp.Outcome{Handled: true}
}

func (m *Model) Editing() bool { return m.ed.open }

func (m *Model) EditKey(env *comp.Env, msg tea.KeyMsg) comp.Outcome {
	if !m.ed.open {
		return comp.Outcome{}
	}
	res := m.ed.in.Update(msg)
	switch res.Event {
	case lineinput.EventSubmit:
		v, err := config.Validate(m.ed.path, res.Value, &m.eff.Settings)
		if err != nil {
			m.ed.err = reason(err)
			m.touch()
			return comp.Outcome{Handled: true}
		}
		m.ed.open, m.ed.err = false, ""
		m.touch()
		return set(config.Patch{Path: m.ed.path, Value: v})
	case lineinput.EventEscape, lineinput.EventCancel:
		m.ed.open, m.ed.err = false, ""
		m.ed.draft = res.Value != config.Format(&m.eff.Settings, m.ed.path)
		m.touch()
	default:
		m.touch()
	}
	return comp.Outcome{Handled: true}
}

func reason(err error) string {
	var fe *config.FieldError
	if errors.As(err, &fe) {
		return fe.Reason
	}
	return "invalid"
}

func (m *Model) editValue(w int) string {
	v, cur := m.ed.in.View(max(w-1, 1))
	rs := []rune(v)
	cur = max(0, min(cur, len(rs)))
	return string(rs[:cur]) + "▏" + string(rs[cur:])
}

var _ Editor = (*Model)(nil)
