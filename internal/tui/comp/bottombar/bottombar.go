package bottombar

import (
	"strconv"
	"time"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/music"
	core "github.com/stiffis/lazycider/internal/text"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const (
	gap         = 3
	minInfo     = 30
	chipMinW    = 72
	barMin      = 10
	barMax      = 48
	barPermille = 280
	maxField    = 512
	maxChip     = 16
)

func clean(s string, n int) string { return core.Clean(core.Truncate(s, n), n) }

type state struct {
	has      bool
	title    string
	artist   string
	album    string
	playing  bool
	sec      int
	dur      int
	quality  string
	compact  bool
	hasChips bool
}

type Model struct {
	rev               uint64
	st                state
	status            music.Status
	next              time.Time
	armed             bool
	buf               []byte
	elapsed, duration string
}

func New(env *comp.Env) *Model {
	m := &Model{rev: 1}
	if env != nil {
		m.st.hasChips = env.Caps.Has(caps.Quality)
	}
	return m
}

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) HasSong() bool { return m.st.has }

func (m *Model) set(st state) {
	if st != m.st {
		if m.elapsed == "" || st.sec != m.st.sec {
			m.elapsed = clock(st.sec)
		}
		if m.duration == "" || st.dur != m.st.dur {
			m.duration = "-:--"
			if st.dur > 0 {
				m.duration = clock(st.dur)
			}
		}
		m.st = st
		m.rev++
	}
}

func (m *Model) SetCompact(on bool) {
	st := m.st
	st.compact = on
	m.set(st)
}

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindPlaybackChanged, event.KindCapsChanged}
}

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch e := ev.(type) {
	case event.PlaybackChanged:
		m.status = e.Status
		m.refresh(env.Clock.Now())
	case event.CapsChanged:
		st := m.st
		st.hasChips = e.Caps.Has(caps.Quality)
		m.set(st)
	}
	return comp.Effect{}
}

func (m *Model) Deadline() (time.Time, bool) { return m.next, m.armed }

func (m *Model) Tick(env *comp.Env, now time.Time) { m.refresh(now) }

func (m *Model) refresh(now time.Time) {
	s := m.status
	st := m.st
	st.has = s.HasTrack
	st.title, st.artist, st.album = clean(s.Track.Title, maxField), clean(s.Track.Artist, maxField), clean(s.Track.Album, maxField)
	st.playing = s.State == music.StatePlaying
	st.quality = ""
	if s.Known&music.FieldQuality != 0 {
		st.quality = clean(s.Quality.Label, maxChip)
	}
	pos := s.PositionAt(now)
	st.sec = int(pos / time.Second)
	dur := s.Duration
	if dur <= 0 {
		dur = s.Track.Duration
	}
	st.dur = int(dur / time.Second)
	m.armed = false
	if st.has && st.playing {
		target := pos.Truncate(time.Second) + time.Second
		if s.PlaybackRate() < 0 {
			target = pos.Truncate(time.Second) - time.Nanosecond
		} else if dur > 0 {
			if pos >= dur {
				m.set(st)
				return
			}
			target = min(dur, target)
		}
		m.next, m.armed = s.TimeAtPosition(target)
	}
	m.set(st)
}

func clock(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h, mm, ss := sec/3600, sec/60%60, sec%60
	b := make([]byte, 0, 8)
	if h > 0 {
		b = strconv.AppendInt(b, int64(h), 10)
		b = append(b, ':')
		if mm < 10 {
			b = append(b, '0')
		}
	}
	b = strconv.AppendInt(b, int64(mm), 10)
	b = append(b, ':')
	if ss < 10 {
		b = append(b, '0')
	}
	return string(strconv.AppendInt(b, int64(ss), 10))
}

func (m *Model) Clock() string {
	if !m.st.has {
		return ""
	}
	return m.elapsed + "/" + m.duration
}

func barWidth(w int) int { return min(max(w*barPermille/1000, barMin), barMax) }

type plan struct {
	bar  int
	chip string
}

func (m *Model) rightWidth(p plan) int {
	n := 1
	if p.bar > 0 {
		n += text.Width(m.elapsed) + 1 + p.bar + 1 + text.Width(m.duration)
	} else {
		n += text.Width(m.Clock())
	}
	if p.chip != "" {
		n += 2 + text.Width(p.chip) + 2
	}
	return n
}

func (m *Model) lead() int {
	if m.st.compact {
		return 4
	}
	return 3
}

func (m *Model) plan(w int) (plan, int) {
	p := plan{bar: barWidth(w)}
	if m.st.hasChips && w >= chipMinW {
		p.chip = m.st.quality
	}
	info := w - m.lead() - m.rightWidth(p) - gap
	if info < minInfo {
		p.bar = 0
		info = w - m.lead() - m.rightWidth(p) - gap
	}
	if info < 1 && p.chip != "" {
		p.chip = ""
		info = w - m.lead() - m.rightWidth(p) - gap
	}
	return p, info
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 {
		return nil
	}
	r := text.NewRow(m.buf, box.W)
	if !m.st.has {
		r.Space(1)
		r.Paint(env.Theme, theme.TextMuted, env.Text.T(i18n.ChromeNoSong), r.Left()-1)
	} else {
		m.song(env, &r, box.W)
	}
	line := r.Bytes()
	m.buf = line[:0]
	out := make([]string, box.H)
	out[0] = string(line)
	pad := text.Pad("", box.W)
	for i := 1; i < len(out); i++ {
		out[i] = pad
	}
	return out
}

func (m *Model) song(env *comp.Env, r *text.Row, w int) {
	st := m.st
	p, info := m.plan(w)
	r.Space(1)
	switch {
	case !st.compact:
		r.Paint(env.Theme, theme.Playing, "♪", 1)
	case st.playing:
		r.Paint(env.Theme, theme.Playing, "❚❚", 2)
	default:
		r.Paint(env.Theme, theme.Playing, "▶ ", 2)
	}
	r.Space(1)
	if info < 1 {
		info = r.Left() - m.rightWidth(p)
	}
	m.info(env, r, max(info, 0))
	r.Space(r.Left() - m.rightWidth(p))
	m.right(env, r, p)
}

func (m *Model) info(env *comp.Env, r *text.Row, avail int) {
	st := m.st
	tw := min(text.Width(st.title), avail)
	r.Paint(env.Theme, theme.TextStrong, st.title, tw)
	used := tw
	for _, part := range [2]struct{ sep, s string }{{" — ", st.artist}, {" · ", st.album}} {
		if part.s == "" {
			continue
		}
		left := avail - used - 3
		if left < 1 {
			break
		}
		pw := min(text.Width(part.s), left)
		r.Paint(env.Theme, theme.TextMuted, part.sep, 3)
		r.Paint(env.Theme, theme.TextMuted, part.s, pw)
		used += 3 + pw
		if pw < text.Width(part.s) {
			break
		}
	}
}

func (m *Model) right(env *comp.Env, r *text.Row, p plan) {
	st := m.st
	if p.bar > 0 {
		pos := m.elapsed
		r.Paint(env.Theme, theme.TextMuted, pos, text.Width(pos))
		r.Space(1)
		fill := 0
		if st.dur > 0 {
			fill = min((st.sec*p.bar+st.dur/2)/st.dur, p.bar)
		}
		if fill > 0 {
			r.Paint(env.Theme, theme.ProgressFill, fullBar[:fill*len("━")], fill)
		}
		if p.bar-fill > 0 {
			r.Paint(env.Theme, theme.ProgressTrack, emptyBar[:(p.bar-fill)*len("─")], p.bar-fill)
		}
		r.Space(1)
		d := m.duration
		r.Paint(env.Theme, theme.TextMuted, d, text.Width(d))
	} else {
		c := m.Clock()
		r.Paint(env.Theme, theme.TextMuted, c, text.Width(c))
	}
	if p.chip != "" {
		r.Space(2)
		r.Paint(env.Theme, theme.Badge, " "+p.chip+" ", text.Width(p.chip)+2)
	}
	r.Space(1)
}

const fullBar = "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
const emptyBar = "────────────────────────────────────────────────"

var (
	_ comp.Subscriber = (*Model)(nil)
	_ comp.Ticker     = (*Model)(nil)
)
