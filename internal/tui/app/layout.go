package app

import (
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func (a *App) layoutOptions() layout.Options {
	return layout.Options{
		ShowSidebar: true,
		RightOpen:   a.right != intent.RightClosed,
		Focus:       a.focus.pane,
		Rev:         a.lopts.Rev + 1,
	}
}

func (a *App) relayout() {
	a.lopts = a.layoutOptions()
	a.lay = layout.Compute(a.size, a.lopts)
	for r := layout.Region(0); r < layout.RegionCount; r++ {
		if rs, ok := a.comps[r].(comp.Resizer); ok && a.lay.Visible(r) {
			rs.Resize(&a.env, a.box(r))
		}
	}
	a.frame.Reset()
}
