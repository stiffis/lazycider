package app

import "github.com/stiffis/lazycider/internal/ui/layout"

type focusState struct {
	pane layout.Region
	rev  uint64
}

func (a *App) focusOrder() []layout.Region {
	order := make([]layout.Region, 0, 3)
	for _, r := range []layout.Region{layout.RegSidebar, layout.RegPage, layout.RegRight} {
		if a.lay.Visible(r) {
			order = append(order, r)
		}
	}
	return order
}

func (a *App) moveFocus(delta int) {
	order := a.focusOrder()
	at := -1
	for i, r := range order {
		if r == a.focus.pane {
			at = i
		}
	}
	if at < 0 {
		return
	}
	next := min(max(at+delta, 0), len(order)-1)
	if next == at {
		return
	}
	a.focus.pane = order[next]
	a.focus.rev++
	a.keys.Reset()
	if a.lopts.Focus != a.focus.pane {
		a.relayout()
	}
}
