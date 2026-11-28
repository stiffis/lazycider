package comptest

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const placeholder = 0x10eeee

type Spec struct {
	New         func(env *comp.Env) comp.Component
	Boxes       []comp.Box
	Events      []event.Event
	Invocations []keymap.Invocation
	Hostile     func(s string) []event.Event
	Steps       int
	Seed        uint64
}

func Env() *comp.Env {
	return &comp.Env{
		Theme: theme.Compile(theme.Spec{}, termenv.TrueColor),
		Text:  i18n.Load("en"),
		Caps:  ^caps.Set(0),
		Hints: keymap.NewHints(keymap.Bootstrap()),
		Img:   image.NewRenderer(image.ModeOff, image.Caps{}),
		Clock: clock.NewFake(time.Unix(1_700_000_000, 0)),
		Rev:   1,
	}
}

func HostileStrings() []string {
	return []string{
		"\x1b]52;c;SGVsbG8=\x07",
		"\x1b[2J\x1b[H",
		"\x1b_Ga=T,t=f;L3RtcC94\x1b\\",
		"‮evil‬ ⁦x⁩",
		"bell\x07 del\x7f c1\u009b",
		strings.Repeat("長いタイトル", 1700),
	}
}

func defaultBoxes() []comp.Box {
	return []comp.Box{{W: 1, H: 1}, {W: 20, H: 3}, {W: 60, H: 11, Focused: true}, {W: 120, H: 35}}
}

var ErrShape = errors.New("comptest: wrong view shape")

func imageLine(s string) bool {
	return strings.ContainsRune(s, placeholder) || strings.Contains(s, "\x1b_G")
}

func Check(env *comp.Env, c comp.Component, box comp.Box) error {
	if r, ok := c.(comp.Resizer); ok {
		r.Resize(env, box)
	}
	rev := c.Rev()
	lines := c.View(env, box)
	if len(lines) != box.H {
		return fmt.Errorf("%w: %d lines for height %d", ErrShape, len(lines), box.H)
	}
	for i, l := range lines {
		if imageLine(l) {
			continue
		}
		if w := text.Width(l); w != box.W {
			return fmt.Errorf("%w: line %d is %d cells wide, want %d: %q", ErrShape, i, w, box.W, l)
		}
	}
	if c.Rev() != rev {
		return fmt.Errorf("View changed Rev from %d to %d", rev, c.Rev())
	}
	if again := c.View(env, box); !slices.Equal(lines, again) {
		return errors.New("View is not pure: two calls differ")
	}
	return CheckEscapes(env, strings.Join(lines, "\n"))
}

func apcAllowed(env *comp.Env, body string) bool {
	head, _, _ := strings.Cut(body, ";")
	ok := false
	for _, kv := range strings.Split(head, ",") {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "a":
			if v != "T" && v != "p" && v != "d" {
				return false
			}
		case "t":
			if v != "d" {
				return false
			}
		case "q":
			if v != "2" {
				return false
			}
		case "i":
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil || env.Img == nil || !env.Img.Issued(uint32(n)) {
				return false
			}
			ok = true
		case "m":
			ok = true
		}
	}
	return ok
}

func CheckEscapes(env *comp.Env, s string) error {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\n' {
			continue
		}
		if c < 0x20 && c != 0x1b || c == 0x7f {
			return fmt.Errorf("control byte %#x at %d", c, i)
		}
		if c != 0x1b {
			continue
		}
		rest := s[i+1:]
		switch {
		case strings.HasPrefix(rest, "["):
			j := 1
			for j < len(rest) && (rest[j] >= '0' && rest[j] <= '9' || rest[j] == ';' || rest[j] == ':') {
				j++
			}
			if j >= len(rest) || rest[j] != 'm' {
				return fmt.Errorf("non-SGR CSI at %d: %q", i, rest[:min(len(rest), 12)])
			}
			i += j + 1
		case strings.HasPrefix(rest, "_G"):
			end := strings.Index(rest, "\x1b\\")
			if end < 0 || !apcAllowed(env, rest[2:end]) {
				return fmt.Errorf("graphics escape not allowed at %d", i)
			}
			i += end + 2
		default:
			return fmt.Errorf("escape at %d is neither SGR nor an issued image: %q", i, rest[:min(len(rest), 12)])
		}
	}
	for _, r := range s {
		if r >= 0x80 && r <= 0x9f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return fmt.Errorf("unsafe rune %U in view", r)
		}
	}
	return nil
}

func Run(t *testing.T, s Spec) {
	t.Helper()
	boxes := s.Boxes
	if len(boxes) == 0 {
		boxes = defaultBoxes()
	}
	for _, box := range boxes {
		env := Env()
		c := s.New(env)
		if err := Check(env, c, box); err != nil {
			t.Fatalf("box %+v: %v", box, err)
		}
		fuzz(t, s, env, c, box)
		if s.Hostile != nil {
			hostile(t, s, env, c, box)
		}
	}
}

func apply(env *comp.Env, c comp.Component, ev event.Event) {
	if h, ok := c.(comp.Handler); ok {
		h.Handle(env, ev)
	}
}

func fuzz(t *testing.T, s Spec, env *comp.Env, c comp.Component, box comp.Box) {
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

func hostile(t *testing.T, s Spec, env *comp.Env, c comp.Component, box comp.Box) {
	t.Helper()
	for _, h := range HostileStrings() {
		for _, ev := range s.Hostile(h) {
			apply(env, c, ev)
		}
		if err := Check(env, c, box); err != nil {
			t.Fatalf("hostile %q box %+v: %v", h[:min(len(h), 24)], box, err)
		}
	}
}
