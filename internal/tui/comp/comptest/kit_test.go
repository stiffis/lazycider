package comptest

import (
	"errors"
	"testing"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/text"
)

type stub struct {
	rev   uint64
	label string
	wide  bool
}

func (s *stub) Rev() uint64 { return s.rev }

func (s *stub) View(env *comp.Env, box comp.Box) []string {
	out := make([]string, box.H)
	for i := range out {
		w := box.W
		if s.wide {
			w++
		}
		out[i] = env.Theme.Paint(0, text.Fit(s.label, w))
	}
	return out
}

func (s *stub) Handle(env *comp.Env, ev event.Event) comp.Effect {
	if n, ok := ev.(event.RouteChanged); ok && n.Title != s.label {
		s.label = n.Title
		s.rev++
	}
	return comp.Effect{}
}

func (s *stub) Kinds() []event.Kind { return []event.Kind{event.KindRouteChanged} }

func (s *stub) Context() keymap.Context { return keymap.CtxNone }

func (s *stub) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome { return comp.Outcome{} }

func TestKitAcceptsAConformingComponent(t *testing.T) {
	Run(t, Spec{
		New:         func(*comp.Env) comp.Component { return &stub{label: "stub"} },
		Events:      []event.Event{event.RouteChanged{Title: "a"}, event.RouteChanged{Title: "東京事変"}},
		Invocations: []keymap.Invocation{{Action: keymap.ActDown}},
		Hostile:     func(s string) []event.Event { return []event.Event{event.RouteChanged{Title: s}} },
	})
}

func TestKitRejectsAWrongWidth(t *testing.T) {
	env := Env()
	if err := Check(env, &stub{label: "x", wide: true}, comp.Box{W: 10, H: 2}); !errors.Is(err, ErrShape) {
		t.Fatalf("got %v", err)
	}
}

func TestKitRejectsUnsafeEscapes(t *testing.T) {
	env := Env()
	for _, s := range []string{"\x1b[2J", "\x1b]52;c;eA==\x07", "\x1b_Ga=T,t=f,i=5;x\x1b\\", "a‮b", "\x07"} {
		if err := CheckEscapes(env, s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
	if err := CheckEscapes(env, "\x1b[1;38;5;2mok\x1b[0m"); err != nil {
		t.Fatal(err)
	}
}
