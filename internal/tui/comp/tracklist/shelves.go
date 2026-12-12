package tracklist

import (
	"strconv"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/listview"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const shelfThumbs = 8

type lineKind uint8

const (
	lineTopSongs lineKind = iota
	lineTrack
	lineGap
	lineShelf
	lineItem
)

type line struct {
	kind  lineKind
	entry int
	shelf int
	item  int
}

func (m *Model) shelfItems() int {
	n := 0
	for i := range m.shelves {
		n += len(m.shelves[i].Items)
	}
	return n
}

func (m *Model) entries() int {
	if m.kind != KindArtist {
		return len(m.tracks)
	}
	return len(m.tracks) + m.shelfItems()
}

func (m *Model) shelfItem(e int) (music.Item, bool) {
	e -= len(m.tracks)
	if e < 0 {
		return music.Item{}, false
	}
	for i := range m.shelves {
		if e < len(m.shelves[i].Items) {
			return m.shelves[i].Items[e], true
		}
		e -= len(m.shelves[i].Items)
	}
	return music.Item{}, false
}

func (m *Model) buildLines() {
	m.lines = m.lines[:0]
	m.lines = append(m.lines, line{kind: lineTopSongs, entry: -1})
	for i := range m.tracks {
		m.lines = append(m.lines, line{kind: lineTrack, entry: i})
	}
	e := len(m.tracks)
	for s := range m.shelves {
		if len(m.shelves[s].Items) == 0 {
			continue
		}
		m.lines = append(m.lines, line{kind: lineGap, entry: -1}, line{kind: lineShelf, entry: -1, shelf: s})
		for i := range m.shelves[s].Items {
			m.lines = append(m.lines, line{kind: lineItem, entry: e, shelf: s, item: i})
			e++
		}
	}
}

func (m *Model) lineOf(e int) int {
	for i := range m.lines {
		if m.lines[i].entry == e {
			return i
		}
	}
	return 0
}

func (m *Model) followLines(rows int) {
	if m.kind != KindArtist || rows <= 0 {
		return
	}
	cur := 0
	if !m.hero {
		cur = m.lineOf(m.view.Cursor)
	}
	so := min(listview.Scrolloff, max(0, (rows-1)/2))
	if cur-so < m.ltop {
		m.ltop = cur - so
	}
	if cur+so > m.ltop+rows-1 {
		m.ltop = cur + so - rows + 1
	}
	m.ltop = max(0, min(m.ltop, len(m.lines)-rows))
}

func (m *Model) wantShelfArt(env *comp.Env) comp.Effect {
	var refs []music.ArtworkRef
	for s := range m.shelves {
		for _, it := range m.shelves[s].Items {
			if len(refs) == shelfThumbs {
				break
			}
			refs = append(refs, it.Art)
		}
	}
	return pane.Want(m.shelfArt.Want(env, refs, 64))
}

func (m *Model) artistBody(env *comp.Env, box comp.Box, out []string, rest int, hero bool) []string {
	if rest <= 0 {
		return out
	}
	c := m.cachedColumns(env, box.W)
	m.cache.size(3 * rest)
	top := m.ltop
	for i := top; i < len(m.lines) && rest > 0; i++ {
		l := m.lines[i]
		cur := pane.CurNone
		if !hero && l.entry >= 0 {
			cur = pane.RowCursor(box, &m.view, l.entry)
		}
		switch l.kind {
		case lineTopSongs:
			out = append(out, pane.LeftRight(env, box.W, env.Text.T(i18n.ContentShelfTopSongs), theme.SectionHeader, strconv.Itoa(len(m.tracks)), theme.TextMuted))
		case lineTrack:
			out = append(out, m.row(env, box.W, l.entry, c, cur))
		case lineGap:
			out = append(out, pane.Blank(box.W))
		case lineShelf:
			sh := m.shelves[l.shelf]
			out = append(out, pane.LeftRight(env, box.W, sh.Title, theme.SectionHeader, strconv.Itoa(len(sh.Items)), theme.TextMuted))
		case lineItem:
			it := m.shelves[l.shelf].Items[l.item]
			out = append(out, pane.ItemRow(env, box.W, cur, m.shelfArt.Lines(env, it.Art, 2, 1), it.Title, it.Subtitle))
		}
		rest--
	}
	return out
}
