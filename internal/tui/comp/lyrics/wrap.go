package lyrics

import (
	"strings"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/ui/text"
)

const (
	pause = "• • •"
	gapMS = 8000
	noCue = -1
)

type wline struct {
	cue  int
	text string
}

type wrapCache struct {
	rev    uint64
	w      int
	ok     bool
	lines  []wline
	first  []int
	next   int
	off    int
	n      int
	builds int
	cues   int
}

func (c *wrapCache) reset(rev uint64, w int, d *music.Lyrics) {
	c.rev, c.w, c.ok, c.n = rev, w, true, cueCount(d)
	c.lines, c.first = c.lines[:0], c.first[:0]
	c.next, c.off = 0, 0
	c.builds++
}

func (c *wrapCache) valid(rev uint64, w int) bool { return c.ok && c.rev == rev && c.w == w }

func cueCount(d *music.Lyrics) int {
	if len(d.Lines) > 0 {
		return len(d.Lines)
	}
	if d.Text == "" {
		return 0
	}
	return strings.Count(d.Text, "\n") + 1
}

func (c *wrapCache) wrapNext(d *music.Lyrics) bool {
	if c.next >= c.n {
		return false
	}
	i := c.next
	c.next++
	c.cues++
	if len(d.Lines) == 0 {
		c.first = append(c.first, len(c.lines))
		rest := d.Text[min(c.off, len(d.Text)):]
		line, _, _ := strings.Cut(rest, "\n")
		c.off += len(line) + 1
		wrapText(line, c.w, func(s string) { c.lines = append(c.lines, wline{cue: i, text: s}) })
		return true
	}
	if i > 0 && d.Lines[i].StartMS-d.Lines[i-1].StartMS >= gapMS {
		c.lines = append(c.lines, wline{cue: noCue})
	}
	c.first = append(c.first, len(c.lines))
	body := strings.TrimSpace(d.Lines[i].Text)
	if body == "" {
		c.lines = append(c.lines, wline{cue: i, text: pause})
		return true
	}
	for _, part := range strings.Split(body, "\n") {
		wrapText(part, c.w, func(s string) { c.lines = append(c.lines, wline{cue: i, text: s}) })
	}
	return true
}

func (c *wrapCache) ensureLine(d *music.Lyrics, i int) {
	for len(c.lines) <= i && c.wrapNext(d) {
	}
}

func (c *wrapCache) ensureCue(d *music.Lyrics, cue int) {
	for len(c.first) <= cue && c.wrapNext(d) {
	}
}

func wrapText(s string, w int, emit func(string)) {
	if w <= 0 {
		emit("")
		return
	}
	s = strings.TrimSpace(s)
	if s == "" {
		emit("")
		return
	}
	var line strings.Builder
	lw := 0
	flush := func() {
		emit(line.String())
		line.Reset()
		lw = 0
	}
	for _, word := range strings.Fields(s) {
		ww := text.Width(word)
		if lw > 0 && lw+1+ww <= w {
			line.WriteByte(' ')
			line.WriteString(word)
			lw += 1 + ww
			continue
		}
		if lw > 0 {
			flush()
		}
		if ww <= w {
			line.WriteString(word)
			lw = ww
			continue
		}
		for _, r := range word {
			rs := string(r)
			rw := text.Width(rs)
			if lw > 0 && lw+rw > w {
				flush()
			}
			line.WriteString(rs)
			lw += rw
		}
	}
	if lw > 0 {
		flush()
	}
}
