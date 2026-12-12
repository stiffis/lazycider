package library

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/request"
)

const (
	ContainerLRU = 8
	KeepPages    = 20
	StaleAfter   = 5 * time.Minute
	RecentLimit  = 25
	MaxPins      = 64
)

const (
	keyPlaylists request.Key = iota
	keyContainer
	keyMore
	keySongs
	keySection
	keyRecent
)

type entry struct {
	ref    music.ItemRef
	title  string
	tracks []music.Track
	next   music.PageToken
	total  int
	pages  int
	at     time.Time
}

type playlistsResult struct {
	pls []music.Playlist
	err error
}

type pageResult struct {
	ref    music.ItemRef
	page   music.TrackPage
	append bool
	err    error
}

type sectionResult struct {
	sec    music.Section
	page   music.ItemPage
	append bool
	err    error
}

type songsResult struct {
	page   music.TrackPage
	append bool
	err    error
}

type recentResult struct {
	items []music.Item
	err   error
}

type Engine struct {
	deps      Deps
	clk       clock.Clock
	ctx       context.Context
	cancel    context.CancelFunc
	tr        *request.Tracker
	lib       backend.Library
	sec       backend.LibraryBrowser
	hist      backend.History
	playlists []music.Playlist
	lru       []entry
	open      music.ItemRef
	pins      []music.Item
	marks     []rune
	pctx      event.PlaylistContext
}

func NewEngine(d Deps) *Engine {
	e := &Engine{deps: d, clk: d.Clock}
	if e.clk == nil {
		e.clk = clock.Real{}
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
	e.tr = request.NewTracker(svc.Library, e.ctx)
	e.lib, e.sec, e.hist = nil, nil, nil
	if b != nil {
		f := b.Facets()
		e.lib, e.sec, e.hist = f.Library, f.Sections, f.History
	}
	e.playlists, e.lru, e.open = nil, nil, music.ItemRef{}
}

func (e *Engine) ID() svc.ID { return svc.Library }

func (e *Engine) Start() svc.Out { return e.LoadPlaylists() }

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
		return e.LoadPlaylists()
	}
	return svc.Out{}
}

func (e *Engine) Handle(m svc.Addressed) svc.Out {
	r, ok := m.(request.Result)
	if !ok || !e.tr.Accept(r) {
		return svc.Out{}
	}
	switch v := r.Msg.(type) {
	case playlistsResult:
		return e.onPlaylists(v)
	case pageResult:
		return e.onPage(v)
	case songsResult:
		v.page.Tracks = append([]music.Track(nil), v.page.Tracks...)
		return svc.Out{Events: []event.Event{event.SongsLoaded{Page: v.page, Append: v.append, Err: v.err}}}
	case sectionResult:
		return svc.Out{Events: []event.Event{event.SectionLoaded{Section: v.sec, Page: copyItemPage(v.page), Append: v.append, Err: v.err}}}
	case recentResult:
		return svc.Out{Events: []event.Event{event.RecentlyPlayedLoaded{Items: append([]music.Item(nil), v.items...), Err: v.err}}}
	}
	return svc.Out{}
}

func (e *Engine) LoadPlaylists() svc.Out {
	if e.lib == nil || e.tr.InFlight(keyPlaylists) {
		return svc.Out{}
	}
	lib := e.lib
	return svc.Out{Cmd: e.tr.Start(keyPlaylists, func(ctx context.Context) any {
		pls, err := lib.Playlists(ctx)
		return playlistsResult{pls: pls, err: err}
	})}
}

func (e *Engine) onPlaylists(v playlistsResult) svc.Out {
	if v.err == nil {
		e.playlists = append(e.playlists[:0], v.pls...)
	}
	return svc.Out{Events: []event.Event{event.PlaylistsLoaded{Playlists: append([]music.Playlist(nil), e.playlists...), Err: v.err}}}
}

func (e *Engine) Playlists() []music.Playlist { return append([]music.Playlist(nil), e.playlists...) }

func (e *Engine) find(ref music.ItemRef) int {
	for i := range e.lru {
		if e.lru[i].ref == ref {
			return i
		}
	}
	return -1
}

func (e *Engine) touch(i int) *entry {
	en := e.lru[i]
	copy(e.lru[i:], e.lru[i+1:])
	e.lru[len(e.lru)-1] = en
	return &e.lru[len(e.lru)-1]
}

func (e *Engine) Cached() int { return len(e.lru) }

func (e *Engine) Open(ref music.ItemRef) svc.Out {
	ref.ID = strings.TrimSpace(ref.ID)
	if e.lib == nil || ref.ID == "" {
		return svc.Out{}
	}
	e.open = ref
	e.tr.Invalidate(keyMore)
	if i := e.find(ref); i >= 0 {
		en := e.touch(i)
		out := svc.Out{Events: e.loaded(en, false, en.tracks)}
		if e.clk.Now().Sub(en.at) >= StaleAfter {
			out.Cmd = e.fetch(keyContainer, ref, "", false)
		} else {
			e.tr.Invalidate(keyContainer)
		}
		return out
	}
	return svc.Out{Cmd: e.fetch(keyContainer, ref, "", false)}
}

func (e *Engine) Reload(ref music.ItemRef) svc.Out {
	ref.ID = strings.TrimSpace(ref.ID)
	if e.lib == nil || ref.ID == "" || (e.open == ref && e.tr.InFlight(keyContainer)) {
		return svc.Out{}
	}
	e.open = ref
	e.tr.Invalidate(keyMore)
	return svc.Out{Cmd: e.fetch(keyContainer, ref, "", false)}
}

func (e *Engine) LoadMore(ref music.ItemRef, token music.PageToken) svc.Out {
	if e.lib == nil || token == "" || ref != e.open || e.tr.InFlight(keyMore) || e.tr.InFlight(keyContainer) {
		return svc.Out{}
	}
	if i := e.find(ref); i < 0 || e.lru[i].pages >= KeepPages || e.lru[i].next != token {
		return svc.Out{}
	}
	return svc.Out{Cmd: e.fetch(keyMore, ref, token, true)}
}

func (e *Engine) fetch(k request.Key, ref music.ItemRef, token music.PageToken, more bool) tea.Cmd {
	lib := e.lib
	return e.tr.Start(k, func(ctx context.Context) any {
		p, err := lib.Tracks(ctx, ref, token)
		return pageResult{ref: ref, page: p, append: more, err: err}
	})
}

func (e *Engine) onPage(v pageResult) svc.Out {
	if v.ref != e.open {
		return svc.Out{}
	}
	if v.err != nil {
		return svc.Out{Events: []event.Event{event.ContainerLoaded{Ref: v.ref, Title: e.title(v.ref), Append: v.append, Err: v.err}}}
	}
	i := e.find(v.ref)
	if v.append && i < 0 {
		return svc.Out{}
	}
	if !v.append {
		if i >= 0 {
			e.lru = append(e.lru[:i], e.lru[i+1:]...)
		}
		if len(e.lru) >= ContainerLRU {
			e.lru = append(e.lru[:0], e.lru[1:]...)
		}
		e.lru = append(e.lru, entry{ref: v.ref, title: e.title(v.ref)})
		i = len(e.lru) - 1
	}
	en := &e.lru[i]
	en.tracks = append(en.tracks, v.page.Tracks...)
	en.next, en.total, en.at = v.page.Next, v.page.Total, e.clk.Now()
	en.pages++
	if en.pages >= KeepPages {
		en.next = ""
	}
	tracks := en.tracks
	if v.append {
		tracks = v.page.Tracks
	}
	return svc.Out{Events: e.loaded(en, v.append, tracks)}
}

func (e *Engine) loaded(en *entry, appended bool, tracks []music.Track) []event.Event {
	evs := []event.Event{event.ContainerLoaded{
		Ref: en.ref, Title: en.title, Append: appended,
		Page: music.TrackPage{Tracks: append([]music.Track(nil), tracks...), Next: en.next, Total: en.total},
	}}
	if en.ref.Kind == music.KindPlaylist && (en.ref.Origin == music.OriginLibrary || en.ref.Origin == music.OriginLocal) {
		evs = append(evs, e.setContext(en))
	}
	return evs
}

func (e *Engine) setContext(en *entry) event.Event {
	cursor := 0
	if e.pctx.Ref == en.ref {
		cursor = e.pctx.Cursor
	}
	ids := make([]string, 0, len(en.tracks))
	for _, t := range en.tracks {
		if id := strings.TrimSpace(t.Ref.ID); id != "" {
			ids = append(ids, id)
		}
	}
	e.pctx = event.PlaylistContext{Ref: en.ref, Name: en.title, IDs: ids, Cursor: cursor, Ready: true}
	return event.ContextChanged{Ctx: e.contextCopy()}
}

func (e *Engine) contextCopy() event.PlaylistContext {
	c := e.pctx
	c.IDs = append([]string(nil), c.IDs...)
	return c
}

func (e *Engine) IsContext(ref music.ItemRef) bool { return e.pctx.Ready && e.pctx.Ref == ref }
func (e *Engine) Context() event.PlaylistContext   { return e.contextCopy() }

func (e *Engine) title(ref music.ItemRef) string {
	for _, p := range e.playlists {
		if p.Ref == ref {
			return p.Name
		}
	}
	for _, en := range e.lru {
		if en.ref == ref {
			return en.title
		}
	}
	return ""
}

func (e *Engine) SetContextCursor(i int) svc.Out {
	if !e.pctx.Ready || i < 0 || i == e.pctx.Cursor {
		return svc.Out{}
	}
	e.pctx.Cursor = i
	return svc.Out{Events: []event.Event{event.ContextChanged{Ctx: e.contextCopy()}}}
}

func (e *Engine) LoadSongs(token music.PageToken) svc.Out {
	if e.sec == nil {
		return svc.Out{}
	}
	sec := e.sec
	return svc.Out{Cmd: e.tr.Start(keySongs, func(ctx context.Context) any {
		p, err := sec.Songs(ctx, token)
		return songsResult{page: p, append: token != "", err: err}
	})}
}

func (e *Engine) LoadSection(s music.Section, token music.PageToken) svc.Out {
	if e.sec == nil {
		return svc.Out{}
	}
	sec := e.sec
	return svc.Out{Cmd: e.tr.Start(keySection, func(ctx context.Context) any {
		p, err := sec.Section(ctx, s, token)
		return sectionResult{sec: s, page: p, append: token != "", err: err}
	})}
}

func (e *Engine) LoadRecentlyPlayed() svc.Out {
	if e.hist == nil || e.tr.InFlight(keyRecent) {
		return svc.Out{}
	}
	h := e.hist
	return svc.Out{Cmd: e.tr.Start(keyRecent, func(ctx context.Context) any {
		items, err := h.RecentlyPlayed(ctx, RecentLimit)
		return recentResult{items: items, err: err}
	})}
}

func PinLetter(r rune) bool { return r >= 'A' && r <= 'Z' }

func (e *Engine) pinsChanged() svc.Out {
	return svc.Out{Events: []event.Event{event.PinsChanged{Pins: slices.Clone(e.pins), Marks: slices.Clone(e.marks)}}}
}

func (e *Engine) pinIndex(ref music.ItemRef) int {
	return slices.IndexFunc(e.pins, func(p music.Item) bool { return p.Ref == ref })
}

func (e *Engine) PinMark(ref music.ItemRef) (rune, bool) {
	if i := e.pinIndex(ref); i >= 0 {
		return e.marks[i], true
	}
	return 0, false
}

func (e *Engine) Marked(mark rune) (music.ItemRef, bool) {
	if i := slices.Index(e.marks, mark); i >= 0 && PinLetter(mark) {
		return e.pins[i].Ref, true
	}
	return music.ItemRef{}, false
}

func (e *Engine) Pinned() ([]music.Item, []rune) { return slices.Clone(e.pins), slices.Clone(e.marks) }

func (e *Engine) letter(i int, mark rune) {
	for j := range e.marks {
		if e.marks[j] == mark {
			e.marks[j] = 0
		}
	}
	e.marks[i] = mark
}

func (e *Engine) Pin(ref music.ItemRef, mark rune, on bool) svc.Out {
	if !PinLetter(mark) {
		mark = 0
	}
	i := e.pinIndex(ref)
	switch {
	case !on && i < 0:
		return svc.Out{}
	case !on:
		e.pins = slices.Delete(e.pins, i, i+1)
		e.marks = slices.Delete(e.marks, i, i+1)
		return e.pinsChanged()
	case i >= 0:
		if mark == 0 || e.marks[i] == mark {
			return svc.Out{}
		}
		e.letter(i, mark)
		return e.pinsChanged()
	}
	if len(e.pins) >= MaxPins || strings.TrimSpace(ref.ID) == "" {
		return svc.Out{}
	}
	e.pins = append(e.pins, music.Item{Ref: ref, Title: e.title(ref)})
	e.marks = append(e.marks, 0)
	if mark != 0 {
		e.letter(len(e.marks)-1, mark)
	}
	return e.pinsChanged()
}

func copyItemPage(p music.ItemPage) music.ItemPage {
	p.Items = append([]music.Item(nil), p.Items...)
	return p
}

var _ svc.Service = (*Engine)(nil)
