package lyricsvc

import (
	"context"
	"errors"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/request"
)

type State uint8

const (
	Idle State = iota
	Loading
	Loaded
	Empty
	Failed
)

func (s State) String() string {
	switch s {
	case Loading:
		return "loading"
	case Loaded:
		return "loaded"
	case Empty:
		return "empty"
	case Failed:
		return "failed"
	}
	return "idle"
}

const keyLyrics request.Key = 0

type result struct {
	track music.ItemRef
	doc   music.Lyrics
	tried []string
	err   error
}

type Engine struct {
	deps      Deps
	clk       clock.Clock
	ctx       context.Context
	cancel    context.CancelFunc
	tr        *request.Tracker
	chain     *lyrics.Chain
	track     music.Track
	state     State
	doc       music.Lyrics
	err       error
	visible   bool
	suspended bool
	fetches   int
}

func NewEngine(d Deps) *Engine {
	e := &Engine{deps: d, clk: d.Clock, chain: d.Chain}
	if e.clk == nil {
		e.clk = clock.Real{}
	}
	parent := d.Ctx
	if parent == nil {
		parent = context.Background()
	}
	e.ctx, e.cancel = context.WithCancel(parent)
	e.tr = request.NewTracker(svc.Lyrics, e.ctx)
	return e
}

func (e *Engine) ID() svc.ID { return svc.Lyrics }

func (e *Engine) Start() svc.Out { return svc.Out{} }

func (e *Engine) Stop() {
	e.tr.InvalidateAll()
	e.cancel()
}

func (e *Engine) State() State { return e.state }

func (e *Engine) Track() music.ItemRef { return e.track.Ref }

func (e *Engine) Doc() music.Lyrics { return e.doc }

func (e *Engine) Err() error { return e.err }

func (e *Engine) Fetches() int { return e.fetches }

func (e *Engine) reset() {
	e.tr.Invalidate(keyLyrics)
	e.state, e.doc, e.err = Idle, music.Lyrics{}, nil
}

func (e *Engine) OnEvent(ev event.Event) svc.Out {
	switch v := ev.(type) {
	case event.TrackChanged:
		if strings.TrimSpace(v.To.ID) == "" || v.To == e.track.Ref {
			return svc.Out{}
		}
		e.track = v.Track
		e.track.Ref = v.To
		e.reset()
		return e.maybeFetch()
	case event.LyricsProvidersChanged:
		e.reset()
		return e.maybeFetch()
	case event.BackendSwapped:
		if e.chain != nil {
			var src backend.LyricsSource
			if v.B != nil {
				src = v.B.Facets().Lyrics
			}
			e.chain.SetBackend(src, v.Info.Name)
		}
		e.track = music.Track{}
		e.reset()
		e.suspended = false
		return svc.Out{}
	case event.ConnectionChanged:
		e.suspended = !v.Health.Connected
		return e.maybeFetch()
	}
	return svc.Out{}
}

func (e *Engine) SetVisible(v bool) svc.Out {
	e.visible = v
	return e.maybeFetch()
}

func (e *Engine) Refresh() svc.Out {
	if e.tr.InFlight(keyLyrics) {
		return svc.Out{}
	}
	e.state = Idle
	return e.fetch()
}

func (e *Engine) maybeFetch() svc.Out {
	if !e.visible || e.suspended || e.state != Idle {
		return svc.Out{}
	}
	return e.fetch()
}

func (e *Engine) fetch() svc.Out {
	if e.chain == nil || strings.TrimSpace(e.track.Ref.ID) == "" {
		return svc.Out{}
	}
	e.state, e.err = Loading, nil
	e.fetches++
	chain, track := e.chain, e.track
	q := lyrics.Query{Track: track, Duration: track.Duration}
	cmd := e.tr.Start(keyLyrics, func(ctx context.Context) any {
		doc, tried, err := chain.Lyrics(ctx, q)
		return result{track: track.Ref, doc: doc, tried: tried, err: err}
	})
	return svc.Out{Cmd: cmd, Events: []event.Event{event.LyricsLoading{Track: track.Ref}}}
}

func (e *Engine) Handle(m svc.Addressed) svc.Out {
	r, ok := m.(request.Result)
	if !ok || !e.tr.Accept(r) {
		return svc.Out{}
	}
	v, ok := r.Msg.(result)
	if !ok || v.track != e.track.Ref {
		return svc.Out{}
	}
	switch {
	case v.err == nil && !lyrics.Empty(v.doc):
		e.state, e.doc, e.err = Loaded, v.doc, nil
	case v.err == nil, errors.Is(v.err, music.ErrNoLyrics):
		e.state, e.doc, e.err = Empty, music.Lyrics{}, nil
		v.err = music.ErrNoLyrics
	default:
		e.state, e.doc, e.err = Failed, music.Lyrics{}, v.err
	}
	doc := e.doc
	doc.Lines = append([]music.LyricLine(nil), doc.Lines...)
	return svc.Out{Events: []event.Event{event.LyricsReady{Track: v.track, Doc: doc, Tried: append([]string(nil), v.tried...), Err: v.err}}}
}

var _ svc.Service = (*Engine)(nil)
