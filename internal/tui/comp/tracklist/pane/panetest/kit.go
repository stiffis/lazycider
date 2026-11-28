package panetest

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/text"
)

func Visible(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == ';' || s[j] == ':') {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				i = j
				continue
			}
		case '_':
			if end := strings.Index(s[i:], "\x1b\\"); end > 0 {
				i += end + 1
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func Width(s string) int { return text.Width(Visible(s)) }

func Check(env *comp.Env, c comp.Component, box comp.Box) error {
	if r, ok := c.(comp.Resizer); ok {
		r.Resize(env, box)
	}
	rev := c.Rev()
	lines := c.View(env, box)
	if len(lines) != box.H {
		return fmt.Errorf("%w: %d lines for height %d", comptest.ErrShape, len(lines), box.H)
	}
	for i, l := range lines {
		if w := Width(l); w != box.W {
			return fmt.Errorf("%w: line %d is %d cells wide, want %d: %q", comptest.ErrShape, i, w, box.W, l)
		}
	}
	if c.Rev() != rev {
		return fmt.Errorf("View changed Rev from %d to %d", rev, c.Rev())
	}
	if again := c.View(env, box); !slices.Equal(lines, again) {
		return errors.New("View is not pure: two calls differ")
	}
	return comptest.CheckEscapes(env, strings.Join(lines, "\n"))
}

func Boxes() []comp.Box {
	return []comp.Box{{W: 1, H: 1}, {W: 20, H: 3}, {W: 32, H: 12, Focused: true}, {W: 60, H: 11, Focused: true}, {W: 90, H: 30}, {W: 120, H: 35, Focused: true}}
}

func apply(env *comp.Env, c comp.Component, ev event.Event) {
	if h, ok := c.(comp.Handler); ok {
		h.Handle(env, ev)
	}
}

func Run(t *testing.T, s comptest.Spec) {
	t.Helper()
	boxes := s.Boxes
	if len(boxes) == 0 {
		boxes = Boxes()
	}
	for _, box := range boxes {
		env := comptest.Env()
		c := s.New(env)
		if err := Check(env, c, box); err != nil {
			t.Fatalf("box %+v: %v", box, err)
		}
		for _, ev := range s.Events {
			apply(env, c, ev)
		}
		if err := Check(env, c, box); err != nil {
			t.Fatalf("loaded box %+v: %v", box, err)
		}
		fuzz(t, s, env, c, box)
		if s.Hostile != nil {
			for _, h := range comptest.HostileStrings() {
				for _, ev := range s.Hostile(h) {
					apply(env, c, ev)
				}
				if err := Check(env, c, box); err != nil {
					t.Fatalf("hostile %q box %+v: %v", h[:min(len(h), 24)], box, err)
				}
			}
		}
	}
}

func fuzz(t *testing.T, s comptest.Spec, env *comp.Env, c comp.Component, box comp.Box) {
	t.Helper()
	steps := s.Steps
	if steps <= 0 {
		steps = 200
	}
	if len(s.Events) == 0 && len(s.Invocations) == 0 {
		return
	}
	rng := rand.New(rand.NewPCG(s.Seed, 0x6c617a79))
	act, isActor := c.(comp.Actor)
	prev := c.View(env, box)
	rev := c.Rev()
	for i := 0; i < steps; i++ {
		n := rng.IntN(len(s.Events) + len(s.Invocations))
		if n < len(s.Events) {
			apply(env, c, s.Events[n])
		} else if isActor {
			act.Act(env, s.Invocations[n-len(s.Events)])
		}
		if c.Rev() < rev {
			t.Fatalf("step %d: Rev went backwards", i)
		}
		if err := Check(env, c, box); err != nil {
			t.Fatalf("step %d box %+v: %v", i, box, err)
		}
		cur := c.View(env, box)
		if c.Rev() == rev && !slices.Equal(prev, cur) {
			t.Fatalf("step %d: the view changed without a Rev bump", i)
		}
		prev, rev = cur, c.Rev()
	}
}

func Invocations(acts ...keymap.Action) []keymap.Invocation {
	out := make([]keymap.Invocation, 0, 2*len(acts))
	for _, a := range acts {
		out = append(out, keymap.Invocation{Action: a}, keymap.Invocation{Action: a, Count: 3})
	}
	return out
}

func Plain(lines []string) string { return Visible(strings.Join(lines, "\n")) }
