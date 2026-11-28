package app

import (
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/bottombar"
	"github.com/stiffis/lazycider/internal/tui/comp/cover"
	"github.com/stiffis/lazycider/internal/tui/comp/navbar"
	"github.com/stiffis/lazycider/internal/tui/comp/statusline"
	"github.com/stiffis/lazycider/internal/tui/comp/transport"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func cols(w config.Width) int {
	if w.Auto {
		return 0
	}
	return w.Cols
}

func (a *App) hasSong() bool {
	bb, ok := a.comps[layout.RegBottombar].(*bottombar.Model)
	return ok && bb.HasSong()
}

func (a *App) layoutOptions() layout.Options {
	o := layout.Options{
		ShowSidebar: true,
		RightOpen:   a.right != intent.RightClosed,
		HasSong:     a.hasSong(),
		Focus:       a.focus.pane,
		Rev:         a.lopts.Rev + 1,
	}
	if c := a.deps.Config; c != nil {
		o.SidebarCols, o.RightCols = cols(c.Layout.SidebarWidth), cols(c.Layout.RightWidth)
		o.Artwork = c.Artwork.Mode != config.ArtworkOff && a.env.Img != nil
		if c.Layout.Cover {
			o.CoverMode = layout.CoverOn
		}
	}
	if a.router != nil {
		if rt, _ := a.router.Current(); rt.Page == intent.PageSettings {
			o.SettingsRoute = true
		}
	}
	if a.comps[layout.RegOverlay] != nil {
		o.Overlay = layout.OverlayHelp
	}
	return o
}

func (a *App) relayout() {
	small := a.lay.TooSmall() && a.lay.Rev != 0
	a.lopts = a.layoutOptions()
	a.lay = layout.Compute(a.size, a.lopts)
	if a.lay.TooSmall() && !small {
		a.startClear(true)
	}
	for r := layout.Region(0); r < layout.RegionCount; r++ {
		if rs, ok := a.comps[r].(comp.Resizer); ok && a.lay.Visible(r) {
			rs.Resize(&a.env, a.box(r))
		}
	}
	a.syncLayoutChrome()
	a.frame.Reset()
}

func (a *App) syncLayoutChrome() {
	if t, ok := a.comps[layout.RegTransport].(*transport.Model); ok {
		t.SetRight(a.right)
	}
	if n, ok := a.comps[layout.RegNavbar].(*navbar.Model); ok {
		c := navbar.Chrome{Drawer: a.lay.Side == layout.SideDrawer, Rules: a.lay.Rules}
		if a.lay.Right == layout.RightStacked {
			c.Stacked = a.right
		}
		n.SetChrome(c)
	}
	if bb, ok := a.comps[layout.RegBottombar].(*bottombar.Model); ok {
		bb.SetCompact(!a.lay.TransportRow)
	}
	if cv, ok := a.comps[layout.RegCover].(*cover.Model); ok && a.lay.Visible(layout.RegCover) {
		a.effect(cv.Want(&a.env))
	}
}

func (a *App) syncChrome() {
	if a.size.W > 0 && a.hasSong() != a.lopts.HasSong {
		a.relayout()
	}
	sl, ok := a.comps[layout.RegStatusline].(*statusline.Model)
	if !ok {
		return
	}
	in := statusline.Input{Mode: a.mode}
	if a.prompt != promptNone {
		prefix := ":"
		if a.prompt == promptSearch {
			prefix = "/"
		}
		in.Prompt = statusline.Prompt{Active: true, Prefix: prefix, Line: a.input, Rev: a.input.Rev()}
	}
	if a.keys.Pending() {
		in.Showcmd = a.keys.Showcmd()
		if a.deps.Config == nil || a.deps.Config.Keys.WhichKey {
			in.WhichKey = a.keys.WhichKey(a.focusContext())
		}
	}
	if a.lay.MergedStatus {
		if bb, ok := a.comps[layout.RegBottombar].(*bottombar.Model); ok {
			if bb.Rev() != a.clock.trailRev {
				a.clock.trailRev, a.clock.trail = bb.Rev(), bb.Clock()
			}
			in.Trailer = a.clock.trail
		}
	}
	sl.SetInput(in)
}

func (a *App) focusContext() keymap.Context {
	if actor, ok := a.comps[a.focus.pane].(comp.Actor); ok {
		return actor.Context()
	}
	return keymap.CtxNone
}
