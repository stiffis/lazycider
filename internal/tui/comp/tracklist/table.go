package tracklist

import (
	"strconv"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Columns struct {
	NW, TI, AR, AL, GE, TW int
	GA, GB, GG             int
}

type ColumnSpec struct {
	Width  int
	Rows   int
	Artist bool
	Album  bool
	Genre  bool
	Time   int
}

func Layout(s ColumnSpec) Columns {
	c := Columns{NW: max(2, pane.Digits(s.Rows)), TW: s.Time}
	avail := s.Width - (1 + c.NW + 2 + 2 + c.TW + 1)
	if s.Genre && s.Width >= 150 {
		c.GE, c.GG = 16, 2
		avail -= 18
	}
	switch {
	case s.Artist && s.Album && avail >= 64:
		avail -= 4
		c.GA, c.GB = 2, 2
		c.AR = pane.Clamp(avail*26/100, 10, 28)
		c.AL = pane.Clamp(avail*26/100, 10, 32)
		c.TI = min(avail-c.AR-c.AL, 64)
		slack := avail - c.AR - c.AL - c.TI
		add := min(4, slack/2)
		c.GA += add
		c.GB += add
		c.AL += slack - 2*add
	case (s.Artist || s.Album) && avail >= 28:
		avail -= 2
		c.GA = 2
		x := pane.Clamp(avail*36/100, 10, 30)
		c.TI = avail - x
		if s.Artist {
			c.AR = x
		} else {
			c.GA, c.GB, c.AL = 0, 2, x
		}
	default:
		c.TI = max(0, avail)
	}
	return c
}

func (c Columns) Segs(num, title, artist, album, genre, dur string, numRole, titleRole, mutedRole theme.Role) []pane.Seg {
	return []pane.Seg{
		{Text: num, W: c.NW, Role: numRole, Right: true},
		pane.Gap(2),
		{Text: title, W: c.TI, Role: titleRole},
		pane.Gap(c.GA),
		{Text: artist, W: c.AR, Role: mutedRole},
		pane.Gap(c.GB),
		{Text: album, W: c.AL, Role: mutedRole},
		pane.Gap(c.GG),
		{Text: genre, W: c.GE, Role: mutedRole},
		pane.Gap(2),
		{Text: dur, W: c.TW, Role: mutedRole, Right: true},
	}
}

func TimeWidth(env *comp.Env, tracks []music.Track) int {
	w := text.Width(env.Text.T(i18n.ContentColTime))
	for i := range tracks {
		if d := tracks[i].Duration; d >= 3600e9 {
			w = max(w, 7)
		} else {
			w = max(w, len(pane.Dur(d)))
		}
	}
	return w
}

func (m *Model) columns(env *comp.Env, w int) Columns {
	n := max(m.total, len(m.tracks))
	spec := ColumnSpec{Width: w, Rows: n, Time: TimeWidth(env, m.tracks)}
	switch m.kind {
	case KindAlbum:
		spec.Artist = m.mixedArtists()
	case KindArtist:
		spec.Album = true
	default:
		spec.Artist, spec.Album = true, true
	}
	for i := range m.tracks {
		if m.tracks[i].Genre != "" {
			spec.Genre = true
			break
		}
	}
	return Layout(spec)
}

func (m *Model) cachedColumns(env *comp.Env, w int) Columns {
	k := rowKey{idx: -2, w: w, env: env.Rev, data: m.data}
	if m.cache.colKey != k {
		m.cache.colKey, m.cache.cols = k, m.columns(env, w)
	}
	return m.cache.cols
}

func (m *Model) mixedArtists() bool {
	for i := 1; i < len(m.tracks); i++ {
		if m.tracks[i].Artist != m.tracks[0].Artist {
			return true
		}
	}
	return false
}

func (m *Model) header(env *comp.Env, w int, c Columns) string {
	t := env.Text
	ar, al := "", ""
	if c.AR > 0 {
		ar = t.T(i18n.ContentColArtist)
	}
	if c.AL > 0 {
		al = t.T(i18n.ContentColAlbum)
	}
	ge := ""
	if c.GE > 0 {
		ge = t.T(i18n.ContentColGenre)
	}
	return pane.Row(env, w, pane.CurNone, "", theme.Text, c.Segs(t.T(i18n.ContentColNumber), t.T(i18n.ContentColTitle), ar, al, ge, t.T(i18n.ContentColTime), theme.TextMuted, theme.TextMuted, theme.TextMuted)...)
}

type rowKey struct {
	idx  int
	w    int
	env  uint64
	data uint64
}

type rowEntry struct {
	key    rowKey
	ok     bool
	normal string
	plain  string
}

type heroKey struct {
	w, h      int
	env, data uint64
	selected  bool
	art       uint64
}

type rowCache struct {
	entries []rowEntry
	hdrKey  rowKey
	hdr     string
	colKey  rowKey
	cols    Columns
	heroKey heroKey
	hero    []string
}

func (r *rowCache) size(n int) {
	n = max(8, n)
	if len(r.entries) < n {
		r.entries = make([]rowEntry, n)
	}
}

func (r *rowCache) get(k rowKey) (*rowEntry, bool) {
	e := &r.entries[k.idx%len(r.entries)]
	return e, e.ok && e.key == k
}

func (m *Model) rowParts(env *comp.Env, i int, c Columns) []pane.Seg {
	t := m.tracks[i]
	num, numRole, titleRole, muted := strconv.Itoa(i+1), theme.TextMuted, theme.Text, theme.TextMuted
	if !t.Playable {
		num, numRole, titleRole, muted = "–", theme.TextDisabled, theme.TextDisabled, theme.TextDisabled
	}
	if !m.playing.IsZero() && t.Ref == m.playing {
		num, numRole, titleRole = "▶", theme.Playing, theme.Playing
		if m.state != music.StatePlaying {
			num = "‖"
		}
	}
	ar, al, ge := "", "", ""
	if c.AR > 0 {
		ar = t.Artist
	}
	if c.AL > 0 {
		al = t.Album
	}
	if c.GE > 0 {
		ge = t.Genre
	}
	return c.Segs(num, t.Title, ar, al, ge, pane.Dur(t.Duration), numRole, titleRole, muted)
}

func (m *Model) row(env *comp.Env, w, i int, c Columns, cur pane.Cur) string {
	playing := !m.playing.IsZero() && m.tracks[i].Ref == m.playing
	if playing {
		segs := m.rowParts(env, i, c)
		if cur != pane.CurNone {
			return pane.Styled(env, w, cur, pane.Body(max(0, w-2), segs))
		}
		return pane.Row(env, w, cur, "", theme.Text, segs...)
	}
	k := rowKey{idx: i, w: w, env: env.Rev, data: m.data}
	e, ok := m.cache.get(k)
	if !ok {
		segs := m.rowParts(env, i, c)
		*e = rowEntry{key: k, ok: true, normal: pane.Row(env, w, pane.CurNone, "", theme.Text, segs...), plain: pane.Body(max(0, w-2), segs)}
	}
	if cur == pane.CurNone {
		return e.normal
	}
	return pane.Styled(env, w, cur, e.plain)
}

func (m *Model) table(env *comp.Env, box comp.Box, out []string, rest int, hero bool) []string {
	if rest <= 0 {
		return out
	}
	c := m.cachedColumns(env, box.W)
	hk := rowKey{idx: -1, w: box.W, env: env.Rev, data: m.data}
	if m.cache.hdrKey != hk || m.cache.hdr == "" {
		m.cache.hdrKey, m.cache.hdr = hk, m.header(env, box.W, c)
	}
	out = append(out, m.cache.hdr)
	rows := rest - 1
	if rows <= 0 {
		return out
	}
	m.cache.size(3 * rows)
	v := pane.Sized(m.view, len(m.tracks), rows)
	from, to := v.Visible()
	for i := from; i < to; i++ {
		cur := pane.CurNone
		if !hero {
			cur = pane.RowCursor(box, &v, i)
		}
		out = append(out, m.row(env, box.W, i, c, cur))
	}
	return out
}
