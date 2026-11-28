package navbar

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

func TestNavbarComptest(t *testing.T) {
	comptest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return New(env) },
		Events: []event.Event{
			event.RouteChanged{Title: "Favoritos ★", CanBack: true},
			event.RouteChanged{Title: "教育 · 東京事変", CanForward: true},
			event.ConnectionChanged{Health: event.Health{}},
			event.ConnectionChanged{Health: event.Health{Connected: true}},
		},
		Hostile: func(s string) []event.Event { return []event.Event{event.RouteChanged{Title: s}} },
		Seed:    5,
	})
}

func TestNavbarMatchesTheMockups(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, event.RouteChanged{Title: "Favoritos ★"})
	m.SetFacts("64 songs")
	got := ansi.Strip(m.View(env, comp.Box{W: 66, H: 1})[0])
	if want := " ‹ ›  Favoritos ★" + strings.Repeat(" ", 40) + "64 songs "; got != want {
		t.Fatalf("nav row:\n%q\nwant\n%q", got, want)
	}
	m.SetChrome(Chrome{Drawer: true, Stacked: intent.RightUpNext})
	got = ansi.Strip(m.View(env, comp.Box{W: 60, H: 1})[0])
	if !strings.HasPrefix(got, " ≡ ‹ ›  Favoritos ★") || !strings.HasSuffix(got, "Up Next › ") {
		t.Fatalf("stacked nav row: %q", got)
	}
}

func TestNavbarArrowsFollowHistory(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, event.RouteChanged{Title: "Home", CanBack: true})
	line := m.View(env, comp.Box{W: 40, H: 1})[0]
	strong, disabled := env.Theme.Open(theme.TextStrong), env.Theme.Open(theme.TextDisabled)
	if !strings.Contains(line, strong+"‹") || !strings.Contains(line, disabled+"›") {
		t.Fatalf("arrow roles: %q", line)
	}
}

func TestNavbarTitleIsFocusMarkOnlyWithoutRules(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, event.RouteChanged{Title: "Home"})
	focus := env.Theme.Open(theme.FocusMark) + "Home"
	if l := m.View(env, comp.Box{W: 40, H: 1, Focused: true})[0]; !strings.Contains(l, focus) {
		t.Fatalf("focused title without rules: %q", l)
	}
	m.SetChrome(Chrome{Rules: true})
	if l := m.View(env, comp.Box{W: 40, H: 1, Focused: true})[0]; strings.Contains(l, focus) {
		t.Fatalf("rules carry the focus, the title must not: %q", l)
	}
}
