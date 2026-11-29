package app

import (
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/pages"
)

const (
	historyCap = 100
	liveCap    = 20
)

type livePage struct {
	route intent.Route
	c     comp.Component
	used  uint64
}

type Router struct {
	specs []pages.Spec
	deps  pages.Deps
	hist  []intent.Route
	pos   int
	alt   int
	live  []livePage
	tick  uint64
}

func newRouter(specs []pages.Spec, d pages.Deps) *Router {
	r := &Router{specs: specs, deps: d, pos: -1, alt: -1}
	r.Open(intent.Route{Page: intent.PageHome})
	return r
}

func (r *Router) spec(id intent.PageID) (pages.Spec, bool) {
	for _, s := range r.specs {
		if s.ID == id && s.New != nil {
			return s, true
		}
	}
	return pages.Spec{}, false
}

func (r *Router) Current() (intent.Route, comp.Component) {
	if r.pos < 0 || r.pos >= len(r.hist) {
		return intent.Route{}, nil
	}
	rt := r.hist[r.pos]
	return rt, r.page(rt)
}

func (r *Router) Open(rt intent.Route) comp.Component {
	if _, ok := r.spec(rt.Page); !ok {
		_, c := r.Current()
		return c
	}
	if r.pos >= 0 && r.pos < len(r.hist) && r.hist[r.pos] == rt {
		return r.page(rt)
	}
	r.hist = append(r.hist[:r.pos+1], rt)
	r.alt = r.pos
	if over := len(r.hist) - historyCap; over > 0 {
		r.hist = append(r.hist[:0], r.hist[over:]...)
		r.alt -= over
	}
	r.pos = len(r.hist) - 1
	return r.page(rt)
}

func (r *Router) Back(n int) (comp.Component, bool) {
	if !r.CanBack() {
		return nil, false
	}
	r.alt, r.pos = r.pos, max(r.pos-n, 0)
	_, c := r.Current()
	return c, true
}

func (r *Router) Forward(n int) (comp.Component, bool) {
	if !r.CanForward() {
		return nil, false
	}
	r.alt, r.pos = r.pos, min(r.pos+n, len(r.hist)-1)
	_, c := r.Current()
	return c, true
}

func (r *Router) Alternate() (comp.Component, bool) {
	if r.alt < 0 || r.alt >= len(r.hist) || r.alt == r.pos {
		return nil, false
	}
	r.alt, r.pos = r.pos, r.alt
	_, c := r.Current()
	return c, true
}

func (r *Router) Jumps() ([]intent.Route, int) { return r.hist, r.pos }

func (r *Router) CanBack() bool { return r.pos > 0 }

func (r *Router) CanForward() bool { return r.pos >= 0 && r.pos < len(r.hist)-1 }

func (r *Router) page(rt intent.Route) comp.Component {
	r.tick++
	for i := range r.live {
		if r.live[i].route == rt {
			r.live[i].used = r.tick
			return r.live[i].c
		}
	}
	s, ok := r.spec(rt.Page)
	if !ok {
		return nil
	}
	p := livePage{route: rt, c: s.New(r.deps, rt), used: r.tick}
	if len(r.live) < liveCap {
		r.live = append(r.live, p)
		return p.c
	}
	old := 0
	for i := range r.live {
		if r.live[i].used < r.live[old].used {
			old = i
		}
	}
	r.live[old] = p
	return p.c
}

func (r *Router) title(id intent.PageID) i18n.Key {
	for _, s := range r.specs {
		if s.ID == id {
			return s.Title
		}
	}
	return i18n.InputCtxGeneral
}
