package statusline

import (
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/text"
)

const label = "statusline"

type Model struct {
	rev uint64
}

func New(env *comp.Env) *Model { return &Model{rev: 1} }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, box.H)
	out[0] = text.Fit(label, box.W)
	pad := text.Fit("", box.W)
	for i := 1; i < len(out); i++ {
		out[i] = pad
	}
	return out
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect { return comp.Effect{} }

func (m *Model) Kinds() []event.Kind { return nil }

var _ comp.Subscriber = (*Model)(nil)
