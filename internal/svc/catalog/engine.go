package catalog

import (
	"context"
	"strings"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/request"
)

const (
	SearchLimit = 25
	PreviewLRU  = 32
	BrowseLRU   = 8
	MaxQuery    = 256
)

const (
	keySearch request.Key = iota
	keyDetail
	keyDetailArt
	keyPreview
	keyBrowse
)

type searchResult struct {
	query string
	res   music.SearchResults
	err   error
}

type detailResult struct {
	ref     music.ItemRef
	detail  music.Detail
	preview bool
	err     error
}

type browseResult struct {
	page music.BrowsePage
	data music.Page
	err  error
}

type preview struct {
	ref    music.ItemRef
	detail music.Detail
}

type browsed struct {
	page music.BrowsePage
	data music.Page
}

type Engine struct {
	deps     Deps
	ctx      context.Context
	cancel   context.CancelFunc
	tr       *request.Tracker
	cat      backend.Catalog
	browse   backend.Browser
	query    string
	detail   music.ItemRef
	previews []preview
	pages    []browsed
	pending  music.ItemRef
}

func NewEngine(d Deps) *Engine {
	e := &Engine{deps: d}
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
	e.tr = request.NewTracker(svc.Catalog, e.ctx)
	e.cat, e.browse = nil, nil
	if b != nil {
		f := b.Facets()
		e.cat, e.browse = f.Catalog, f.Browse
	}
	e.query, e.detail, e.previews, e.pages = "", music.ItemRef{}, nil, nil
}

func (e *Engine) ID() svc.ID { return svc.Catalog }

func (e *Engine) Start() svc.Out { return svc.Out{} }

func (e *Engine) Stop() {
	e.tr.InvalidateAll()
	if e.cancel != nil {
		e.cancel()
	}
}

func (e *Engine) OnEvent(ev event.Event) svc.Out {
	if s, ok := ev.(event.BackendSwapped); ok {
		e.tr.InvalidateAll()
		e.bind(s.B)
	}
	return svc.Out{}
}

func (e *Engine) DropBrowse() { e.pages = nil }

func (e *Engine) Handle(m svc.Addressed) svc.Out {
	r, ok := m.(request.Result)
	if !ok || !e.tr.Accept(r) {
		return svc.Out{}
	}
	switch v := r.Msg.(type) {
	case searchResult:
		return svc.Out{Events: []event.Event{event.SearchLoaded{Query: v.query, Results: copyResults(v.res), Err: v.err}}}
	case detailResult:
		if v.preview {
			if v.err == nil {
				e.remember(v.ref, v.detail)
			}
			return svc.Out{Events: []event.Event{event.PreviewLoaded{Ref: v.ref, Detail: copyDetail(v.detail), Err: v.err}}}
		}
		return svc.Out{Events: []event.Event{event.DetailLoaded{Ref: v.ref, Detail: copyDetail(v.detail), Err: v.err}}}
	case browseResult:
		if v.err == nil {
			e.keep(v.page, v.data)
		}
		return svc.Out{Events: []event.Event{event.BrowseLoaded{Page: v.page, Data: copyPage(v.data), Err: v.err}}}
	}
	return svc.Out{}
}

func trimQuery(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxQuery {
		s = strings.TrimSpace(strings.ToValidUTF8(s[:MaxQuery], ""))
	}
	return s
}

func (e *Engine) Query() string { return e.query }

func (e *Engine) Search(text string) svc.Out {
	q := trimQuery(text)
	e.tr.Invalidate(keySearch, keyDetail, keyDetailArt, keyPreview)
	e.query, e.detail = q, music.ItemRef{}
	evs := []event.Event{event.SearchStarted{Query: q}}
	if q == "" || e.cat == nil {
		var err error
		if q != "" {
			err = backend.ErrUnsupported
		}
		return svc.Out{Events: append(evs, event.SearchLoaded{Query: q, Err: err})}
	}
	cat := e.cat
	return svc.Out{Events: evs, Cmd: e.tr.Start(keySearch, func(ctx context.Context) any {
		res, err := cat.Search(ctx, music.SearchQuery{Text: q, Limit: SearchLimit})
		return searchResult{query: q, res: res, err: err}
	})}
}

func (e *Engine) Open(ref music.ItemRef) svc.Out {
	ref.ID = strings.TrimSpace(ref.ID)
	if e.cat == nil || ref.ID == "" {
		return svc.Out{}
	}
	if ref == e.detail && e.tr.InFlight(keyDetail) {
		return svc.Out{}
	}
	e.detail = ref
	e.tr.Invalidate(keyPreview)
	cat := e.cat
	return svc.Out{Cmd: e.tr.Start(keyDetail, func(ctx context.Context) any {
		d, err := cat.Detail(ctx, ref)
		return detailResult{ref: ref, detail: d, err: err}
	})}
}

func (e *Engine) remember(ref music.ItemRef, d music.Detail) {
	for i := range e.previews {
		if e.previews[i].ref == ref {
			e.previews = append(e.previews[:i], e.previews[i+1:]...)
			break
		}
	}
	if len(e.previews) >= PreviewLRU {
		e.previews = append(e.previews[:0], e.previews[1:]...)
	}
	e.previews = append(e.previews, preview{ref: ref, detail: d})
}

func (e *Engine) Cached() int { return len(e.previews) }

func (e *Engine) Preview(ref music.ItemRef) svc.Out {
	ref.ID = strings.TrimSpace(ref.ID)
	if e.cat == nil || ref.ID == "" {
		return svc.Out{}
	}
	for i := range e.previews {
		if e.previews[i].ref == ref {
			p := e.previews[i]
			e.remember(p.ref, p.detail)
			e.tr.Invalidate(keyPreview)
			return svc.Out{Events: []event.Event{event.PreviewLoaded{Ref: ref, Detail: copyDetail(p.detail)}}}
		}
	}
	if ref == e.pending && e.tr.InFlight(keyPreview) {
		return svc.Out{}
	}
	e.pending = ref
	cat := e.cat
	return svc.Out{Cmd: e.tr.Start(keyPreview, func(ctx context.Context) any {
		d, err := cat.Detail(ctx, ref)
		return detailResult{ref: ref, detail: d, preview: true, err: err}
	})}
}

func (e *Engine) keep(p music.BrowsePage, data music.Page) {
	for i := range e.pages {
		if e.pages[i].page == p {
			e.pages = append(e.pages[:i], e.pages[i+1:]...)
			break
		}
	}
	if len(e.pages) >= BrowseLRU {
		e.pages = append(e.pages[:0], e.pages[1:]...)
	}
	e.pages = append(e.pages, browsed{page: p, data: data})
}

func (e *Engine) Browse(p music.BrowsePage) svc.Out {
	if e.browse == nil {
		return svc.Out{}
	}
	for _, b := range e.pages {
		if b.page == p {
			return svc.Out{Events: []event.Event{event.BrowseLoaded{Page: p, Data: copyPage(b.data)}}}
		}
	}
	br := e.browse
	return svc.Out{Cmd: e.tr.Start(keyBrowse, func(ctx context.Context) any {
		data, err := br.Browse(ctx, p)
		return browseResult{page: p, data: data, err: err}
	})}
}

func copyResults(r music.SearchResults) music.SearchResults {
	r.Songs = append([]music.Track(nil), r.Songs...)
	r.Artists = append([]music.Item(nil), r.Artists...)
	r.Albums = append([]music.Item(nil), r.Albums...)
	r.Playlists = append([]music.Item(nil), r.Playlists...)
	return r
}

func copyShelves(ss []music.Shelf) []music.Shelf {
	if ss == nil {
		return nil
	}
	out := make([]music.Shelf, len(ss))
	for i, s := range ss {
		s.Items = append([]music.Item(nil), s.Items...)
		out[i] = s
	}
	return out
}

func copyDetail(d music.Detail) music.Detail {
	d.Tracks = append([]music.Track(nil), d.Tracks...)
	d.Shelves = copyShelves(d.Shelves)
	return d
}

func copyPage(p music.Page) music.Page {
	p.Shelves = copyShelves(p.Shelves)
	return p
}

var _ svc.Service = (*Engine)(nil)
