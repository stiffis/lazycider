package tracklist

import (
	"strconv"
	"time"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Kind uint8

const (
	KindSongs Kind = iota
	KindPlaylist
	KindAlbum
	KindArtist
)

const (
	heroPx    = 300
	fullHero  = 24
	smallHero = 12
)

type Model struct {
	rev          uint64
	data         uint64
	route        intent.Route
	kind         Kind
	title        string
	sub          string
	art          music.ArtworkRef
	quality      music.Quality
	tracks       []music.Track
	next         music.PageToken
	total        int
	loaded       bool
	more         bool
	failed       bool
	view         listview.View
	hero         bool
	moved        bool
	restoreIndex *int
	h, w         int
	playing      music.ItemRef
	state        music.State
	thumbs       *pane.Thumbs
	cache        rowCache
	shelves      []music.Shelf
	lines        []line
	ltop         int
	shelfArt     *pane.Thumbs
}

func New(env *comp.Env) *Model { return ForRoute(env, intent.Route{Page: intent.PageSongs}) }

func ForRoute(env *comp.Env, r intent.Route) *Model {
	m := &Model{rev: 1, route: r, thumbs: pane.NewThumbs(1), shelfArt: pane.NewThumbs(shelfThumbs)}
	switch r.Page {
	case intent.PagePlaylist:
		m.kind = KindPlaylist
	case intent.PageAlbum:
		m.kind = KindAlbum
	case intent.PageArtist:
		m.kind = KindArtist
	}
	m.hero = m.container()
	return m
}

func (m *Model) Route() intent.Route { return m.route }

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) bump() { m.rev++ }

func (m *Model) container() bool { return m.kind != KindSongs }

func HeroFor(container bool, h int) (size uint8, rows, art int) {
	if !container {
		return 0, 0, 0
	}
	switch {
	case h >= fullHero:
		a := pane.Clamp(h/4, 4, 9)
		return 2, a + 1, a
	case h >= smallHero:
		return 1, 2, 2
	}
	return 0, 0, 0
}

func (m *Model) heroVisible(h int) bool {
	if h <= 0 {
		return m.container()
	}
	size, _, _ := HeroFor(m.container(), h)
	return size > 0
}

func (m *Model) listRows(h int) int {
	_, hr, _ := HeroFor(m.container(), h)
	return max(0, h-hr-1)
}

func (m *Model) Context() keymap.Context {
	if m.hero && m.heroVisible(m.h) {
		return keymap.CtxHero
	}
	return keymap.CtxList
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	if box.H == m.h && box.W == m.w {
		return
	}
	m.h, m.w = box.H, box.W
	before := m.view
	hero := m.hero
	ltop := m.ltop
	m.view.SetLen(m.entries())
	m.view.SetHeight(m.listRows(box.H))
	if m.hero && !m.heroVisible(box.H) {
		m.hero = false
		m.view.GoTo(0)
	}
	m.followLines(m.listRows(box.H) + 1)
	if m.view != before || m.hero != hero || m.ltop != ltop {
		m.bump()
	}
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindContainerLoaded, event.KindSongsLoaded, event.KindDetailLoaded, event.KindPlaybackChanged, event.KindArtReady}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.ContainerLoaded:
		if m.kind != KindPlaylist || e.Ref != m.route.Ref {
			return comp.Effect{}
		}
		if e.Title != "" {
			m.title = e.Title
		}
		return m.load(env, e.Page.Tracks, e.Page.Next, e.Page.Total, e.Append, e.Err)
	case event.SongsLoaded:
		if m.kind != KindSongs {
			return comp.Effect{}
		}
		return m.load(env, e.Page.Tracks, e.Page.Next, e.Page.Total, e.Append, e.Err)
	case event.DetailLoaded:
		if !m.container() || e.Ref != m.route.Ref {
			return comp.Effect{}
		}
		if e.Err == nil {
			m.title, m.sub, m.art, m.quality = e.Detail.Title, e.Detail.Subtitle, e.Detail.Art, e.Detail.Quality
			if m.kind == KindArtist {
				m.shelves = append(m.shelves[:0:0], e.Detail.Shelves...)
			}
		}
		eff := m.load(env, e.Detail.Tracks, e.Detail.Next, 0, false, e.Err)
		if m.kind == KindArtist && e.Err == nil {
			m.buildLines()
			m.view.SetLen(m.entries())
			m.followLines(m.listRows(m.h) + 1)
			if eff.Intent == nil {
				eff = m.wantShelfArt(env)
			} else if more := m.wantShelfArt(env); more.Intent != nil {
				a, b := eff.Intent.(intent.WantArt), more.Intent.(intent.WantArt)
				eff.Intent = intent.WantArt{Reqs: append(a.Reqs, b.Reqs...)}
			}
		}
		return eff
	case event.PlaybackChanged:
		if e.Changed&(music.FieldTrack|music.FieldState) == 0 {
			return comp.Effect{}
		}
		ref := music.ItemRef{}
		if e.Status.HasTrack {
			ref = e.Status.Track.Ref
		}
		if ref != m.playing || e.Status.State != m.state {
			m.playing, m.state = ref, e.Status.State
			m.bump()
		}
	case event.ArtReady:
		hero, shelf := m.thumbs.Ready(e), m.shelfArt.Ready(e)
		if hero || shelf {
			m.bump()
		}
	}
	return comp.Effect{}
}

func (m *Model) load(env *comp.Env, tracks []music.Track, next music.PageToken, total int, appendPage bool, err error) comp.Effect {
	m.more = false
	m.bump()
	m.data++
	if err != nil {
		m.failed = len(m.tracks) == 0
		return comp.Effect{}
	}
	m.failed = false
	if appendPage {
		m.tracks = append(m.tracks, tracks...)
	} else {
		m.tracks = append(m.tracks[:0:0], tracks...)
	}
	m.next, m.total, m.loaded = next, total, true
	m.view.SetLen(len(m.tracks))
	if m.restoreIndex != nil {
		if !m.moved {
			m.hero = false
			m.view.GoTo(*m.restoreIndex)
			if *m.restoreIndex >= len(m.tracks) && next != "" {
				m.more = true
				return comp.Effect{Intent: intent.LoadMore{Route: m.route, Token: next}}
			}
		}
		m.restoreIndex = nil
	}
	if pane.ArtKey(m.art) == "" && len(m.tracks) > 0 && m.container() {
		m.art = m.tracks[0].Art
	}
	if !m.container() || pane.ArtKey(m.art) == "" {
		return comp.Effect{}
	}
	return pane.Want(m.thumbs.Want(env, []music.ArtworkRef{m.art}, heroPx))
}

func (m *Model) Slots() []image.Slot { return append(m.thumbs.Slots(), m.shelfArt.Slots()...) }

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	switch inv.Action {
	case keymap.ActOpen, keymap.ActRight, keymap.ActPlay:
		return m.play()
	case keymap.ActPlayNext, keymap.ActPlayLater:
		return m.enqueue(inv)
	case keymap.ActCurrent:
		for i := range m.tracks {
			if !m.playing.IsZero() && m.tracks[i].Ref == m.playing {
				m.hero = false
				m.view.GoTo(i)
				m.bump()
				return comp.Outcome{Handled: true}
			}
		}
		return comp.Outcome{}
	}
	if !m.move(inv) {
		return comp.Outcome{}
	}
	m.followLines(m.listRows(m.h) + 1)
	m.moved = true
	m.bump()
	out := comp.Outcome{Handled: true}
	if m.next != "" && !m.more && len(m.tracks)-m.view.Cursor <= max(1, m.view.Height) {
		m.more = true
		out.Intent = intent.LoadMore{Route: m.route, Token: m.next}
	}
	return out
}

func (m *Model) move(inv keymap.Invocation) bool {
	heroOK := m.heroVisible(m.h)
	n := max(1, inv.Count)
	switch inv.Action {
	case keymap.ActUp:
		if heroOK && !m.hero && m.view.Cursor-n < 0 {
			m.hero = true
			m.view.GoTo(0)
			return true
		}
		if m.hero {
			return true
		}
	case keymap.ActDown:
		if m.hero {
			m.hero = false
			if n > 1 {
				m.view.Down(n - 1)
			} else {
				m.view.GoTo(0)
			}
			return true
		}
	case keymap.ActFirst:
		if inv.Count <= 0 && heroOK {
			m.hero = true
			m.view.GoTo(0)
			return true
		}
	}
	if !pane.Motion(&m.view, inv) {
		return false
	}
	m.hero = false
	return true
}

func (m *Model) play() comp.Outcome {
	if m.hero && m.heroVisible(m.h) {
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Play{Req: music.PlayRequest{Container: m.route.Ref}}}}
	}
	i := m.view.Cursor
	if it, ok := m.shelfItem(i); ok && m.kind == KindArtist {
		return pane.OpenOrPlay(it.Ref)
	}
	if i < 0 || i >= len(m.tracks) {
		return comp.Outcome{Handled: true}
	}
	t := m.tracks[i]
	if !t.Playable {
		return comp.Outcome{Handled: true}
	}
	req := music.PlayRequest{Item: t.Ref, Index: i}
	if m.container() {
		req.Container = m.route.Ref
	}
	return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Play{Req: req}}}
}

func (m *Model) enqueue(inv keymap.Invocation) comp.Outcome {
	next := inv.Action == keymap.ActPlayNext
	if m.hero && m.heroVisible(m.h) {
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: []music.ItemRef{m.route.Ref}, Next: next}}}
	}
	i := m.view.Cursor
	if it, ok := m.shelfItem(i); ok && m.kind == KindArtist {
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: []music.ItemRef{it.Ref}, Next: next}}}
	}
	if i < 0 || i >= len(m.tracks) {
		return comp.Outcome{Handled: true}
	}
	end := min(len(m.tracks), i+max(1, inv.Count))
	refs := make([]music.ItemRef, 0, end-i)
	for _, t := range m.tracks[i:end] {
		if t.Playable {
			refs = append(refs, t.Ref)
		}
	}
	if len(refs) == 0 {
		return comp.Outcome{Handled: true}
	}
	return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: refs, Next: next}}}
}

// RestoreSelection follows the paginated playlist until the saved row is available.
func (m *Model) RestoreSelection(title string, index int) {
	m.title = title
	m.restoreIndex = &index
	m.bump()
}

func (m *Model) Cursor() (int, bool) { return m.view.Cursor, m.hero && m.heroVisible(m.h) }

func (m *Model) kindLabel(env *comp.Env) string {
	switch m.kind {
	case KindAlbum:
		return env.Text.T(i18n.ContentKindAlbum)
	case KindArtist:
		return env.Text.T(i18n.ContentKindArtist)
	}
	return env.Text.T(i18n.ContentKindPlaylist)
}

func (m *Model) shownTitle(env *comp.Env) string {
	if m.title != "" {
		return m.title
	}
	switch m.kind {
	case KindAlbum:
		return env.Text.T(i18n.ContentPageAlbum)
	case KindArtist:
		return env.Text.T(i18n.ContentPageArtist)
	case KindPlaylist:
		return env.Text.T(i18n.ContentPagePlaylist)
	}
	return env.Text.T(i18n.ContentPageSongs)
}

func (m *Model) facts(env *comp.Env) string {
	n := m.total
	if n <= 0 {
		n = len(m.tracks)
	}
	if !m.loaded {
		return ""
	}
	var d time.Duration
	for _, t := range m.tracks {
		d += t.Duration
	}
	songs := env.Text.P(i18n.ContentFactsSongs, n)
	if d <= 0 {
		return songs
	}
	mins := int(d / time.Minute)
	if mins >= 60 {
		return pane.Join(songs, env.Text.F(i18n.ContentFactsHours, strconv.Itoa(mins/60), strconv.Itoa(mins%60)))
	}
	return pane.Join(songs, env.Text.F(i18n.ContentFactsMinutes, strconv.Itoa(max(1, mins))))
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, 0, box.H)
	size, hr, a := HeroFor(m.container(), box.H)
	hero := m.hero && size > 0
	if size > 0 {
		out = append(out, m.heroLines(env, box, size, hr, a, hero)...)
	}
	rest := box.H - len(out)
	switch {
	case m.failed:
		retry := pane.Hint(env, m.Context(), keymap.ActRefresh, env.Text.T(i18n.ContentHintRetry))
		out = append(out, pane.Center(env, box.W, rest, []pane.Line{
			{Text: env.Text.T(i18n.ContentStateError), Role: theme.Error},
			{Text: env.Text.T(i18n.ContentStateErrorReason), Role: theme.TextMuted},
			{Text: retry, Role: theme.KeyHint},
		})...)
	case !m.loaded:
		out = m.skeleton(env, box, out, rest)
	case len(m.tracks) == 0:
		hint := pane.Hint(env, keymap.CtxList, keymap.ActSearchForward, env.Text.T(i18n.ContentHintSearchList))
		out = append(out, pane.Center(env, box.W, rest, []pane.Line{
			{Text: env.Text.T(i18n.ContentStateNoSongs), Role: theme.TextMuted},
			{Text: hint, Role: theme.KeyHint},
		})...)
	case m.kind == KindArtist:
		out = m.artistBody(env, box, out, rest, hero)
	default:
		out = m.table(env, box, out, rest, hero)
	}
	return pane.Fill(out, box.H, box.W)
}

func (m *Model) skeleton(env *comp.Env, box comp.Box, out []string, rest int) []string {
	if rest <= 0 {
		return out
	}
	c := m.columns(env, box.W)
	out = append(out, m.header(env, box.W, c))
	for i := 1; i < rest && i <= 3; i++ {
		bar := pane.Spaces(c.NW) + "  " + repeat("─", c.TI/2)
		out = append(out, pane.Row(env, box.W, pane.CurNone, "", theme.Text, pane.Seg{Text: bar, W: box.W - 2, Role: theme.TextDisabled}))
	}
	return out
}

func repeat(s string, n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		b = append(b, s...)
	}
	return string(b)
}

func (m *Model) heroText(env *comp.Env) []pane.Line {
	lines := []pane.Line{
		{Text: m.kindLabel(env), Role: theme.TextMuted},
		{Text: m.shownTitle(env), Role: theme.TextStrong},
	}
	if m.sub != "" {
		lines = append(lines, pane.Line{Text: m.sub, Role: theme.TextMuted})
	}
	if f := m.facts(env); f != "" {
		lines = append(lines, pane.Line{Text: f, Role: theme.TextMuted})
	}
	return lines
}

func (m *Model) button(env *comp.Env, selected bool) (string, int) {
	label := env.Text.T(i18n.ContentHeroPlay)
	if selected {
		inner := " ▶ " + label + " "
		return env.Theme.Paint(theme.Accent, "▐") + env.Theme.Paint(theme.OnAccent, inner) + env.Theme.Paint(theme.Accent, "▌"), text.Width(inner) + 2
	}
	s := "( ▶ " + label + " )"
	return env.Theme.Paint(theme.Accent, s), text.Width(s)
}

func (m *Model) hints(env *comp.Env) string {
	return pane.Join(
		pane.Hint(env, keymap.CtxHero, keymap.ActRight, env.Text.T(i18n.ContentHintPlay)),
		pane.Hint(env, keymap.CtxHero, keymap.ActPlayNext, env.Text.T(i18n.ContentHintNext)),
		pane.Hint(env, keymap.CtxHero, keymap.ActPlayLater, env.Text.T(i18n.ContentHintLater)),
	)
}

func (m *Model) orBlank(lines []string, w, h int) []string {
	if w > 0 && len(lines) == h {
		return lines
	}
	blank := pane.Blank(w)
	out := make([]string, h)
	for i := range out {
		out[i] = blank
	}
	return out
}

func (m *Model) heroLines(env *comp.Env, box comp.Box, size uint8, hr, a int, selected bool) []string {
	if box.W < 16 {
		return pane.Fill(nil, hr, box.W)
	}
	aw, ah := 2*a, a
	if size == 1 {
		aw, ah = 4, 2
	}
	art := m.thumbs.Lines(env, m.art, aw, ah)
	k := heroKey{w: box.W, h: box.H, env: env.Rev, data: m.data, selected: selected, art: m.thumbs.Gen()}
	if m.cache.hero != nil && m.cache.heroKey == k {
		return m.cache.hero
	}
	var lines []string
	if size == 2 {
		lines = m.fullHero(env, box, nil, a, selected, art)
	} else {
		lines = m.compactHero(env, box, nil, selected, art)
	}
	m.cache.heroKey, m.cache.hero = k, lines
	return lines
}

func (m *Model) fullHero(env *comp.Env, box comp.Box, out []string, a int, selected bool, art []string) []string {
	aw := 2 * a
	if box.W < aw+12 {
		aw = 0
	}
	art = m.orBlank(art, aw, a)
	tw := max(0, box.W-aw-5)
	info := m.heroText(env)
	block := len(info) + 2
	start := max(0, (a-block)/2)
	btn, bw := m.button(env, selected)
	hint := m.hints(env)
	for i := 0; i < a; i++ {
		var b []byte
		b = append(b, ' ')
		if aw > 0 {
			b = append(b, art[i]...)
			b = append(b, "   "...)
		}
		j := i - start
		switch {
		case j >= 0 && j < len(info):
			b = env.Theme.AppendPaint(b, info[j].Role, text.Pad(info[j].Text, tw))
		case j == len(info)+1 && tw > 0:
			if bw <= tw {
				b = append(b, btn...)
				rest := tw - bw
				if hint != "" && rest > 3 {
					b = append(b, "   "...)
					b = env.Theme.AppendPaint(b, theme.KeyHint, text.Pad(hint, rest-3))
				} else {
					b = append(b, pane.Spaces(rest)...)
				}
			} else {
				b = append(b, text.Pad("", tw)...)
			}
		default:
			b = append(b, text.Pad("", tw)...)
		}
		b = append(b, ' ')
		if aw == 0 {
			b = append(b, "   "...)
		}
		out = append(out, string(b))
	}
	return append(out, pane.Blank(box.W))
}

func (m *Model) compactHero(env *comp.Env, box comp.Box, out []string, selected bool, art []string) []string {
	aw := 4
	if box.W < 30 {
		aw = 0
	}
	art = m.orBlank(art, aw, 2)
	tw := max(0, box.W-aw-4)
	if aw == 0 {
		tw = max(0, box.W-2)
	}
	top := m.shownTitle(env) + " · " + m.kindLabelTitle(env)
	for i := 0; i < 2; i++ {
		var b []byte
		b = append(b, ' ')
		if aw > 0 {
			b = append(b, art[i]...)
			b = append(b, "  "...)
		}
		if i == 0 {
			b = env.Theme.AppendPaint(b, theme.TextStrong, text.Pad(top, tw))
		} else {
			btn, bw := m.button(env, selected)
			if bw <= tw {
				b = append(b, btn...)
				rest := tw - bw
				if f := m.facts(env); f != "" && rest > 2 {
					b = append(b, "  "...)
					b = env.Theme.AppendPaint(b, theme.TextMuted, text.Pad(f, rest-2))
				} else {
					b = append(b, pane.Spaces(rest)...)
				}
			} else {
				b = append(b, text.Pad("", tw)...)
			}
		}
		b = append(b, ' ')
		out = append(out, string(b))
	}
	return out
}

func (m *Model) kindLabelTitle(env *comp.Env) string {
	switch m.kind {
	case KindAlbum:
		return env.Text.T(i18n.ContentItemAlbum)
	case KindArtist:
		return env.Text.T(i18n.ContentItemArtist)
	}
	return env.Text.T(i18n.ContentItemPlaylist)
}

func (m *Model) Selection() *listview.View {
	if m.hero && m.heroVisible(m.h) {
		return nil
	}
	return &m.view
}

func (m *Model) Touch() { m.bump() }

func (m *Model) LeaveHero() {
	if m.hero {
		m.hero = false
		m.bump()
	}
}

func (m *Model) entry(i int) (music.ItemRef, string, string) {
	if i < len(m.tracks) {
		t := m.tracks[i]
		return t.Ref, t.Title, t.Artist
	}
	if it, ok := m.shelfItem(i); ok {
		return it.Ref, it.Title, it.Subtitle
	}
	return music.ItemRef{}, "", ""
}

func (m *Model) Refs(lo, hi int) []music.ItemRef {
	lo, hi = max(0, lo), min(hi, m.entries()-1)
	refs := make([]music.ItemRef, 0, max(0, hi-lo+1))
	for i := lo; i <= hi; i++ {
		if ref, _, _ := m.entry(i); !ref.IsZero() {
			refs = append(refs, ref)
		}
	}
	return refs
}

func (m *Model) Labels(lo, hi int) []string {
	lo, hi = max(0, lo), min(hi, m.entries()-1)
	out := make([]string, 0, max(0, hi-lo+1))
	for i := lo; i <= hi; i++ {
		if ref, title, artist := m.entry(i); !ref.IsZero() {
			out = append(out, pane.Label(title, artist))
		}
	}
	return out
}
