package app

import (
	"math/bits"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/tui/comp"
)

const maxEventsPerUpdate = 256

func (a *App) pump(out svc.Out) {
	if out.Cmd != nil {
		a.cmds = append(a.cmds, out.Cmd)
	}
	a.queue = append(a.queue, out.Events...)
	if a.pumping {
		return
	}
	a.pumping = true
	for i := 0; i < len(a.queue); i++ {
		if i == maxEventsPerUpdate {
			if a.deps.Strict {
				panic("app: event cascade exceeded 256 events in one update")
			}
			a.fanout(event.Notice{Source: "app", Severity: event.SevBug})
			break
		}
		ev := a.queue[i]
		a.root(ev)
		k := ev.Kind()
		if k >= event.KindCount {
			continue
		}
		for _, id := range a.svcSubs[k] {
			o := a.svcs[id].OnEvent(ev)
			if o.Cmd != nil {
				a.cmds = append(a.cmds, o.Cmd)
			}
			a.queue = append(a.queue, o.Events...)
		}
		a.fanout(ev)
	}
	clear(a.queue)
	a.queue = a.queue[:0]
	a.pumping = false
}

func (a *App) fanout(ev event.Event) {
	for m := a.subs[ev.Kind()]; m != 0; m &= m - 1 {
		h, ok := a.comps[bits.TrailingZeros16(m)].(comp.Handler)
		if !ok {
			continue
		}
		a.effect(h.Handle(&a.env, ev))
	}
}

func (a *App) effect(e comp.Effect) {
	if e.Cmd != nil {
		a.cmds = append(a.cmds, e.Cmd)
	}
	if e.Intent != nil {
		a.dispatch(e.Intent)
	}
}
