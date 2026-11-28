package app

import (
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/playback"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func (a *App) dispatch(in intent.Intent) {
	switch in := in.(type) {
	case intent.Quit:
		a.quit(in)
	case intent.Open:
		a.navigate(a.router.Open(in.Route))
	case intent.Back:
		if c, ok := a.router.Back(max(in.N, 1)); ok {
			a.navigate(c)
		}
	case intent.Forward:
		if c, ok := a.router.Forward(max(in.N, 1)); ok {
			a.navigate(c)
		}
	case intent.Search:
		a.navigate(a.router.Open(intent.Route{Page: intent.PageSearch, Query: in.Text}))
		a.pump(a.cat.Search(in.Text))
	case intent.Play:
		a.pump(a.play.Do(playback.Action{Kind: playback.ActPlay, Req: in.Req}))
	case intent.Transport:
		if act, ok := transportAction(in); ok {
			a.pump(a.play.Do(act))
		}
	case intent.ShowRight:
		a.showRight(in.Mode)
	}
}

func (a *App) quit(q intent.Quit) {
	if a.quitting {
		return
	}
	if !q.Save {
		a.quitting = true
		a.cmds = append(a.cmds, a.quitCmd())
		return
	}
	out := a.per.SaveAndQuit()
	if out.Cmd == nil && len(out.Events) == 0 {
		out.Events = []event.Event{event.StateSaved{Quit: true}}
	}
	a.pump(out)
}

func (a *App) navigate(c comp.Component) {
	if c == nil {
		return
	}
	a.setRegion(int(layout.RegPage), c)
	rt, _ := a.router.Current()
	a.pump(svc.Out{Events: []event.Event{event.RouteChanged{Route: rt, CanBack: a.router.CanBack(), CanForward: a.router.CanForward()}}})
}

func (a *App) showRight(m intent.RightMode) {
	if m == a.right {
		return
	}
	if m != intent.RightClosed && m != a.rightIn {
		shown, hidden := a.comps[layout.RegRight], a.comps[regHidden]
		a.setRegion(int(layout.RegRight), hidden)
		a.setRegion(regHidden, shown)
		a.rightIn = m
	}
	a.right = m
	if m == intent.RightClosed && a.focus.pane == layout.RegRight {
		a.focus.pane = layout.RegPage
		a.focus.rev++
	}
	a.relayout()
	a.pump(a.play.SetVisibility(a.visibility()))
	a.pump(a.lyr.SetVisible(m == intent.RightLyrics))
}

func transportAction(t intent.Transport) (playback.Action, bool) {
	switch t.Op {
	case intent.OpPlayPause:
		return playback.Action{Kind: playback.ActPlayPause}, true
	case intent.OpNext:
		return playback.Action{Kind: playback.ActNext}, true
	case intent.OpPrevious:
		return playback.Action{Kind: playback.ActPrevious}, true
	case intent.OpVolume:
		return playback.Action{Kind: playback.ActVolume, Delta: t.Delta}, true
	case intent.OpSetVolume:
		return playback.Action{Kind: playback.ActSetVolume, Value: t.Value}, true
	case intent.OpToggleShuffle:
		return playback.Action{Kind: playback.ActToggleShuffle}, true
	case intent.OpCycleRepeat:
		return playback.Action{Kind: playback.ActCycleRepeat}, true
	case intent.OpToggleAutoplay:
		return playback.Action{Kind: playback.ActToggleAutoplay}, true
	case intent.OpSeek:
		return playback.Action{Kind: playback.ActSeek, Pos: t.Pos}, true
	case intent.OpQueueRemove:
		return playback.Action{Kind: playback.ActQueueRemove, From: t.N}, true
	case intent.OpQueueClear:
		return playback.Action{Kind: playback.ActQueueClear}, true
	}
	return playback.Action{}, false
}
