package sidebar

import (
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Section uint8

const (
	SecAppleMusic Section = iota
	SecLibrary
	SecPins
	SecAppleMusicPlaylists
	SecPlaylists
	SecCount
)

const (
	foldPrefix = "sidebar/"
	pinPx      = 32
	pinThumbs  = 12
)

type Page struct {
	ID    intent.PageID
	Sec   Section
	Title i18n.Key
	Needs caps.Set
}

func Pages() []Page {
	library := caps.Library | caps.LibrarySections
	return []Page{
		{intent.PageHome, SecAppleMusic, i18n.ContentPageHome, caps.Catalog},
		{intent.PageNew, SecAppleMusic, i18n.ContentPageNew, caps.Catalog | caps.Browse},
		{intent.PageRadio, SecAppleMusic, i18n.ContentPageRadio, caps.Catalog | caps.Browse},
		{intent.PageRecentlyAdded, SecLibrary, i18n.ContentPageRecentlyAdded, library},
		{intent.PageSongs, SecLibrary, i18n.ContentPageSongs, library},
		{intent.PageAlbums, SecLibrary, i18n.ContentPageAlbums, library},
		{intent.PageArtists, SecLibrary, i18n.ContentPageArtists, library},
	}
}

func SectionName(s Section) string {
	switch s {
	case SecAppleMusic:
		return "applemusic"
	case SecLibrary:
		return "library"
	case SecPins:
		return "pins"
	case SecAppleMusicPlaylists:
		return "amplaylists"
	case SecPlaylists:
		return "playlists"
	}
	return ""
}

func sectionByName(name string) (Section, bool) {
	for s := Section(0); s < SecCount; s++ {
		if SectionName(s) == name {
			return s, true
		}
	}
	return 0, false
}

func sectionNeeds(s Section) caps.Set {
	switch s {
	case SecAppleMusic:
		return caps.Catalog
	case SecLibrary:
		return caps.Library | caps.LibrarySections
	case SecAppleMusicPlaylists:
		return caps.EditorialPlaylists
	case SecPlaylists:
		return caps.Library
	}
	return 0
}

func sectionTitle(s Section) i18n.Key {
	switch s {
	case SecAppleMusic:
		return i18n.ContentSectionAppleMusic
	case SecLibrary:
		return i18n.ContentSectionLibrary
	case SecPins:
		return i18n.ContentSectionPins
	case SecAppleMusicPlaylists:
		return i18n.ContentSectionAppleMusicPlaylists
	}
	return i18n.ContentSectionPlaylists
}

type rowKind uint8

const (
	rowHeader rowKind = iota
	rowPage
	rowPin
	rowPlaylist
	rowEmpty
)

type row struct {
	kind  rowKind
	sec   Section
	page  intent.PageID
	title i18n.Key
	ref   music.ItemRef
	name  string
	art   music.ArtworkRef
	count int
}

type Model struct {
	rev       uint64
	caps      caps.Set
	order     []Section
	closed    [SecCount]bool
	pins      []music.Item
	playlists []music.Playlist
	rows      []row
	headers   []int
	view      listview.View
	h         int
	moved     bool
	placed    bool
	active    intent.Route
	playing   music.ItemRef
	thumbs    *pane.Thumbs
}

func New(env *comp.Env) *Model {
	m := &Model{rev: 1, caps: env.Caps, thumbs: pane.NewThumbs(pinThumbs)}
	m.closed[SecAppleMusicPlaylists] = true
	m.active = intent.Route{Page: intent.PageHome}
	for s := Section(0); s < SecCount; s++ {
		m.order = append(m.order, s)
	}
	m.rebuild()
	return m
}

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Context() keymap.Context { return keymap.CtxTree }

func (m *Model) rebuild() {
	have := m.caps
	var key row
	if c := m.view.Cursor; c >= 0 && c < len(m.rows) {
		key = m.rows[c]
	}
	m.rows, m.headers = m.rows[:0], m.headers[:0]
	for _, s := range m.order {
		if !have.Has(sectionNeeds(s)) {
			continue
		}
		var items []row
		switch s {
		case SecAppleMusic, SecLibrary:
			for _, p := range Pages() {
				if p.Sec == s && have.Has(p.Needs) {
					items = append(items, row{kind: rowPage, sec: s, page: p.ID, title: p.Title})
				}
			}
		case SecPins:
			for _, p := range m.pins {
				items = append(items, row{kind: rowPin, sec: s, ref: p.Ref, name: p.Title, art: p.Art})
			}
			if len(items) == 0 {
				items = append(items, row{kind: rowEmpty, sec: s})
			}
		case SecAppleMusicPlaylists, SecPlaylists:
			for _, p := range m.playlists {
				if p.Editorial == (s == SecAppleMusicPlaylists) {
					items = append(items, row{kind: rowPlaylist, sec: s, ref: p.Ref, name: p.Name, art: p.Art})
				}
			}
		}
		if len(items) == 0 && s != SecPins {
			continue
		}
		h := row{kind: rowHeader, sec: s, title: sectionTitle(s)}
		if s == SecAppleMusicPlaylists || s == SecPlaylists {
			h.count = len(items)
		}
		m.headers = append(m.headers, len(m.rows))
		m.rows = append(m.rows, h)
		if !m.closed[s] {
			m.rows = append(m.rows, items...)
		}
	}
	m.view.SetLen(len(m.rows))
	if i := m.find(key); i >= 0 {
		m.view.GoTo(i)
	}
}

func same(a, b row) bool {
	return a.kind == b.kind && a.sec == b.sec && a.page == b.page && a.ref == b.ref
}

func (m *Model) find(r row) int {
	for i := range m.rows {
		if same(m.rows[i], r) {
			return i
		}
	}
	if r.kind != rowHeader {
		for i := range m.rows {
			if m.rows[i].kind == rowHeader && m.rows[i].sec == r.sec {
				return i
			}
		}
	}
	return -1
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	if box.H == m.h {
		return
	}
	m.h = box.H
	before := m.view
	m.view.SetHeight(max(0, box.H-1))
	if m.view != before {
		m.rev++
	}
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindPlaylistsLoaded, event.KindPinsChanged, event.KindArtReady, event.KindCapsChanged, event.KindLayoutOptionsChanged, event.KindRouteChanged, event.KindContextChanged}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.PlaylistsLoaded:
		if e.Err != nil {
			return comp.Effect{}
		}
		m.playlists = append(m.playlists[:0:0], e.Playlists...)
		m.rebuild()
		m.placeFirstPlaylist()
		m.rev++
	case event.PinsChanged:
		m.pins = append(m.pins[:0:0], e.Pins...)
		m.rebuild()
		m.rev++
		return m.wantArt(env)
	case event.ArtReady:
		if m.thumbs.Ready(e) {
			m.rev++
		}
	case event.CapsChanged:
		m.caps = e.Caps
		m.rebuild()
		m.rev++
	case event.LayoutOptionsChanged:
		m.setOrder(e.Opts.Sections)
		m.rebuild()
		m.rev++
	case event.RouteChanged:
		if e.Route != m.active {
			m.active = e.Route
			m.rev++
		}
	case event.ContextChanged:
		if e.Ctx.Ref != m.playing {
			m.playing = e.Ctx.Ref
			m.rev++
		}
	}
	return comp.Effect{}
}

func (m *Model) placeFirstPlaylist() {
	if m.moved || m.placed {
		return
	}
	for i, r := range m.rows {
		if r.kind == rowPlaylist && r.sec == SecPlaylists {
			m.view.GoTo(i)
			m.placed = true
			return
		}
	}
}

func (m *Model) setOrder(names []string) {
	m.order = m.order[:0]
	seen := [SecCount]bool{}
	for _, n := range names {
		if s, ok := sectionByName(strings.ToLower(strings.TrimSpace(n))); ok && !seen[s] {
			seen[s] = true
			m.order = append(m.order, s)
		}
	}
	if len(m.order) == 0 {
		for s := Section(0); s < SecCount; s++ {
			m.order = append(m.order, s)
		}
	}
}

func (m *Model) wantArt(env *comp.Env) comp.Effect {
	from, to := m.view.Visible()
	var refs []music.ArtworkRef
	for i := max(0, from); i < min(to, len(m.rows)); i++ {
		if m.rows[i].kind == rowPin {
			refs = append(refs, m.rows[i].art)
		}
	}
	if m.view.Height == 0 {
		for _, p := range m.pins {
			refs = append(refs, p.Art)
		}
	}
	return pane.Want(m.thumbs.Want(env, refs, pinPx))
}

func (m *Model) Slots() []image.Slot { return m.thumbs.Slots() }

func (m *Model) SaveUI(ui *persist.UI) {
	for s := Section(0); s < SecCount; s++ {
		state := "open"
		if m.closed[s] {
			state = "closed"
		}
		ui.Folds = append(ui.Folds, foldPrefix+SectionName(s)+"="+state)
	}
}

func (m *Model) LoadUI(ui persist.UI) {
	changed := false
	for _, f := range ui.Folds {
		rest, ok := strings.CutPrefix(f, foldPrefix)
		if !ok {
			continue
		}
		name, state, _ := strings.Cut(rest, "=")
		if s, ok := sectionByName(name); ok {
			m.closed[s] = state == "closed"
			changed = true
		}
	}
	if changed {
		m.rebuild()
		m.rev++
	}
}

func (m *Model) Closed(s Section) bool { return m.closed[s] }

func (m *Model) cur() (row, bool) {
	c := m.view.Cursor
	if c < 0 || c >= len(m.rows) {
		return row{}, false
	}
	return m.rows[c], true
}

func (m *Model) header(sec Section) int {
	for _, h := range m.headers {
		if m.rows[h].sec == sec {
			return h
		}
	}
	return -1
}

func (m *Model) fold(sec Section, closed bool) {
	if m.closed[sec] == closed {
		return
	}
	m.closed[sec] = closed
	m.rebuild()
	if closed {
		if h := m.header(sec); h >= 0 {
			m.view.GoTo(h)
		}
	}
}

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	r, ok := m.cur()
	handled := comp.Outcome{Handled: true}
	switch inv.Action {
	case keymap.ActFoldToggle:
		if !ok {
			return handled
		}
		m.fold(r.sec, !m.closed[r.sec])
	case keymap.ActFoldOpen:
		if ok {
			m.fold(r.sec, false)
		}
	case keymap.ActFoldClose:
		if ok {
			m.fold(r.sec, true)
		}
	case keymap.ActFoldOpenAll, keymap.ActFoldCloseAll:
		for s := Section(0); s < SecCount; s++ {
			m.closed[s] = inv.Action == keymap.ActFoldCloseAll
		}
		m.rebuild()
	case keymap.ActFoldNext, keymap.ActSectionNext:
		m.view.GoTo(listview.NextHeader(m.headers, m.view.Cursor, inv.Count))
	case keymap.ActFoldPrev, keymap.ActSectionPrev:
		m.view.GoTo(listview.PrevHeader(m.headers, m.view.Cursor, inv.Count))
	case keymap.ActOpen, keymap.ActRight, keymap.ActPreview:
		if !ok {
			return handled
		}
		if r.kind == rowHeader {
			if inv.Action == keymap.ActOpen {
				m.fold(r.sec, !m.closed[r.sec])
			} else {
				m.fold(r.sec, false)
			}
			break
		}
		if rt, ok := r.route(); ok {
			return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Open{Route: rt}}}
		}
		return handled
	case keymap.ActLeft:
		if !ok || r.kind == rowHeader || m.closed[r.sec] {
			return comp.Outcome{}
		}
		m.fold(r.sec, true)
	case keymap.ActPlayNext, keymap.ActPlayLater:
		if !ok || (r.kind != rowPlaylist && r.kind != rowPin) {
			return handled
		}
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: []music.ItemRef{r.ref}, Next: inv.Action == keymap.ActPlayNext}}}
	case keymap.ActRemove:
		if !ok || r.kind != rowPin {
			return handled
		}
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Pin{Ref: r.ref, On: false}}}
	default:
		if !pane.Motion(&m.view, inv) {
			return comp.Outcome{}
		}
		m.moved = true
		m.rev++
		return comp.Outcome{Handled: true, Effect: m.wantArt(env)}
	}
	m.moved = true
	m.rev++
	return handled
}

func (r row) route() (intent.Route, bool) {
	switch r.kind {
	case rowPage:
		return intent.Route{Page: r.page}, true
	case rowPin, rowPlaylist:
		switch r.ref.Kind {
		case music.KindAlbum:
			return intent.Route{Page: intent.PageAlbum, Ref: r.ref}, true
		case music.KindArtist:
			return intent.Route{Page: intent.PageArtist, Ref: r.ref}, true
		case music.KindPlaylist:
			return intent.Route{Page: intent.PagePlaylist, Ref: r.ref}, true
		}
		if r.kind == rowPlaylist {
			return intent.Route{Page: intent.PagePlaylist, Ref: r.ref}, true
		}
	}
	return intent.Route{}, false
}

func (m *Model) isActive(r row) bool {
	rt, ok := r.route()
	if !ok {
		return false
	}
	if r.kind == rowPage {
		return m.active.Page == rt.Page && m.active.Ref.IsZero()
	}
	return m.active.Ref == rt.Ref && m.active.Page == rt.Page
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, 0, box.H)
	out = append(out, m.searchBox(env, box))
	v := pane.Sized(m.view, len(m.rows), box.H-1)
	from, to := v.Visible()
	for i := from; i < to; i++ {
		out = append(out, m.line(env, box, m.rows[i], pane.CursorFor(box, i == v.Cursor)))
	}
	return pane.Fill(out, box.H, box.W)
}

func (m *Model) searchBox(env *comp.Env, box comp.Box) string {
	hint := env.Hints.For(keymap.CtxTree, keymap.ActCatalogSearch)
	return pane.LeftRight(env, box.W, "⌕ "+env.Text.T(i18n.ContentSidebarSearch), theme.TextMuted, hint, theme.KeyHint)
}

func (m *Model) line(env *comp.Env, box comp.Box, r row, cur pane.Cur) string {
	bw := max(0, box.W-2)
	switch r.kind {
	case rowHeader:
		glyph := "▾ "
		if m.closed[r.sec] {
			glyph = "▸ "
		}
		count := ""
		if r.count > 0 {
			count = strconv.Itoa(r.count)
		}
		cw := text.Width(count)
		gap := 0
		if cw > 0 {
			gap = 1
		}
		return pane.Row(env, box.W, cur, "", theme.Text,
			pane.Seg{Text: glyph + env.Text.T(r.title), W: bw - cw - gap, Role: theme.SectionHeader},
			pane.Gap(gap),
			pane.Seg{Text: count, W: cw, Role: theme.TextMuted, Right: true})
	case rowEmpty:
		return pane.Row(env, box.W, cur, "", theme.Text, pane.Gap(2), pane.Seg{Text: env.Text.T(i18n.ContentPinsEmpty), W: bw - 2, Role: theme.TextMuted})
	}
	mark, markRole := "", theme.Text
	if m.isActive(r) {
		mark, markRole = "▎", theme.Accent
	}
	label := r.name
	if r.kind == rowPage {
		label = env.Text.T(r.title)
	}
	tail := ""
	if !m.playing.IsZero() && r.ref == m.playing {
		tail = "♪"
	}
	tw := text.Width(tail)
	tgap := 0
	if tw > 0 {
		tgap = 1
	}
	if r.kind != rowPin {
		return pane.Row(env, box.W, cur, mark, markRole,
			pane.Gap(2),
			pane.Seg{Text: label, W: bw - 2 - tw - tgap, Role: theme.Text},
			pane.Gap(tgap),
			pane.Seg{Text: tail, W: tw, Role: theme.Playing})
	}
	thumb := m.pinThumb(env, r)
	if cur != pane.CurNone {
		body := pane.Body(bw, []pane.Seg{pane.Gap(2), {Text: label, W: bw - 2 - tw - tgap}, pane.Gap(tgap), {Text: tail, W: tw}})
		return pane.Styled(env, box.W, cur, body)
	}
	if bw < 6 {
		return pane.Row(env, box.W, cur, mark, markRole, pane.Seg{Text: label, W: bw, Role: theme.Text})
	}
	var b []byte
	b = append(b, pane.Mark(env, mark, markRole)...)
	b = append(b, "  "...)
	b = append(b, thumb...)
	b = append(b, ' ')
	b = pane.AppendSegs(env, b, bw-5, []pane.Seg{
		{Text: label, W: bw - 5 - tw - tgap, Role: theme.Text},
		pane.Gap(tgap),
		{Text: tail, W: tw, Role: theme.Playing},
	})
	b = append(b, ' ')
	return string(b)
}

func (m *Model) pinThumb(env *comp.Env, r row) string {
	if lines := m.thumbs.Lines(env, r.art, 2, 1); len(lines) == 1 {
		return lines[0]
	}
	return env.Theme.Paint(theme.TextMuted, "◆ ")
}
