package artsvc

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
)

const (
	MaxInFlight = 4
	MaxPending  = 64
	CoverToken  = uint16(0xFFFF)
	CoverPx     = 600
)

type job struct {
	req    Request
	gen    uint64
	cancel context.CancelFunc
}

type artMsg struct {
	token uint16
	ref   music.ArtworkRef
	gen   uint64
	img   *artwork.Image
	err   error
}

func (artMsg) To() svc.ID { return svc.Art }

type loader func(ctx context.Context, ref music.ArtworkRef, px int, src backend.ArtworkSource) (*artwork.Image, error)

type Engine struct {
	deps    Deps
	ctx     context.Context
	cancel  context.CancelFunc
	load    loader
	src     backend.ArtworkSource
	gen     uint64
	pending []Request
	flight  map[uint16]job
	cover   music.ArtworkRef
}

func NewEngine(d Deps) *Engine {
	e := &Engine{deps: d, flight: map[uint16]job{}}
	if d.Store != nil {
		e.load = d.Store.Load
	}
	e.bind(d.Backend)
	return e
}

func (e *Engine) bind(b backend.Backend) {
	if e.cancel != nil {
		e.cancel()
	}
	parent := e.deps.Ctx
	if parent == nil {
		parent = context.Background()
	}
	e.ctx, e.cancel = context.WithCancel(parent)
	e.src = nil
	if b != nil {
		e.src = b.Facets().Artwork
	}
	if e.deps.Store != nil {
		info := backend.Info{}
		if b != nil {
			info = b.Info()
		}
		e.deps.Store.SetBackendOrigin(info)
	}
	e.pending, e.cover = e.pending[:0], music.ArtworkRef{}
	clear(e.flight)
}

func (e *Engine) ID() svc.ID { return svc.Art }

func (e *Engine) Start() svc.Out {
	if e.deps.Store == nil {
		return svc.Out{}
	}
	ctx, store := e.ctx, e.deps.Store
	return svc.Out{Cmd: func() tea.Msg {
		_ = store.Sweep(ctx)
		return nil
	}}
}

func (e *Engine) Stop() {
	for _, j := range e.flight {
		j.cancel()
	}
	clear(e.flight)
	e.pending = e.pending[:0]
	e.cancel()
}

func (e *Engine) InFlight() int { return len(e.flight) }

func (e *Engine) Pending() int { return len(e.pending) }

func usable(r music.ArtworkRef) bool {
	return strings.TrimSpace(r.URL) != "" || strings.TrimSpace(r.Template) != "" || strings.TrimSpace(r.Key) != ""
}

func (e *Engine) OnEvent(ev event.Event) svc.Out {
	switch v := ev.(type) {
	case event.TrackChanged:
		if !usable(v.Track.Art) || v.Track.Art == e.cover {
			return svc.Out{}
		}
		e.cover = v.Track.Art
		return e.Want([]Request{{Token: CoverToken, Ref: v.Track.Art, Px: CoverPx}})
	case event.BackendSwapped:
		for _, j := range e.flight {
			j.cancel()
		}
		e.bind(v.B)
	}
	return svc.Out{}
}

func (e *Engine) Want(reqs []Request) svc.Out {
	if e.load == nil {
		return svc.Out{}
	}
	fresh := make([]Request, 0, len(reqs)+len(e.pending))
	seen := make(map[uint16]bool, len(reqs))
	for _, r := range reqs {
		if seen[r.Token] || !usable(r.Ref) {
			continue
		}
		seen[r.Token] = true
		if j, ok := e.flight[r.Token]; ok {
			if j.req.Ref == r.Ref && j.req.Px == r.Px {
				continue
			}
			j.cancel()
			delete(e.flight, r.Token)
		}
		fresh = append(fresh, r)
	}
	for _, r := range e.pending {
		if !seen[r.Token] {
			seen[r.Token] = true
			fresh = append(fresh, r)
		}
	}
	if len(fresh) > MaxPending {
		fresh = fresh[:MaxPending]
	}
	e.pending = fresh
	return svc.Out{Cmd: e.pump()}
}

func (e *Engine) Drop(tokens []uint16) svc.Out {
	if len(tokens) == 0 {
		return svc.Out{}
	}
	drop := make(map[uint16]bool, len(tokens))
	for _, t := range tokens {
		drop[t] = true
		if j, ok := e.flight[t]; ok {
			j.cancel()
			delete(e.flight, t)
		}
	}
	kept := e.pending[:0]
	for _, r := range e.pending {
		if !drop[r.Token] {
			kept = append(kept, r)
		}
	}
	e.pending = kept
	return svc.Out{Cmd: e.pump()}
}

func (e *Engine) pump() tea.Cmd {
	var cmds []tea.Cmd
	for len(e.flight) < MaxInFlight && len(e.pending) > 0 {
		r := e.pending[0]
		e.pending = e.pending[1:]
		cmds = append(cmds, e.start(r))
	}
	return tea.Batch(cmds...)
}

func (e *Engine) start(r Request) tea.Cmd {
	e.gen++
	ctx, cancel := context.WithCancel(e.ctx)
	e.flight[r.Token] = job{req: r, gen: e.gen, cancel: cancel}
	load, src, gen := e.load, e.src, e.gen
	return func() tea.Msg {
		defer cancel()
		if ctx.Err() != nil {
			return artMsg{token: r.Token, ref: r.Ref, gen: gen, err: ctx.Err()}
		}
		img, err := load(ctx, r.Ref, r.Px, src)
		return artMsg{token: r.Token, ref: r.Ref, gen: gen, img: img, err: err}
	}
}

func (e *Engine) Handle(m svc.Addressed) svc.Out {
	v, ok := m.(artMsg)
	if !ok {
		return svc.Out{}
	}
	j, ok := e.flight[v.token]
	if !ok || j.gen != v.gen || j.req.Ref != v.ref {
		return svc.Out{}
	}
	delete(e.flight, v.token)
	return svc.Out{Cmd: e.pump(), Events: []event.Event{event.ArtReady{Token: v.token, Ref: v.ref, Img: v.img, Err: v.err}}}
}

var _ svc.Service = (*Engine)(nil)
