package pane

import (
	"strconv"
	"strings"
	"time"

	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/listview"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type Cur uint8

const (
	CurNone Cur = iota
	CurFocused
	CurUnfocused
	CurVisual
)

func CursorFor(box comp.Box, selected bool) Cur {
	switch {
	case !selected:
		return CurNone
	case box.Focused:
		return CurFocused
	}
	return CurUnfocused
}

func RowCursor(box comp.Box, v *listview.View, i int) Cur {
	if i == v.Cursor {
		return CursorFor(box, true)
	}
	if v.Selected(i) {
		return CurVisual
	}
	return CurNone
}

type Seg struct {
	Text  string
	W     int
	Role  theme.Role
	Right bool
}

func Gap(w int) Seg { return Seg{W: w} }

func Blank(w int) string { return text.Pad("", w) }

func Spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

func Cell(s string, w int, right bool) string {
	if w <= 0 {
		return ""
	}
	if !right {
		return text.Pad(s, w)
	}
	t := text.Truncate(s, w)
	return Spaces(w-text.Width(t)) + t
}

func Body(w int, segs []Seg) string {
	var b strings.Builder
	used := 0
	for _, s := range segs {
		sw := min(s.W, w-used)
		if sw <= 0 {
			continue
		}
		b.WriteString(Cell(s.Text, sw, s.Right))
		used += sw
	}
	if used < w {
		b.WriteString(Spaces(w - used))
	}
	return b.String()
}

func Mark(env *comp.Env, mark string, role theme.Role) string {
	if mark == "" {
		return " "
	}
	return env.Theme.Paint(role, text.Pad(mark, 1))
}

func Row(env *comp.Env, w int, cur Cur, mark string, markRole theme.Role, segs ...Seg) string {
	if w <= 0 {
		return ""
	}
	if w < 3 {
		return text.Pad(Body(w, segs), w)
	}
	bw := w - 2
	if cur != CurNone {
		return Styled(env, w, cur, Body(bw, segs))
	}
	var b []byte
	b = append(b, Mark(env, mark, markRole)...)
	b = AppendSegs(env, b, bw, segs)
	b = append(b, ' ')
	return string(b)
}

func AppendSegs(env *comp.Env, b []byte, w int, segs []Seg) []byte {
	used := 0
	for _, s := range segs {
		sw := min(s.W, w-used)
		if sw <= 0 {
			continue
		}
		b = env.Theme.AppendPaint(b, s.Role, Cell(s.Text, sw, s.Right))
		used += sw
	}
	for ; used < w; used++ {
		b = append(b, ' ')
	}
	return b
}

func Styled(env *comp.Env, w int, cur Cur, body string) string {
	if w < 3 {
		return text.Pad(body, w)
	}
	switch cur {
	case CurFocused:
		return env.Theme.Paint(theme.Selection, " "+body+" ")
	case CurUnfocused:
		return env.Theme.Paint(theme.Accent, "▌") + env.Theme.Paint(theme.SelectionInactive, body+" ")
	case CurVisual:
		return env.Theme.Paint(theme.Accent, "▌") + env.Theme.Paint(theme.SelectionInactive, body+" ")
	}
	return " " + body + " "
}

func Split(w int, left, right string) (string, string, int) {
	r := text.Truncate(right, max(0, w/2))
	rw := text.Width(r)
	gap := 0
	if rw > 0 {
		gap = 1
	}
	lw := max(0, w-rw-gap)
	return text.Pad(left, lw), r, gap
}

func LeftRight(env *comp.Env, w int, left string, lrole theme.Role, right string, rrole theme.Role) string {
	if w <= 0 {
		return ""
	}
	if w < 3 {
		return text.Pad(left, w)
	}
	l, r, gap := Split(w-2, left, right)
	return " " + env.Theme.Paint(lrole, l) + Spaces(gap) + env.Theme.Paint(rrole, r) + " "
}

type Line struct {
	Text string
	Role theme.Role
}

func Centered(env *comp.Env, w int, l Line) string {
	if w <= 0 {
		return ""
	}
	t := text.Truncate(l.Text, max(0, w-2))
	tw := text.Width(t)
	left := (w - tw) / 2
	return Spaces(left) + env.Theme.Paint(l.Role, t) + Spaces(w-tw-left)
}

func Center(env *comp.Env, w, h int, lines []Line) []string {
	if h <= 0 {
		return nil
	}
	out := make([]string, h)
	blank := Blank(w)
	n := min(len(lines), h)
	start := (h - n) / 2
	for i := range out {
		j := i - start
		if j >= 0 && j < n {
			out[i] = Centered(env, w, lines[j])
			continue
		}
		out[i] = blank
	}
	return out
}

func Fill(out []string, h, w int) []string {
	if len(out) >= h {
		return out[:h]
	}
	blank := Blank(w)
	for len(out) < h {
		out = append(out, blank)
	}
	return out
}

func Hint(env *comp.Env, ctx keymap.Context, a keymap.Action, label string) string {
	k := env.Hints.For(ctx, a)
	if k == "" {
		return ""
	}
	return k + " " + label
}

func Join(parts ...string) string {
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(" · ")
		}
		b.WriteString(p)
	}
	return b.String()
}

func Dur(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	s := int64(d / time.Second)
	h, m, sec := s/3600, s/60%60, s%60
	var b []byte
	if h > 0 {
		b = strconv.AppendInt(b, h, 10)
		b = append(b, ':')
		if m < 10 {
			b = append(b, '0')
		}
	}
	b = strconv.AppendInt(b, m, 10)
	b = append(b, ':')
	if sec < 10 {
		b = append(b, '0')
	}
	b = strconv.AppendInt(b, sec, 10)
	return string(b)
}

func Digits(n int) int {
	d := 1
	for n >= 10 {
		n /= 10
		d++
	}
	return d
}

func Clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func ItemRow(env *comp.Env, w int, cur Cur, thumb []string, title, sub string) string {
	if w < 6 {
		return Row(env, w, cur, "", theme.Text, Seg{Text: title, W: w})
	}
	label := title
	if sub != "" {
		label = title + " · " + sub
	}
	body := w - 2 - 3
	if cur != CurNone {
		return Styled(env, w, cur, Body(w-2, []Seg{{Text: "◆  " + label, W: w - 2}}))
	}
	var b []byte
	b = append(b, ' ')
	if len(thumb) > 0 {
		b = append(b, thumb[0]...)
	} else {
		b = env.Theme.AppendPaint(b, theme.TextMuted, "◆ ")
	}
	b = append(b, ' ')
	b = env.Theme.AppendPaint(b, theme.Text, text.Pad(label, body))
	b = append(b, ' ')
	return string(b)
}

func RouteFor(ref music.ItemRef) (intent.Route, bool) {
	switch ref.Kind {
	case music.KindAlbum:
		return intent.Route{Page: intent.PageAlbum, Ref: ref}, true
	case music.KindArtist:
		return intent.Route{Page: intent.PageArtist, Ref: ref}, true
	case music.KindPlaylist:
		return intent.Route{Page: intent.PagePlaylist, Ref: ref}, true
	}
	return intent.Route{}, false
}

func OpenOrPlay(ref music.ItemRef) comp.Outcome {
	if ref.IsZero() {
		return comp.Outcome{Handled: true}
	}
	if r, ok := RouteFor(ref); ok {
		return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Open{Route: r}}}
	}
	return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.Play{Req: music.PlayRequest{Item: ref}}}}
}

func Width(s string) int { return text.Width(s) }

func Repeat(s string, n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(s, n)
}

func Label(title, artist string) string {
	if artist == "" {
		return title
	}
	return title + " — " + artist
}
