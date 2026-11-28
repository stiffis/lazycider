package grid

import (
	"strconv"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const (
	ListMinBody = 14
	TallBody    = 24
	TilePx      = 128
	thumbCap    = 24
)

type Shelf struct {
	Title string
	Items []music.Item
	Rows  int
	Next  music.PageToken
	Empty string
}

type pos struct{ shelf, idx int }

type Model struct {
	rev     uint64
	route   intent.Route
	shelves []Shelf
	off     []int
	cur     pos
	top     int
	w, h    int
	loaded  bool
	failed  bool
	more    bool
	artOff  bool
	thumbs  *pane.Thumbs
	section music.Section
	browse  music.BrowsePage
}

func New(env *comp.Env) *Model { return ForRoute(env, intent.Route{Page: intent.PageAlbums}) }

func ForRoute(env *comp.Env, r intent.Route) *Model {
	m := &Model{rev: 1, route: r, thumbs: pane.NewThumbs(thumbCap)}
	switch r.Page {
	case intent.PageRecentlyAdded:
		m.section = music.SectionRecentlyAdded
	case intent.PageAlbums:
		m.section = music.SectionAlbums
	case intent.PageArtists:
		m.section = music.SectionArtists
	case intent.PageNew:
		m.browse = music.BrowseNew
	case intent.PageRadio:
		m.browse = music.BrowseRadio
	case intent.PageAppleMusicPlaylists:
		m.browse = music.BrowseAppleMusicPlaylists
	}
	return m
}

func (m *Model) Route() intent.Route { return m.route }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Bump() { m.rev++ }

func (m *Model) Context() keymap.Context { return keymap.CtxGrid }

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindSectionLoaded, event.KindBrowseLoaded, event.KindRecentlyPlayedLoaded, event.KindArtReady, event.KindArtworkModeChanged}
}

func Metrics(w, h int) (artH, tileW, cols int) {
	artH = 7
	if h < TallBody {
		artH = pane.Clamp((h-8)/2, 3, 7)
	}
	tileW = pane.Clamp(2*artH, 14, 22)
	cols = max(2, (w-1+2)/(tileW+2))
	tileW = min(22, (w-1-2*(cols-1))/cols)
	return artH, max(0, tileW), cols
}

func (m *Model) listMode(w, h int) bool {
	_, tileW, _ := Metrics(w, h)
	return m.artOff || h < ListMinBody || tileW < 8
}

func (m *Model) cols() int {
	if m.listMode(m.w, m.h) {
		return 1
	}
	_, _, c := Metrics(m.w, m.h)
	return c
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	if box.W == m.w && box.H == m.h {
		return
	}
	m.w, m.h = box.W, box.H
	m.clampOffsets()
	m.follow()
	m.rev++
}

func (m *Model) Loaded(shelves []Shelf) {
	key := m.Current()
	m.shelves = append(m.shelves[:0:0], shelves...)
	m.loaded, m.failed, m.more = true, false, false
	if len(m.off) != len(m.shelves) {
		m.off = make([]int, len(m.shelves))
	}
	m.cur = m.find(key.Ref)
	m.clampOffsets()
	m.follow()
	m.rev++
}

func (m *Model) Failed() {
	m.more = false
	if !m.loaded {
		m.failed = true
	}
	m.rev++
}

func (m *Model) Shelves() []Shelf { return m.shelves }

func (m *Model) find(ref music.ItemRef) pos {
	if !ref.IsZero() {
		for s := range m.shelves {
			for i := range m.shelves[s].Items {
				if m.shelves[s].Items[i].Ref == ref {
					return pos{s, i}
				}
			}
		}
	}
	if c := m.cur; c.shelf < len(m.shelves) && len(m.shelves[c.shelf].Items) > 0 {
		return pos{c.shelf, min(c.idx, len(m.shelves[c.shelf].Items)-1)}
	}
	for s := range m.shelves {
		if len(m.shelves[s].Items) > 0 {
			return pos{s, 0}
		}
	}
	return pos{}
}

func (m *Model) Current() music.Item {
	if m.cur.shelf < len(m.shelves) && m.cur.idx < len(m.shelves[m.cur.shelf].Items) {
		return m.shelves[m.cur.shelf].Items[m.cur.idx]
	}
	return music.Item{}
}

func (m *Model) Cursor() (shelf, idx int) { return m.cur.shelf, m.cur.idx }

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.SectionLoaded:
		if m.browse != 0 || !m.isSection() || e.Section != m.section {
			return comp.Effect{}
		}
		if e.Err != nil {
			m.Failed()
			return comp.Effect{}
		}
		items := e.Page.Items
		if e.Append && len(m.shelves) == 1 {
			items = append(append([]music.Item(nil), m.shelves[0].Items...), items...)
		}
		m.Loaded([]Shelf{{Items: items, Next: e.Page.Next}})
		return m.WantArt(env)
	case event.BrowseLoaded:
		if !m.isBrowse() || e.Page != m.browse {
			return comp.Effect{}
		}
		if e.Err != nil {
			m.Failed()
			return comp.Effect{}
		}
		shelves := make([]Shelf, 0, len(e.Data.Shelves))
		for _, s := range e.Data.Shelves {
			shelves = append(shelves, Shelf{Title: s.Title, Items: s.Items, Next: s.Next})
		}
		m.Loaded(shelves)
		return m.WantArt(env)
	case event.RecentlyPlayedLoaded:
		if m.route.Page != intent.PageRecentlyPlayed {
			return comp.Effect{}
		}
		if e.Err != nil {
			m.Failed()
			return comp.Effect{}
		}
		m.Loaded([]Shelf{{Items: e.Items}})
		return m.WantArt(env)
	case event.ArtReady:
		if m.thumbs.Ready(e) {
			m.rev++
		}
	case event.ArtworkModeChanged:
		if off := e.Mode == uint8(image.ModeOff); off != m.artOff {
			m.artOff = off
			m.clampOffsets()
			m.follow()
			m.rev++
			return m.WantArt(env)
		}
	}
	return comp.Effect{}
}

func (m *Model) isSection() bool {
	switch m.route.Page {
	case intent.PageRecentlyAdded, intent.PageAlbums, intent.PageArtists:
		return true
	}
	return false
}

func (m *Model) isBrowse() bool {
	switch m.route.Page {
	case intent.PageNew, intent.PageRadio, intent.PageAppleMusicPlaylists:
		return true
	}
	return false
}

type vrow struct {
	header bool
	shelf  int
	from   int
	to     int
}

func (m *Model) shelfRows(s int, cols int) (from, n int) {
	sh := m.shelves[s]
	total := (len(sh.Items) + cols - 1) / cols
	if sh.Rows <= 0 {
		return 0, total
	}
	return m.off[s], min(sh.Rows, total)
}

func (m *Model) rows(cols int) []vrow {
	var out []vrow
	for s := range m.shelves {
		sh := m.shelves[s]
		if sh.Title != "" {
			out = append(out, vrow{header: true, shelf: s})
		}
		if len(sh.Items) == 0 {
			if sh.Empty != "" {
				out = append(out, vrow{shelf: s, from: -1, to: -1})
			}
			continue
		}
		off, n := m.shelfRows(s, cols)
		for r := 0; r < n; r++ {
			from := r * cols
			if sh.Rows > 0 {
				from = off + r*cols
			}
			to := min(from+cols, len(sh.Items))
			if from >= len(sh.Items) {
				break
			}
			out = append(out, vrow{shelf: s, from: from, to: to})
		}
	}
	return out
}

func (m *Model) rowHeight(r vrow) int {
	if r.header || r.from < 0 || m.listMode(m.w, m.h) {
		return 1
	}
	a, _, _ := Metrics(m.w, m.h)
	return a + 3
}

func (m *Model) clampOffsets() {
	if len(m.off) != len(m.shelves) {
		m.off = make([]int, len(m.shelves))
	}
	cols := m.cols()
	for s := range m.shelves {
		sh := m.shelves[s]
		if sh.Rows <= 0 {
			m.off[s] = 0
			continue
		}
		window := sh.Rows * cols
		maxOff := max(0, len(sh.Items)-window)
		if s == m.cur.shelf {
			if m.cur.idx < m.off[s] {
				m.off[s] = m.cur.idx
			}
			if m.cur.idx >= m.off[s]+window {
				m.off[s] = m.cur.idx - window + 1
			}
		}
		m.off[s] = max(0, min(m.off[s], maxOff))
	}
}

func (m *Model) follow() {
	if m.h <= 0 {
		return
	}
	cols := m.cols()
	line, start, end, hdr, total := 0, -1, -1, -1, 0
	prevShelf := -1
	for _, r := range m.rows(cols) {
		h := m.rowHeight(r)
		if r.header && r.shelf == m.cur.shelf {
			hdr = line
		}
		if !r.header && r.shelf == m.cur.shelf && m.cur.idx >= r.from && m.cur.idx < r.to {
			start, end = line, line+h
			if prevShelf != r.shelf && hdr >= 0 {
				start = hdr
			}
		}
		if !r.header {
			prevShelf = r.shelf
		}
		line += h
		total = line
	}
	if start < 0 {
		return
	}
	if start < m.top {
		m.top = start
	}
	if end > m.top+m.h {
		m.top = end - m.h
	}
	m.top = max(0, min(m.top, total-m.h))
}

func (m *Model) WantArt(env *comp.Env) comp.Effect {
	if m.listMode(m.w, m.h) && m.artOff {
		return comp.Effect{}
	}
	cols := m.cols()
	var refs []music.ArtworkRef
	line := 0
	for _, r := range m.rows(cols) {
		h := m.rowHeight(r)
		if line > m.top+m.h+h {
			break
		}
		if !r.header && r.from >= 0 && line+h > m.top {
			for _, it := range m.shelves[r.shelf].Items[r.from:r.to] {
				refs = append(refs, it.Art)
			}
		}
		line += h
	}
	return pane.Want(m.thumbs.Want(env, refs, TilePx))
}

func (m *Model) Slots() []image.Slot { return m.thumbs.Slots() }

func (m *Model) move(inv keymap.Invocation) bool {
	if len(m.shelves) == 0 {
		return false
	}
	cols := m.cols()
	n := inv.N()
	sh := m.shelves[m.cur.shelf].Items
	switch inv.Action {
	case keymap.ActLeft:
		lo := 0
		if m.shelves[m.cur.shelf].Rows <= 0 {
			lo = m.cur.idx / cols * cols
		}
		m.cur.idx = max(lo, m.cur.idx-n)
	case keymap.ActRight:
		hi := len(sh) - 1
		if m.shelves[m.cur.shelf].Rows <= 0 {
			hi = min(hi, m.cur.idx/cols*cols+cols-1)
		}
		m.cur.idx = max(0, min(hi, m.cur.idx+n))
	case keymap.ActDown, keymap.ActUp:
		d := 1
		if inv.Action == keymap.ActUp {
			d = -1
		}
		for i := 0; i < n; i++ {
			m.step(d, cols)
		}
	case keymap.ActParagraphNext, keymap.ActSectionNext, keymap.ActParagraphPrev, keymap.ActSectionPrev:
		d := 1
		if inv.Action == keymap.ActParagraphPrev || inv.Action == keymap.ActSectionPrev {
			d = -1
		}
		for i := 0; i < n; i++ {
			for s := m.cur.shelf + d; s >= 0 && s < len(m.shelves); s += d {
				if len(m.shelves[s].Items) > 0 {
					m.cur = pos{s, 0}
					break
				}
			}
		}
	case keymap.ActFirst:
		m.cur = m.find(music.ItemRef{})
		m.cur.idx = 0
	case keymap.ActLast:
		for s := len(m.shelves) - 1; s >= 0; s-- {
			if len(m.shelves[s].Items) > 0 {
				m.cur = pos{s, len(m.shelves[s].Items) - 1}
				break
			}
		}
	case keymap.ActRowStart:
		m.cur.idx = m.cur.idx / cols * cols
	case keymap.ActRowEnd:
		m.cur.idx = min(len(sh)-1, m.cur.idx/cols*cols+cols-1)
	default:
		return false
	}
	return true
}

func (m *Model) step(d, cols int) {
	sh := m.shelves[m.cur.shelf]
	col := m.cur.idx % cols
	if sh.Rows > 0 {
		col = (m.cur.idx - m.off[m.cur.shelf]) % cols
	}
	next := m.cur.idx + d*cols
	if sh.Rows > 0 {
		off := m.off[m.cur.shelf]
		if next >= off && next < off+sh.Rows*cols && next < len(sh.Items) {
			m.cur.idx = next
			return
		}
	} else if next >= 0 && next < len(sh.Items) {
		m.cur.idx = next
		return
	} else if d > 0 && next/cols == (len(sh.Items)-1)/cols && next/cols != m.cur.idx/cols {
		m.cur.idx = len(sh.Items) - 1
		return
	}
	for s := m.cur.shelf + d; s >= 0 && s < len(m.shelves); s += d {
		items := m.shelves[s].Items
		if len(items) == 0 {
			continue
		}
		if d > 0 {
			m.cur = pos{s, min(col, len(items)-1)}
			if m.shelves[s].Rows > 0 {
				m.cur.idx = min(m.off[s]+col, len(items)-1)
			}
			return
		}
		last := (len(items) - 1) / cols * cols
		if m.shelves[s].Rows > 0 {
			_, rows := m.shelfRows(s, cols)
			last = m.off[s] + (rows-1)*cols
		}
		m.cur = pos{s, min(last+col, len(items)-1)}
		return
	}
}

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	switch inv.Action {
	case keymap.ActOpen, keymap.ActPlay:
		it := m.Current()
		if inv.Action == keymap.ActPlay {
			return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Play{Req: music.PlayRequest{Container: it.Ref}}}}
		}
		return pane.OpenOrPlay(it.Ref)
	case keymap.ActPreview:
		if r, ok := pane.RouteFor(m.Current().Ref); ok {
			return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Open{Route: r}}}
		}
		return comp.Outcome{Handled: true}
	case keymap.ActPlayNext, keymap.ActPlayLater:
		it := m.Current()
		if it.Ref.IsZero() {
			return comp.Outcome{Handled: true}
		}
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: []music.ItemRef{it.Ref}, Next: inv.Action == keymap.ActPlayNext}}}
	case keymap.ActRefresh:
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Refresh{}}}
	}
	before, beforeTop := m.cur, m.top
	if !m.move(inv) {
		return comp.Outcome{}
	}
	m.clampOffsets()
	m.follow()
	if m.cur != before || m.top != beforeTop {
		m.rev++
	}
	out := comp.Outcome{Handled: true, Effect: m.WantArt(env)}
	sh := m.shelves[m.cur.shelf]
	if sh.Next != "" && !m.more && sh.Rows <= 0 && m.cur.idx >= len(sh.Items)-2*m.cols() {
		m.more = true
		out.Intent = intent.LoadMore{Route: m.route, Token: sh.Next}
	}
	return out
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, 0, box.H)
	switch {
	case m.failed:
		retry := pane.Hint(env, keymap.CtxGrid, keymap.ActRefresh, env.Text.T(i18n.ContentHintRetry))
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.T(i18n.ContentStateError), Role: theme.Error}, {Text: env.Text.T(i18n.ContentStateErrorReason), Role: theme.TextMuted}, {Text: retry, Role: theme.KeyHint}})
	case !m.loaded:
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.T(i18n.ContentStateLoading), Role: theme.TextDisabled}})
	case m.empty():
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.T(i18n.ContentStateEmpty), Role: theme.TextMuted}})
	}
	list := m.listMode(box.W, box.H)
	artH, tileW, cols := Metrics(box.W, box.H)
	if list {
		cols = 1
	}
	line := 0
	for _, r := range m.rows(cols) {
		h := 1
		if !r.header && r.from >= 0 && !list {
			h = artH + 3
		}
		if line+h <= m.top {
			line += h
			continue
		}
		var block []string
		switch {
		case r.header:
			block = []string{m.header(env, box.W, r.shelf, cols)}
		case r.from < 0:
			block = []string{pane.LeftRight(env, box.W, m.shelves[r.shelf].Empty, theme.TextMuted, "", theme.Text)}
		case list:
			it := m.shelves[r.shelf].Items[r.from]
			sel := r.shelf == m.cur.shelf && r.from == m.cur.idx
			block = []string{pane.ItemRow(env, box.W, pane.CursorFor(box, sel), m.thumbs.Lines(env, it.Art, 2, 1), it.Title, it.Subtitle)}
		default:
			block = m.tiles(env, box, r, artH, tileW)
		}
		skip := max(0, m.top-line)
		for _, l := range block[min(skip, len(block)):] {
			if len(out) == box.H {
				break
			}
			out = append(out, l)
		}
		line += h
		if len(out) == box.H {
			break
		}
	}
	return pane.Fill(out, box.H, box.W)
}

func (m *Model) empty() bool {
	for _, s := range m.shelves {
		if len(s.Items) > 0 || s.Empty != "" {
			return false
		}
	}
	return true
}

func (m *Model) header(env *comp.Env, w, s, cols int) string {
	sh := m.shelves[s]
	right := strconv.Itoa(len(sh.Items))
	if sh.Rows > 0 && len(sh.Items) > sh.Rows*cols {
		from := m.off[s] + 1
		to := min(len(sh.Items), m.off[s]+sh.Rows*cols)
		right = env.Text.F(i18n.ContentShelfRange, strconv.Itoa(from), strconv.Itoa(to), strconv.Itoa(len(sh.Items))) + " ›"
	}
	if len(sh.Items) == 0 {
		right = ""
	}
	return pane.LeftRight(env, w, sh.Title, theme.SectionHeader, right, theme.TextMuted)
}

func (m *Model) tiles(env *comp.Env, box comp.Box, r vrow, artH, tileW int) []string {
	items := m.shelves[r.shelf].Items[r.from:r.to]
	out := make([]string, 0, artH+3)
	used := 1 + len(items)*tileW + 2*max(0, len(items)-1)
	pad := pane.Spaces(max(0, box.W-used))
	aw := min(tileW, 2*artH)
	left := (tileW - aw) / 2
	arts := make([][]string, len(items))
	for i, it := range items {
		arts[i] = m.thumbs.Lines(env, it.Art, aw, artH)
	}
	for l := 0; l < artH; l++ {
		var b []byte
		b = append(b, ' ')
		for i := range items {
			if i > 0 {
				b = append(b, "  "...)
			}
			b = append(b, pane.Spaces(left)...)
			switch {
			case len(arts[i]) == artH:
				b = append(b, arts[i][l]...)
			case l == artH/2:
				b = append(b, pane.Spaces((aw-1)/2)...)
				b = env.Theme.AppendPaint(b, theme.TextDisabled, "◆")
				b = append(b, pane.Spaces(aw-1-(aw-1)/2)...)
			default:
				b = append(b, pane.Spaces(aw)...)
			}
			b = append(b, pane.Spaces(tileW-aw-left)...)
		}
		b = append(b, pad...)
		out = append(out, string(b))
	}
	for l := 0; l < 2; l++ {
		var b []byte
		b = append(b, ' ')
		for i, it := range items {
			if i > 0 {
				b = append(b, "  "...)
			}
			s, role := it.Title, theme.Text
			if l == 1 {
				s, role = it.Subtitle, theme.TextMuted
			}
			if r.shelf == m.cur.shelf && r.from+i == m.cur.idx {
				role = theme.SelectionInactive
				if box.Focused {
					role = theme.Selection
				}
			}
			b = env.Theme.AppendPaint(b, role, pane.Cell(s, tileW, false))
		}
		b = append(b, pad...)
		out = append(out, string(b))
	}
	out = append(out, pane.Blank(box.W))
	return out
}

var _ comp.Subscriber = (*Model)(nil)
var _ comp.Actor = (*Model)(nil)
var _ comp.Resizer = (*Model)(nil)
var _ comp.Imager = (*Model)(nil)
