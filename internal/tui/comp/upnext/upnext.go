package upnext

import (
	"strconv"
	"time"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Tab uint8

const (
	TabQueue Tab = iota
	TabHistory
)

const (
	HistoryCap   = 100
	TwoRowMinW   = 26
	TwoRowMinH   = 12
	CountMinW    = 30
	thumbPx      = 64
	thumbCap     = 16
	durationCell = 7
)

type played struct {
	track music.Track
	at    time.Time
}

type Model struct {
	rev       uint64
	tab       Tab
	caps      caps.Set
	queue     music.Queue
	hasQueue  bool
	autoplay  bool
	connected bool
	ever      bool
	ring      []played
	views     [2]listview.View
	keys      [2]string
	moved     [2]bool
	playing   music.Track
	w, h      int
	thumbs    *pane.Thumbs
	current   music.ItemRef
}

func New(env *comp.Env) *Model {
	return &Model{rev: 1, caps: env.Caps, connected: true, thumbs: pane.NewThumbs(thumbCap)}
}

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Tab() Tab { return m.tab }

func (m *Model) Context() keymap.Context {
	if m.tab == TabHistory {
		return keymap.CtxHistory
	}
	return keymap.CtxQueue
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindQueueChanged, event.KindPlaybackChanged, event.KindTrackChanged, event.KindCapsChanged, event.KindConnectionChanged, event.KindArtReady}
}

func RowsPerItem(w, h int) int {
	if w >= TwoRowMinW && h-1 >= TwoRowMinH {
		return 2
	}
	return 1
}

func (m *Model) per() int { return RowsPerItem(m.w, m.h) }

func (m *Model) bodyItems() int { return max(0, m.h-1) / m.per() }

func (m *Model) items(t Tab) []music.Track {
	if t == TabQueue {
		return m.queue.Upcoming()
	}
	if m.caps.Has(caps.QueueHistory) && m.hasQueue {
		h := m.queue.History()
		out := make([]music.Track, len(h))
		for i := range h {
			out[len(h)-1-i] = h[i]
		}
		return out
	}
	out := make([]music.Track, len(m.ring))
	for i := range m.ring {
		out[len(m.ring)-1-i] = m.ring[i].track
	}
	return out
}

func (m *Model) playedAt(ref music.ItemRef) (time.Time, bool) {
	for i := len(m.ring) - 1; i >= 0; i-- {
		if m.ring[i].track.Ref == ref {
			return m.ring[i].at, true
		}
	}
	return time.Time{}, false
}

func (m *Model) Resize(env *comp.Env, box comp.Box) {
	if box.W == m.w && box.H == m.h {
		return
	}
	m.w, m.h = box.W, box.H
	changed := false
	for t := range m.views {
		before := m.views[t]
		m.views[t].SetHeight(m.bodyItems())
		changed = changed || before != m.views[t]
	}
	if changed {
		m.rev++
	}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.QueueChanged:
		if m.hasQueue && e.Queue.Hash == m.queue.Hash && e.Queue.Hash != 0 && len(e.Queue.Items) == len(m.queue.Items) {
			return comp.Effect{}
		}
		m.queue, m.hasQueue = e.Queue, true
		m.relink()
		m.rev++
		return m.wantArt(env)
	case event.PlaybackChanged:
		changed := false
		if e.Changed&music.FieldAutoplay != 0 && e.Status.Autoplay != m.autoplay {
			m.autoplay, changed = e.Status.Autoplay, true
		}
		if e.Changed&music.FieldTrack != 0 && e.Status.HasTrack && e.Status.Track.Ref != m.current {
			m.remember(env)
			m.current, m.playing = e.Status.Track.Ref, e.Status.Track
			changed = true
		}
		if changed {
			m.rev++
		}
	case event.TrackChanged:
		if !e.To.IsZero() && e.To != m.current {
			m.remember(env)
			m.current, m.playing = e.To, e.Track
			if m.playing.Ref.IsZero() {
				m.playing.Ref = e.To
			}
			m.rev++
		}
	case event.CapsChanged:
		if e.Caps != m.caps {
			m.caps = e.Caps
			m.relink()
			m.rev++
		}
	case event.ConnectionChanged:
		if e.Health.Connected != m.connected || e.Health.EverConnected != m.ever {
			m.connected, m.ever = e.Health.Connected, e.Health.EverConnected
			m.rev++
		}
	case event.ArtReady:
		if m.thumbs.Ready(e) {
			m.rev++
		}
	}
	return comp.Effect{}
}

func (m *Model) remember(env *comp.Env) {
	t := m.playing
	if t.Ref.IsZero() {
		return
	}
	if t.Title == "" {
		for i := range m.queue.Items {
			if m.queue.Items[i].Ref == t.Ref {
				t = m.queue.Items[i]
				break
			}
		}
	}
	if len(m.ring) == HistoryCap {
		copy(m.ring, m.ring[1:])
		m.ring = m.ring[:HistoryCap-1]
	}
	m.ring = append(m.ring, played{track: t, at: env.Clock.Now()})
	m.relinkTab(TabHistory)
}

func (m *Model) relink() {
	m.relinkTab(TabQueue)
	m.relinkTab(TabHistory)
}

func (m *Model) relinkTab(t Tab) {
	items := m.items(t)
	v := &m.views[t]
	offset := v.Top - v.Cursor
	v.SetLen(len(items))
	if k := m.keys[t]; k != "" && m.moved[t] {
		for i := range items {
			if items[i].Ref.ID == k {
				v.Cursor, v.Top = i, i+offset
				v.GoTo(i)
				break
			}
		}
	}
	m.keep(t)
}

func (m *Model) keep(t Tab) {
	items := m.items(t)
	m.keys[t] = ""
	if c := m.views[t].Cursor; c >= 0 && c < len(items) {
		m.keys[t] = items[c].Ref.ID
	}
}

func (m *Model) wantArt(env *comp.Env) comp.Effect {
	if m.per() < 2 {
		return comp.Effect{}
	}
	items := m.items(m.tab)
	from, to := m.views[m.tab].Visible()
	var refs []music.ArtworkRef
	for i := max(0, from); i < min(to, len(items)); i++ {
		refs = append(refs, items[i].Art)
	}
	return pane.Want(m.thumbs.Want(env, refs, thumbPx))
}

func (m *Model) Slots() []image.Slot { return m.thumbs.Slots() }

func (m *Model) queueIndex(cursor int) int {
	if m.tab != TabQueue {
		return -1
	}
	return m.queue.Current + 1 + cursor
}

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	items := m.items(m.tab)
	v := &m.views[m.tab]
	switch inv.Action {
	case keymap.ActTabNext, keymap.ActTabPrev:
		if inv.Count > 0 {
			m.tab = Tab((inv.Count - 1) % 2)
		} else {
			m.tab ^= 1
		}
		m.rev++
		return comp.Outcome{Handled: true, Effect: m.wantArt(env)}
	case keymap.ActOpen, keymap.ActRight, keymap.ActPlay:
		c := v.Cursor
		if c < 0 || c >= len(items) {
			return comp.Outcome{Handled: true}
		}
		req := music.PlayRequest{Item: items[c].Ref, Index: m.queueIndex(c)}
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Play{Req: req}}}
	case keymap.ActRemove:
		c := v.Cursor
		if m.tab != TabQueue || !m.caps.Has(caps.QueueEdit) || c < 0 || c >= len(items) {
			return comp.Outcome{Handled: true}
		}
		n := min(inv.N(), len(items)-c)
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.QueueEdit{Op: intent.OpQueueRemove, From: m.queueIndex(c), N: n}}}
	case keymap.ActExchangeDown, keymap.ActExchangeUp:
		return m.exchange(inv)
	case keymap.ActPlayNext, keymap.ActPlayLater:
		c := v.Cursor
		if c < 0 || c >= len(items) {
			return comp.Outcome{Handled: true}
		}
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Enqueue{Refs: []music.ItemRef{items[c].Ref}, Next: inv.Action == keymap.ActPlayNext}}}
	}
	if !pane.Motion(v, inv) {
		return comp.Outcome{}
	}
	m.moved[m.tab] = true
	m.keep(m.tab)
	m.rev++
	return comp.Outcome{Handled: true, Effect: m.wantArt(env)}
}

func (m *Model) Cursor() (int, string) { return m.views[m.tab].Cursor, m.keys[m.tab] }

func (m *Model) Top() int { return m.views[m.tab].Top }

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, 0, box.H)
	out = append(out, m.header(env, box))
	body := box.H - 1
	if body <= 0 {
		return out
	}
	items := m.items(m.tab)
	switch {
	case !m.connected && !m.hasQueue:
		out = append(out, pane.Center(env, box.W, body, []pane.Line{{Text: env.Text.T(i18n.ContentUpNextNotConnected), Role: theme.TextMuted}})...)
	case m.tab == TabQueue && !m.caps.Has(caps.Queue):
		out = append(out, pane.Center(env, box.W, body, []pane.Line{
			{Text: env.Text.T(i18n.ContentUpNextNoQueue), Role: theme.TextMuted},
			{Text: env.Text.F(i18n.ContentUpNextHistoryLocal, "MPRIS"), Role: theme.TextMuted},
			{Text: pane.Hint(env, keymap.CtxQueue, keymap.ActTabNext, env.Text.T(i18n.ContentHintHistory)), Role: theme.KeyHint},
		})...)
	case len(items) == 0 && m.tab == TabQueue:
		lines := []pane.Line{{Text: env.Text.T(i18n.ContentUpNextNothing), Role: theme.TextMuted}}
		if m.caps.Has(caps.Enqueue) {
			if hint := pane.Join(pane.Hint(env, keymap.CtxList, keymap.ActPlayNext, env.Text.T(i18n.ContentHintPlayNext)), pane.Hint(env, keymap.CtxList, keymap.ActPlayLater, env.Text.T(i18n.ContentHintPlayLater))); hint != "" {
				lines = append(lines, pane.Line{}, pane.Line{Text: hint, Role: theme.KeyHint})
			}
		}
		if m.autoplay && m.caps.Has(caps.Autoplay) {
			lines = append(lines, pane.Line{}, pane.Line{Text: env.Text.T(i18n.ContentUpNextAutoplayContinues), Role: theme.TextMuted}, pane.Line{Text: env.Text.T(i18n.ContentUpNextAutoplaySimilar), Role: theme.TextMuted})
		}
		out = append(out, pane.Center(env, box.W, body, lines)...)
	case len(items) == 0:
		out = append(out, pane.Center(env, box.W, body, []pane.Line{{Text: env.Text.T(i18n.ContentUpNextHistoryEmpty), Role: theme.TextMuted}})...)
	default:
		out = m.list(env, box, out, items, body)
	}
	return pane.Fill(out, box.H, box.W)
}

func (m *Model) list(env *comp.Env, box comp.Box, out []string, items []music.Track, body int) []string {
	per := RowsPerItem(box.W, box.H)
	v := pane.Sized(m.views[m.tab], len(items), body/per)
	from, to := v.Visible()
	for i := from; i < to; i++ {
		cur := pane.RowCursor(box, &v, i)
		t := items[i]
		right := pane.Dur(t.Duration)
		if m.tab == TabHistory {
			right = m.ago(env, t.Ref)
		}
		if per == 1 {
			out = append(out, m.oneRow(env, box.W, cur, t, right))
			continue
		}
		thumb := m.thumbs.Lines(env, t.Art, 4, 2)
		out = append(out, m.twoRow(env, box.W, cur, thumb, 0, t.Title, "", theme.Text), m.twoRow(env, box.W, cur, thumb, 1, t.Artist, right, theme.TextMuted))
	}
	if m.tab == TabQueue && m.autoplay && m.caps.Has(caps.Autoplay) && to == len(items) && len(out) < box.H {
		out = append(out, pane.LeftRight(env, box.W, env.Text.T(i18n.ContentUpNextThenSimilar), theme.TextMuted, "", theme.Text))
	}
	return out
}

func (m *Model) ago(env *comp.Env, ref music.ItemRef) string {
	at, ok := m.playedAt(ref)
	if !ok {
		return ""
	}
	d := env.Clock.Now().Sub(at)
	switch {
	case d < time.Minute:
		return env.Text.T(i18n.ContentAgoNow)
	case d < time.Hour:
		return env.Text.F(i18n.ContentAgoMinutes, strconv.Itoa(int(d/time.Minute)))
	}
	return env.Text.F(i18n.ContentAgoHours, strconv.Itoa(int(d/time.Hour)))
}

func (m *Model) oneRow(env *comp.Env, w int, cur pane.Cur, t music.Track, right string) string {
	label := t.Title
	if t.Artist != "" {
		label = t.Title + " · " + t.Artist
	}
	rw := 0
	if right != "" {
		rw = min(durationCell, pane.Width(right)+1)
	}
	return pane.Row(env, w, cur, "", theme.Text, pane.Seg{Text: label, W: max(0, w-2-rw), Role: theme.Text}, pane.Seg{Text: right, W: rw, Role: theme.TextMuted, Right: true})
}

func (m *Model) twoRow(env *comp.Env, w int, cur pane.Cur, thumb []string, line int, label, right string, role theme.Role) string {
	if w < 10 {
		return m.oneRow(env, w, cur, music.Track{Title: label}, right)
	}
	rw := 0
	if right != "" {
		rw = min(10, pane.Width(right)+1)
	}
	segs := []pane.Seg{{Text: label, W: max(0, w-2-5-rw), Role: role}, {Text: right, W: rw, Role: theme.TextMuted, Right: true}}
	if cur != pane.CurNone {
		return pane.Styled(env, w, cur, "     "+pane.Body(max(0, w-7), segs))
	}
	var b []byte
	b = append(b, ' ')
	switch {
	case len(thumb) == 2:
		b = append(b, thumb[line]...)
	case line == 0:
		b = env.Theme.AppendPaint(b, theme.TextDisabled, "◆   ")
	default:
		b = append(b, "    "...)
	}
	b = append(b, ' ')
	b = pane.AppendSegs(env, b, w-7, segs)
	b = append(b, ' ')
	return string(b)
}

func (m *Model) header(env *comp.Env, box comp.Box) string {
	w := box.W
	if w < 3 {
		return pane.Blank(w)
	}
	q, h := env.Text.T(i18n.ContentUpNextQueue), env.Text.T(i18n.ContentUpNextHistory)
	if w >= CountMinW && m.hasQueue && m.caps.Has(caps.Queue) {
		q += " " + strconv.Itoa(len(m.queue.Upcoming()))
	}
	tabs := [2]string{q, h}
	var left []byte
	used := 0
	for t := range tabs {
		label := tabs[t]
		role := theme.TabInactive
		if Tab(t) == m.tab {
			label = "«" + label + "»"
			role = theme.TabActive
			if box.Focused {
				role = theme.FocusMark
			}
		}
		if used > 0 {
			left = append(left, "  "...)
			used += 2
		}
		left = env.Theme.AppendPaint(left, role, label)
		used += pane.Width(label)
	}
	var right []byte
	rw := 0
	if m.caps.Has(caps.Autoplay) {
		role := theme.TextDisabled
		if m.autoplay {
			role = theme.TransportActive
		}
		right = env.Theme.AppendPaint(right, role, "∞")
		rw++
	}
	if m.tab == TabQueue && m.caps.Has(caps.QueueEdit) && len(m.queue.Upcoming()) > 0 {
		c := env.Text.T(i18n.ContentUpNextClear)
		if rw > 0 {
			right = append(right, "  "...)
			rw += 2
		}
		right = env.Theme.AppendPaint(right, theme.TextMuted, c)
		rw += pane.Width(c)
	}
	inner := w - 2
	if used+1+rw > inner {
		right, rw = nil, 0
	}
	if used > inner {
		return pane.LeftRight(env, w, tabs[m.tab], theme.TabActive, "", theme.Text)
	}
	b := make([]byte, 0, len(left)+len(right)+w)
	b = append(b, ' ')
	b = append(b, left...)
	b = append(b, pane.Spaces(inner-used-rw)...)
	b = append(b, right...)
	b = append(b, ' ')
	return string(b)
}

var _ comp.Subscriber = (*Model)(nil)
var _ comp.Actor = (*Model)(nil)
var _ comp.Resizer = (*Model)(nil)
var _ comp.Imager = (*Model)(nil)

func (m *Model) exchange(inv keymap.Invocation) comp.Outcome {
	v := &m.views[m.tab]
	items := m.items(m.tab)
	c := v.Cursor
	if m.tab != TabQueue || !m.caps.Has(caps.QueueEdit) || c < 0 || c >= len(items) {
		return comp.Outcome{Handled: true}
	}
	to := c + inv.N()
	if inv.Action == keymap.ActExchangeUp {
		to = c - inv.N()
	}
	to = max(0, min(to, len(items)-1))
	if to == c {
		return comp.Outcome{Handled: true}
	}
	v.GoTo(to)
	m.keep(m.tab)
	m.rev++
	return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.QueueEdit{Op: intent.OpQueueMove, From: m.queueIndex(c), To: m.queueIndex(to)}}}
}

func (m *Model) Selection() *listview.View { return &m.views[m.tab] }

func (m *Model) Touch() { m.rev++ }

func (m *Model) Refs(lo, hi int) []music.ItemRef {
	items := m.items(m.tab)
	lo, hi = max(0, lo), min(hi, len(items)-1)
	refs := make([]music.ItemRef, 0, max(0, hi-lo+1))
	for i := lo; i <= hi; i++ {
		refs = append(refs, items[i].Ref)
	}
	return refs
}

func (m *Model) Labels(lo, hi int) []string {
	items := m.items(m.tab)
	lo, hi = max(0, lo), min(hi, len(items)-1)
	out := make([]string, 0, max(0, hi-lo+1))
	for i := lo; i <= hi; i++ {
		out = append(out, pane.Label(items[i].Title, items[i].Artist))
	}
	return out
}
