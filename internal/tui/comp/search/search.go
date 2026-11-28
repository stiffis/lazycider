package search

import (
	"strconv"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Section uint8

const (
	SecSongs Section = iota
	SecArtists
	SecAlbums
	SecPlaylists
	SecCount
)

const (
	SplitMinBody = 16
	PreviewCap   = 32
)

type state uint8

const (
	stateIdle state = iota
	stateSearching
	stateLoaded
	stateFailed
)

type row struct {
	header bool
	sec    Section
	n      int
	item   music.Item
	song   music.Track
}

type preview struct {
	ref    music.ItemRef
	detail music.Detail
	used   uint64
}

type Model struct {
	rev      uint64
	query    string
	st       state
	res      music.SearchResults
	closed   [SecCount]bool
	rows     []row
	headers  []int
	view     listview.View
	h        int
	previews []preview
	tick     uint64
	asked    music.ItemRef
}

func New(env *comp.Env) *Model { return ForRoute(env, intent.Route{Page: intent.PageSearch}) }

func ForRoute(env *comp.Env, r intent.Route) *Model {
	m := &Model{rev: 1, query: r.Query}
	if r.Query != "" {
		m.st = stateSearching
	}
	return m
}

func (m *Model) Route() intent.Route { return intent.Route{Page: intent.PageSearch, Query: m.query} }

func (m *Model) Query() string { return m.query }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Context() keymap.Context { return keymap.CtxTree }

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindSearchStarted, event.KindSearchLoaded, event.KindPreviewLoaded}
}

func split(h int) (results, detail int) {
	if h < SplitMinBody {
		return h, 0
	}
	r := (h*55 + 99) / 100
	return r, h - r
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	if box.H == m.h {
		return
	}
	m.h = box.H
	before := m.view
	r, _ := split(box.H)
	m.view.SetHeight(r)
	if m.view != before {
		m.rev++
	}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.SearchStarted:
		m.query, m.st = e.Query, stateSearching
		m.res = music.SearchResults{}
		m.previews, m.asked = m.previews[:0], music.ItemRef{}
		m.view.GoTo(0)
		m.rebuild()
		m.rev++
	case event.SearchLoaded:
		if e.Query != m.query && m.query != "" {
			return comp.Effect{}
		}
		m.query = e.Query
		if e.Err != nil {
			m.st = stateFailed
			m.res = music.SearchResults{}
		} else {
			m.st, m.res = stateLoaded, e.Results
		}
		m.view.Cursor = 0
		m.rebuild()
		m.rev++
		return m.ask()
	case event.PreviewLoaded:
		if e.Err != nil || e.Ref.IsZero() {
			return comp.Effect{}
		}
		m.store(e.Ref, e.Detail)
		if cur, ok := m.cur(); ok && cur.ref() == e.Ref {
			m.rev++
		}
	}
	return comp.Effect{}
}

func (r row) ref() music.ItemRef {
	if r.header {
		return music.ItemRef{}
	}
	if r.sec == SecSongs {
		return r.song.Ref
	}
	return r.item.Ref
}

func (m *Model) rebuild() {
	key, had := m.cur()
	m.rows, m.headers = m.rows[:0], m.headers[:0]
	add := func(s Section, n int, item func(i int) row) {
		if n == 0 {
			return
		}
		m.headers = append(m.headers, len(m.rows))
		m.rows = append(m.rows, row{header: true, sec: s, n: n})
		if m.closed[s] {
			return
		}
		for i := 0; i < n; i++ {
			r := item(i)
			r.sec, r.n = s, i+1
			m.rows = append(m.rows, r)
		}
	}
	add(SecSongs, len(m.res.Songs), func(i int) row { return row{song: m.res.Songs[i]} })
	add(SecArtists, len(m.res.Artists), func(i int) row { return row{item: m.res.Artists[i]} })
	add(SecAlbums, len(m.res.Albums), func(i int) row { return row{item: m.res.Albums[i]} })
	add(SecPlaylists, len(m.res.Playlists), func(i int) row { return row{item: m.res.Playlists[i]} })
	m.view.SetLen(len(m.rows))
	if !had {
		return
	}
	at := -1
	for i := range m.rows {
		r := m.rows[i]
		if r.sec != key.sec {
			continue
		}
		if r.header && at < 0 {
			at = i
		}
		if r.header == key.header && r.ref() == key.ref() && r.n == key.n {
			at = i
			break
		}
	}
	if at >= 0 {
		m.view.GoTo(at)
	}
}

func (m *Model) cur() (row, bool) {
	if c := m.view.Cursor; c >= 0 && c < len(m.rows) {
		return m.rows[c], true
	}
	return row{}, false
}

func (m *Model) find(ref music.ItemRef) int {
	for i := range m.previews {
		if m.previews[i].ref == ref {
			return i
		}
	}
	return -1
}

func (m *Model) store(ref music.ItemRef, d music.Detail) {
	m.tick++
	if i := m.find(ref); i >= 0 {
		m.previews[i] = preview{ref: ref, detail: d, used: m.tick}
		return
	}
	if len(m.previews) < PreviewCap {
		m.previews = append(m.previews, preview{ref: ref, detail: d, used: m.tick})
		return
	}
	old := 0
	for i := range m.previews {
		if m.previews[i].used < m.previews[old].used {
			old = i
		}
	}
	m.previews[old] = preview{ref: ref, detail: d, used: m.tick}
}

func (m *Model) ask() comp.Effect {
	r, ok := m.cur()
	if !ok || r.header || r.sec == SecSongs || m.h < SplitMinBody {
		return comp.Effect{}
	}
	ref := r.ref()
	if ref.IsZero() || m.find(ref) >= 0 || ref == m.asked {
		return comp.Effect{}
	}
	m.asked = ref
	return comp.Effect{Intent: intent.Preview{Ref: ref}}
}

func (m *Model) fold(s Section, closed bool) {
	if m.closed[s] == closed {
		return
	}
	m.closed[s] = closed
	m.rebuild()
}

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	r, ok := m.cur()
	handled := comp.Outcome{Handled: true}
	switch inv.Action {
	case keymap.ActFoldToggle:
		if ok {
			m.fold(r.sec, !m.closed[r.sec])
		}
	case keymap.ActFoldOpen:
		if ok {
			m.fold(r.sec, false)
		}
	case keymap.ActFoldClose:
		if ok {
			m.fold(r.sec, true)
		}
	case keymap.ActFoldOpenAll, keymap.ActFoldCloseAll:
		for s := range m.closed {
			m.closed[s] = inv.Action == keymap.ActFoldCloseAll
		}
		m.rebuild()
	case keymap.ActFoldNext, keymap.ActSectionNext:
		m.view.GoTo(listview.NextHeader(m.headers, m.view.Cursor, inv.Count))
	case keymap.ActFoldPrev, keymap.ActSectionPrev:
		m.view.GoTo(listview.PrevHeader(m.headers, m.view.Cursor, inv.Count))
	case keymap.ActOpen, keymap.ActRight, keymap.ActPlay:
		if !ok {
			return handled
		}
		if r.header {
			if inv.Action == keymap.ActRight {
				m.fold(r.sec, false)
			} else {
				m.fold(r.sec, !m.closed[r.sec])
			}
			break
		}
		if r.sec == SecSongs {
			if !r.song.Playable {
				return handled
			}
			return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Play{Req: music.PlayRequest{Item: r.song.Ref}}}}
		}
		return pane.OpenOrPlay(r.item.Ref)
	case keymap.ActPreview:
		if !ok || r.header || r.sec == SecSongs {
			return handled
		}
		m.asked = music.ItemRef{}
		return comp.Outcome{Handled: true, Effect: m.ask()}
	case keymap.ActLeft:
		if !ok || r.header {
			return comp.Outcome{}
		}
		m.fold(r.sec, true)
	case keymap.ActPlayNext, keymap.ActPlayLater:
		if !ok || r.header {
			return handled
		}
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: []music.ItemRef{r.ref()}, Next: inv.Action == keymap.ActPlayNext}}}
	default:
		if !pane.Motion(&m.view, inv) {
			return comp.Outcome{}
		}
		m.rev++
		return comp.Outcome{Handled: true, Effect: m.ask()}
	}
	m.rev++
	return comp.Outcome{Handled: true, Effect: m.ask()}
}

func (m *Model) Cursor() int { return m.view.Cursor }

func (m *Model) Folded(s Section) bool { return m.closed[s] }

func sectionTitle(s Section) i18n.Key {
	switch s {
	case SecSongs:
		return i18n.ContentPageSongs
	case SecArtists:
		return i18n.ContentPageArtists
	case SecAlbums:
		return i18n.ContentPageAlbums
	}
	return i18n.ContentSectionPlaylists
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	rh, dh := split(box.H)
	out := make([]string, 0, box.H)
	switch {
	case m.st == stateIdle:
		hint := pane.Hint(env, keymap.CtxTree, keymap.ActCatalogSearch, env.Text.T(i18n.ContentHintSearchCatalog))
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.T(i18n.ContentSearchEmpty), Role: theme.TextMuted}, {Text: hint, Role: theme.KeyHint}})
	case m.st == stateSearching:
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.F(i18n.ContentSearchSearching, m.query), Role: theme.TextMuted}})
	case m.st == stateFailed:
		retry := pane.Hint(env, keymap.CtxTree, keymap.ActRefresh, env.Text.T(i18n.ContentHintRetry))
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.T(i18n.ContentStateError), Role: theme.Error}, {Text: env.Text.T(i18n.ContentStateErrorReason), Role: theme.TextMuted}, {Text: retry, Role: theme.KeyHint}})
	case len(m.rows) == 0:
		hint := pane.Hint(env, keymap.CtxList, keymap.ActSearchForward, env.Text.T(i18n.ContentHintSearchList))
		return pane.Center(env, box.W, box.H, []pane.Line{{Text: env.Text.F(i18n.ContentSearchNoResults, m.query), Role: theme.TextMuted}, {Text: hint, Role: theme.KeyHint}})
	}
	v := pane.Sized(m.view, len(m.rows), rh)
	from, to := v.Visible()
	nw := 2
	for _, h := range m.headers {
		nw = max(nw, pane.Digits(m.rows[h].n))
	}
	for i := from; i < to; i++ {
		out = append(out, m.line(env, box.W, nw, m.rows[i], pane.CursorFor(box, i == v.Cursor)))
	}
	out = pane.Fill(out, rh, box.W)
	if dh > 0 {
		out = append(out, m.detail(env, box.W, dh)...)
	}
	return pane.Fill(out, box.H, box.W)
}

func (m *Model) line(env *comp.Env, w, nw int, r row, cur pane.Cur) string {
	if r.header {
		glyph := "▾ "
		if m.closed[r.sec] {
			glyph = "▸ "
		}
		label := glyph + env.Text.T(sectionTitle(r.sec))
		if cur != pane.CurNone {
			return pane.Styled(env, w, cur, pane.Body(max(0, w-2), []pane.Seg{{Text: label, W: max(0, w-2-len(strconv.Itoa(r.n))-1)}, pane.Gap(1), {Text: strconv.Itoa(r.n), W: len(strconv.Itoa(r.n)), Right: true}}))
		}
		return pane.LeftRight(env, w, label, theme.SectionHeader, strconv.Itoa(r.n), theme.TextMuted)
	}
	mark := ""
	if r.ref().Origin == music.OriginLibrary {
		mark = "♥"
	}
	title, second, third := r.item.Title, r.item.Subtitle, ""
	titleRole := theme.Text
	if r.sec == SecSongs {
		title, second, third = r.song.Title, r.song.Artist, pane.Dur(r.song.Duration)
		if !r.song.Playable {
			titleRole = theme.TextDisabled
		}
	}
	body := max(0, w-2)
	fixed := 2 + nw + 2
	tw := 7
	avail := max(0, body-fixed-tw)
	sw := 0
	if avail >= 24 {
		sw = min(avail*40/100, 30)
	}
	ti := max(0, avail-sw)
	segs := []pane.Seg{
		pane.Gap(2),
		{Text: strconv.Itoa(r.n), W: nw, Role: theme.TextMuted, Right: true},
		pane.Gap(2),
		{Text: title, W: ti, Role: titleRole},
		{Text: second, W: sw, Role: theme.TextMuted},
		{Text: third, W: tw, Role: theme.TextMuted, Right: true},
	}
	return pane.Row(env, w, cur, mark, theme.Accent, segs...)
}

func kindLabel(env *comp.Env, k music.Kind) string {
	switch k {
	case music.KindAlbum:
		return env.Text.T(i18n.ContentItemAlbum)
	case music.KindArtist:
		return env.Text.T(i18n.ContentItemArtist)
	case music.KindPlaylist:
		return env.Text.T(i18n.ContentItemPlaylist)
	case music.KindStation:
		return env.Text.T(i18n.ContentItemStation)
	}
	return env.Text.T(i18n.ContentItemSong)
}

func heroLabel(env *comp.Env, k music.Kind) string {
	switch k {
	case music.KindAlbum:
		return env.Text.T(i18n.ContentKindAlbum)
	case music.KindArtist:
		return env.Text.T(i18n.ContentKindArtist)
	case music.KindPlaylist:
		return env.Text.T(i18n.ContentKindPlaylist)
	}
	return kindLabel(env, k)
}

func (m *Model) detail(env *comp.Env, w, h int) []string {
	out := make([]string, 0, h)
	r, ok := m.cur()
	if !ok || r.header {
		return pane.Fill(out, h, w)
	}
	title := r.item.Title
	if r.sec == SecSongs {
		title = r.song.Title
	}
	out = append(out, rule(env, w, title+" · "+kindLabel(env, r.ref().Kind)))
	if r.sec == SecSongs {
		for _, l := range []pane.Line{{Text: r.song.Title, Role: theme.TextStrong}, {Text: pane.Join(r.song.Artist, r.song.Album), Role: theme.TextMuted}, {Text: pane.Dur(r.song.Duration), Role: theme.TextMuted}} {
			out = append(out, pane.LeftRight(env, w, l.Text, l.Role, "", theme.Text))
		}
		return pane.Fill(out, h, w)
	}
	i := m.find(r.ref())
	if i < 0 {
		out = append(out, pane.Center(env, w, h-1, []pane.Line{{Text: env.Text.T(i18n.ContentSearchPreviewLoading), Role: theme.TextMuted}})...)
		return out
	}
	d := m.previews[i].detail
	out = append(out,
		pane.LeftRight(env, w, heroLabel(env, r.ref().Kind), theme.TextMuted, "", theme.Text),
		pane.LeftRight(env, w, d.Title, theme.TextStrong, "", theme.Text),
	)
	if d.Subtitle != "" {
		out = append(out, pane.LeftRight(env, w, d.Subtitle, theme.TextMuted, "", theme.Text))
	}
	if len(d.Tracks) > 0 {
		out = append(out, pane.LeftRight(env, w, env.Text.P(i18n.ContentFactsSongs, len(d.Tracks)), theme.TextMuted, "", theme.Text), pane.Blank(w))
		nw := max(2, pane.Digits(len(d.Tracks)))
		for j, t := range d.Tracks {
			if len(out) >= h {
				break
			}
			out = append(out, pane.Row(env, w, pane.CurNone, "", theme.Text,
				pane.Seg{Text: strconv.Itoa(j + 1), W: nw, Role: theme.TextMuted, Right: true},
				pane.Gap(2),
				pane.Seg{Text: t.Title, W: max(0, w-2-nw-2-7), Role: theme.Text},
				pane.Seg{Text: pane.Dur(t.Duration), W: 7, Role: theme.TextMuted, Right: true},
			))
		}
	}
	return pane.Fill(out, h, w)
}

func rule(env *comp.Env, w int, label string) string {
	if w < 8 {
		return env.Theme.Paint(theme.Divider, pane.Repeat("─", w))
	}
	head := pane.Repeat("─", 2) + " "
	l := pane.Cell(label, min(w-6, pane.Width(label)), false)
	tail := w - 3 - pane.Width(l) - 1
	return env.Theme.Paint(theme.Divider, head) + env.Theme.Paint(theme.TextStrong, l) + env.Theme.Paint(theme.Divider, " "+pane.Repeat("─", tail))
}

var _ comp.Subscriber = (*Model)(nil)
var _ comp.Actor = (*Model)(nil)
var _ comp.Resizer = (*Model)(nil)
