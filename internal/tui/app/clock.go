package app

import (
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/tui/comp"
)

const minFrame = 20 * time.Millisecond

type frameMsg time.Time

type frameClock struct {
	gen       atomic.Uint64
	at        time.Time
	armed     bool
	clearing  string
	clearOnce bool
	trailRev  uint64
	trail     string
}

func (a *App) deadline() (time.Time, bool) {
	at, ok := a.keys.Deadline()
	for _, c := range a.comps {
		t, isTicker := c.(comp.Ticker)
		if !isTicker {
			continue
		}
		if d, due := t.Deadline(); due && (!ok || d.Before(at)) {
			at, ok = d, true
		}
	}
	return at, ok
}

func (a *App) onFrame(now time.Time) {
	a.clock.armed = false
	a.keys.Expire(now)
	for _, c := range a.comps {
		t, isTicker := c.(comp.Ticker)
		if !isTicker {
			continue
		}
		if d, due := t.Deadline(); due && !d.After(now) {
			t.Tick(&a.env, now)
		}
	}
}

func (a *App) rearmClock() tea.Cmd {
	a.syncChrome()
	at, ok := a.deadline()
	if !ok || a.quitting {
		return nil
	}
	if a.clock.armed && !at.Before(a.clock.at) {
		return nil
	}
	d := max(at.Sub(a.deps.Clock.Now()), minFrame)
	a.clock.at, a.clock.armed = at, true
	gen := a.clock.gen.Add(1)
	live := &a.clock.gen
	return tea.Tick(d, func(t time.Time) tea.Msg {
		if live.Load() != gen {
			return nil
		}
		return frameMsg(t)
	})
}
