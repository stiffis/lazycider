package app

import (
	"strconv"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

type column uint8

const (
	colLeft column = iota
	colCentre
	colRight
	colNone
)

type focusState struct {
	pane layout.Region
	rev  uint64
	prev layout.Region
	mru  [colNone]layout.Region
	in   *inputState
}

func readingOrder() [5]layout.Region {
	return [5]layout.Region{layout.RegSidebar, layout.RegPage, layout.RegPageDetail, layout.RegCover, layout.RegRight}
}

func columnOf(r layout.Region) column {
	switch r {
	case layout.RegSidebar:
		return colLeft
	case layout.RegPage, layout.RegPageDetail:
		return colCentre
	case layout.RegCover, layout.RegRight:
		return colRight
	}
	return colNone
}

func primary(c column) layout.Region {
	switch c {
	case colLeft:
		return layout.RegSidebar
	case colRight:
		return layout.RegRight
	}
	return layout.RegPage
}

func members(c column) []layout.Region {
	switch c {
	case colLeft:
		return []layout.Region{layout.RegSidebar}
	case colCentre:
		return []layout.Region{layout.RegPage, layout.RegPageDetail}
	case colRight:
		return []layout.Region{layout.RegRight, layout.RegCover}
	}
	return nil
}

func (a *App) focusable(r layout.Region) bool {
	return columnOf(r) != colNone && a.lay.Visible(r)
}

func (a *App) focusOrder() []layout.Region {
	order := make([]layout.Region, 0, 5)
	for _, r := range readingOrder() {
		if a.focusable(r) {
			order = append(order, r)
		}
	}
	return order
}

func (a *App) enter(c column) (layout.Region, bool) {
	if m := a.focus.mru[c]; m != 0 && columnOf(m) == c && a.focusable(m) {
		return m, true
	}
	if p := primary(c); a.focusable(p) {
		return p, true
	}
	for _, r := range members(c) {
		if a.focusable(r) {
			return r, true
		}
	}
	return 0, false
}

func (a *App) neighbour(from layout.Region, act keymap.Action) (layout.Region, bool) {
	c := columnOf(from)
	switch act {
	case keymap.ActPaneLeft:
		for n := int(c) - 1; n >= 0; n-- {
			if r, ok := a.enter(column(n)); ok {
				return r, true
			}
		}
	case keymap.ActPaneRight:
		for n := int(c) + 1; n < int(colNone); n++ {
			if r, ok := a.enter(column(n)); ok {
				return r, true
			}
		}
	case keymap.ActPaneDown:
		switch from {
		case layout.RegPage:
			return layout.RegPageDetail, a.focusable(layout.RegPageDetail)
		case layout.RegCover:
			return layout.RegRight, a.focusable(layout.RegRight)
		}
	case keymap.ActPaneUp:
		switch from {
		case layout.RegPageDetail:
			return layout.RegPage, a.focusable(layout.RegPage)
		case layout.RegRight:
			return layout.RegCover, a.focusable(layout.RegCover)
		}
	}
	return 0, false
}

func (a *App) setFocus(r layout.Region) bool {
	if r == a.focus.pane || !a.focusable(r) {
		return false
	}
	a.focus.prev = a.focus.pane
	a.focus.pane = r
	if c := columnOf(r); c != colNone {
		a.focus.mru[c] = r
	}
	a.focus.rev++
	a.keys.Reset()
	if a.lopts.Focus != a.focus.pane {
		a.relayoutInput()
	}
	a.pump(svc.Out{Events: []event.Event{event.FocusChanged{Pane: uint8(r), Rev: a.focus.rev}}})
	return true
}

func (a *App) FocusIfUnmoved(rev uint64, r layout.Region) bool {
	if rev != a.focus.rev {
		return false
	}
	return a.setFocus(r)
}

func (a *App) moveFocus(delta int) {
	a.paneAction(keymap.Invocation{Action: keymap.ActPaneRight, Count: delta})
}

func (a *App) paneAction(inv keymap.Invocation) {
	n := inv.N()
	switch inv.Action {
	case keymap.ActPaneLeft, keymap.ActPaneRight, keymap.ActPaneDown, keymap.ActPaneUp:
		at := a.focus.pane
		for i := 0; i < n; i++ {
			next, ok := a.neighbour(at, inv.Action)
			if !ok {
				break
			}
			at = next
		}
		a.setFocus(at)
	case keymap.ActPaneNext, keymap.ActPanePrev:
		a.cycleFocus(inv)
	case keymap.ActPaneLast:
		a.setFocus(a.focus.prev)
	case keymap.ActPaneTop:
		a.setFocus(layout.RegSidebar)
	case keymap.ActPaneBottom:
		for _, r := range []layout.Region{layout.RegRight, layout.RegPageDetail, layout.RegPage} {
			if a.setFocus(r) || a.focus.pane == r {
				return
			}
		}
	case keymap.ActPaneClose:
		a.closePane()
	case keymap.ActPaneOnly:
		a.togglePaneOnly()
	case keymap.ActPaneNarrower, keymap.ActPaneWider:
		a.resizePane(inv)
	case keymap.ActPaneEqual:
		a.dispatch(intent.SetConfig{Patch: configReset(true)})
		a.dispatch(intent.SetConfig{Patch: configReset(false)})
	}
}

func (a *App) cycleFocus(inv keymap.Invocation) {
	order := a.focusOrder()
	if len(order) == 0 {
		return
	}
	if inv.Action == keymap.ActPaneNext && inv.Count > 0 {
		a.setFocus(order[min(inv.Count, len(order))-1])
		return
	}
	at := 0
	for i, r := range order {
		if r == a.focus.pane {
			at = i
		}
	}
	step := inv.N()
	if inv.Action == keymap.ActPanePrev {
		step = -step
	}
	a.setFocus(order[((at+step)%len(order)+len(order))%len(order)])
}

func (a *App) closePane() {
	switch columnOf(a.focus.pane) {
	case colLeft:
		a.ist().sideHidden = true
		a.relayoutInput()
		a.followVisibility()
	case colRight:
		a.showRight(intent.RightClosed)
	default:
		a.notice(event.SevError, i18n.InputMsgCannotCloseLast)
	}
}

func (a *App) togglePaneOnly() {
	st := a.ist()
	if st.only {
		st.only = false
		st.sideHidden = st.onlySide
		a.showRight(st.onlyRight)
		a.relayoutInput()
		return
	}
	st.only, st.onlySide, st.onlyRight = true, st.sideHidden, a.right
	st.sideHidden = true
	a.showRight(intent.RightClosed)
	a.relayoutInput()
}

func (a *App) resizePane(inv keymap.Invocation) {
	d := inv.N()
	if inv.Action == keymap.ActPaneNarrower {
		d = -d
	}
	switch columnOf(a.focus.pane) {
	case colLeft:
		a.dispatch(intent.SetConfig{Patch: configWidth(true, a.lay.Rects[layout.RegSidebar].W+d)})
	case colRight:
		a.dispatch(intent.SetConfig{Patch: configWidth(false, a.lay.Rects[layout.RegRight].W+d)})
	}
}

func (a *App) followVisibility() {
	if !a.lay.Visible(a.focus.pane) && a.lay.Visible(layout.RegPage) && a.focus.pane != layout.RegPage {
		a.focus.prev = a.focus.pane
		a.focus.pane = layout.RegPage
		a.focus.rev++
		a.keys.Reset()
		a.relayoutInput()
		a.pump(svc.Out{Events: []event.Event{event.FocusChanged{Pane: uint8(a.focus.pane), Rev: a.focus.rev}}})
	}
}

func (a *App) inputLayout(o *layout.Options) {
	st := a.focus.in
	if st == nil {
		return
	}
	if st.sideHidden {
		o.ShowSidebar = false
	}
	if st.overlay {
		o.Overlay = layout.OverlayHelp
	}
}

func (a *App) relayoutInput() {
	a.relayout()
	a.applyInputLayout()
}

func (a *App) applyInputLayout() {
	o := a.lopts
	a.inputLayout(&o)
	if o == a.lopts {
		return
	}
	a.lopts = o
	a.lay = layout.Compute(a.size, o)
	for r := layout.Region(0); r < layout.RegionCount; r++ {
		if rs, ok := a.comps[r].(comp.Resizer); ok && a.lay.Visible(r) {
			rs.Resize(&a.env, a.box(r))
		}
	}
	a.frame.Reset()
}

func configWidth(side bool, cols int) config.Patch {
	if side {
		return config.Patch{Path: config.PathLayoutSidebarWidth, Value: strconv.Itoa(min(max(cols, 18), 48))}
	}
	return config.Patch{Path: config.PathLayoutRightWidth, Value: strconv.Itoa(min(max(cols, 24), 64))}
}

func configReset(side bool) config.Patch {
	if side {
		return config.Patch{Path: config.PathLayoutSidebarWidth, Reset: true}
	}
	return config.Patch{Path: config.PathLayoutRightWidth, Reset: true}
}
