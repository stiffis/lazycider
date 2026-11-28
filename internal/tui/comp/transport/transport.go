package transport

import (
	"slices"
	"strconv"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type state struct {
	play      music.State
	known     music.FieldMask
	shuffle   bool
	repeat    music.RepeatMode
	volume    int
	connected bool
	noLyrics  bool
	caps      caps.Set
	right     intent.RightMode
}

type Model struct {
	rev uint64
	st  state
	buf []byte
}

func New(env *comp.Env) *Model {
	m := &Model{rev: 1}
	if env != nil {
		m.st.caps = env.Caps
	}
	return m
}

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) set(st state) {
	if st != m.st {
		m.st = st
		m.rev++
	}
}

func (m *Model) SetRight(r intent.RightMode) {
	st := m.st
	st.right = r
	m.set(st)
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindPlaybackChanged, event.KindConnectionChanged, event.KindCapsChanged, event.KindLyricsProvidersChanged}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	st := m.st
	switch e := ev.(type) {
	case event.PlaybackChanged:
		s := e.Status
		st.known = s.Known
		st.play, st.shuffle, st.repeat, st.volume = s.State, s.Shuffle, s.Repeat, s.Volume
		st.connected = true
	case event.ConnectionChanged:
		st.connected = e.Health.Connected
	case event.CapsChanged:
		st.caps = e.Caps
	case event.LyricsProvidersChanged:
		st.noLyrics = !slices.Contains(e.Enabled, true)
	}
	m.set(st)
	return comp.Effect{}
}

type look struct {
	gap     int
	slider  int
	volume  bool
	toggles bool
	short   bool
}

func (m *Model) looks(w int) []look {
	gap := 1
	switch {
	case w >= 100:
		gap = 3
	case w >= 72:
		gap = 2
	}
	slider := 0
	switch {
	case w >= 120:
		slider = 16
	case w >= 80:
		slider = 10
	case w >= 66:
		slider = 6
	}
	short := w < 72
	return []look{
		{gap, slider, true, true, short},
		{gap, 0, true, true, short},
		{1, 0, true, true, true},
		{1, 0, false, true, true},
		{1, 0, false, false, true},
	}
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	out := make([]string, box.H)
	var line []byte
	for _, lk := range m.looks(box.W) {
		lw, rw := m.leftWidth(lk), m.rightWidth(env, lk)
		if lw+rw+1 > box.W && lk.toggles {
			continue
		}
		r := text.NewRow(m.buf, box.W)
		m.left(env, &r, lk)
		if rw > 0 {
			r.Space(r.Left() - rw)
			m.right(env, &r, lk)
		}
		line = r.Bytes()
		break
	}
	m.buf = line[:0]
	out[0] = string(line)
	pad := text.Pad("", box.W)
	for i := 1; i < len(out); i++ {
		out[i] = pad
	}
	return out
}

func (m *Model) has(c caps.Set) bool { return m.st.caps.Has(c) }

func (m *Model) leftWidth(lk look) int {
	n := 1 + 2 + lk.gap + 6 + lk.gap + 2
	if m.has(caps.Shuffle) {
		n += 1 + lk.gap
	}
	if m.has(caps.Repeat) {
		n += lk.gap + 2
	}
	return n
}

func paint(env *comp.Env, r *text.Row, role theme.Role, s string, w int) {
	r.Paint(env.Theme, role, s, w)
}

func (m *Model) left(env *comp.Env, r *text.Row, lk look) {
	st := m.st
	r.Space(1)
	if m.has(caps.Shuffle) {
		role := theme.TransportIcon
		switch {
		case !st.connected || st.known&music.FieldShuffle == 0:
			role = theme.TextDisabled
		case st.shuffle:
			role = theme.TransportActive
		}
		paint(env, r, role, "⇄", 1)
		r.Space(lk.gap)
	}
	icon := theme.TransportIcon
	if !st.connected {
		icon = theme.TextDisabled
	}
	paint(env, r, icon, "◀◀", 2)
	r.Space(lk.gap)
	switch {
	case !st.connected:
		paint(env, r, theme.TextDisabled, "( ▶  )", 6)
	case st.play == music.StatePlaying:
		pill(env, r, " ❚❚ ", 4)
	default:
		pill(env, r, " ▶  ", 4)
	}
	r.Space(lk.gap)
	paint(env, r, icon, "▶▶", 2)
	if m.has(caps.Repeat) {
		r.Space(lk.gap)
		role, glyph := theme.TransportIcon, "↻ "
		switch {
		case !st.connected || st.known&music.FieldRepeat == 0:
			role = theme.TextDisabled
		case st.repeat == music.RepeatAll:
			role = theme.TransportActive
		case st.repeat == music.RepeatOne:
			role, glyph = theme.TransportActive, "↻1"
		}
		paint(env, r, role, glyph, 2)
	}
}

func pill(env *comp.Env, r *text.Row, label string, w int) {
	paint(env, r, theme.Accent, "▐", 1)
	paint(env, r, theme.OnAccent, label, w)
	paint(env, r, theme.Accent, "▌", 1)
}

func (m *Model) label(env *comp.Env, k i18n.Key, short bool) string {
	if short {
		return env.Text.Short(k)
	}
	return env.Text.T(k)
}

func (m *Model) volumeWidth(env *comp.Env, lk look) int {
	if !lk.volume || !m.has(caps.Volume) {
		return 0
	}
	n := text.Width(env.Text.T(i18n.ChromeVolume)) + 1 + m.numberWidth(env)
	if lk.slider > 0 {
		n += lk.slider + 1
	}
	return n
}

func (m *Model) volumeKnown() bool { return m.st.connected && m.st.known&music.FieldVolume != 0 }

func (m *Model) numberWidth(env *comp.Env) int {
	switch {
	case !m.volumeKnown():
		return 2
	case m.st.volume <= 0:
		return text.Width(env.Text.T(i18n.ChromeMuted))
	case m.st.volume >= 100:
		return 3
	}
	return 2
}

func (m *Model) toggleWidth(env *comp.Env, lk look) int {
	if !lk.toggles {
		return 0
	}
	return text.Width(m.label(env, i18n.ChromeLyrics, lk.short)) + 4 + 1 + text.Width(m.label(env, i18n.ChromeUpNext, lk.short)) + 4
}

func (m *Model) rightWidth(env *comp.Env, lk look) int {
	v, t := m.volumeWidth(env, lk), m.toggleWidth(env, lk)
	n := v + t
	if v > 0 && t > 0 {
		n += 3
	}
	if n > 0 {
		n++
	}
	return n
}

func (m *Model) right(env *comp.Env, r *text.Row, lk look) {
	if m.volumeWidth(env, lk) > 0 {
		m.volume(env, r, lk)
		if lk.toggles {
			r.Space(3)
		}
	}
	if lk.toggles {
		m.toggle(env, r, m.label(env, i18n.ChromeLyrics, lk.short), m.st.right == intent.RightLyrics, !m.st.noLyrics)
		r.Space(1)
		m.toggle(env, r, m.label(env, i18n.ChromeUpNext, lk.short), m.st.right == intent.RightUpNext, true)
	}
	r.Space(1)
}

func (m *Model) volume(env *comp.Env, r *text.Row, lk look) {
	st := m.st
	word := env.Text.T(i18n.ChromeVolume)
	nw := m.numberWidth(env)
	if !m.volumeKnown() {
		paint(env, r, theme.TextDisabled, word, text.Width(word))
		r.Space(1)
		if lk.slider > 0 {
			paint(env, r, theme.TextDisabled, repeat("·", lk.slider), lk.slider)
			r.Space(1)
		}
		r.PaintRight(env.Theme, theme.TextDisabled, "?", nw)
		return
	}
	paint(env, r, theme.TextMuted, word, text.Width(word))
	r.Space(1)
	vol := min(max(st.volume, 0), 100)
	if lk.slider > 0 {
		fill := (vol*lk.slider + 50) / 100
		if vol > 0 {
			fill = max(fill, 1)
		}
		if fill > 0 {
			paint(env, r, theme.VolumeFill, repeat("━", fill), fill)
		}
		if lk.slider-fill > 0 {
			paint(env, r, theme.VolumeTrack, repeat("─", lk.slider-fill), lk.slider-fill)
		}
		r.Space(1)
	}
	if vol == 0 {
		paint(env, r, theme.Warning, env.Text.T(i18n.ChromeMuted), nw)
		return
	}
	r.PaintRight(env.Theme, theme.TextMuted, strconv.Itoa(vol), nw)
}

func (m *Model) toggle(env *comp.Env, r *text.Row, label string, active, supported bool) {
	w := text.Width(label) + 2
	switch {
	case active:
		paint(env, r, theme.Accent, "▐", 1)
		paint(env, r, theme.OnAccent, " "+label+" ", w)
		paint(env, r, theme.Accent, "▌", 1)
	case !supported:
		paint(env, r, theme.TextDisabled, "  "+label+"  ", w+2)
	default:
		paint(env, r, theme.TextMuted, "  "+label+"  ", w+2)
	}
}

func repeat(g string, n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, 0, len(g)*n)
	for i := 0; i < n; i++ {
		b = append(b, g...)
	}
	return string(b)
}

var _ comp.Subscriber = (*Model)(nil)
