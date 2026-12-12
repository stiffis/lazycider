package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/svc/library"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/help"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist/pane"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/listview"
)

const lastJump = '\''

type markPos struct {
	item string
	idx  int
}

type pageMarks struct {
	rt   intent.Route
	used uint64
	at   map[rune]markPos
}

type markBook struct {
	pages []pageMarks
	tick  uint64
}

type markEdit struct {
	rt   intent.Route
	name rune
	pos  markPos
	set  bool
}

func markRoute(rt intent.Route) (intent.Route, bool) {
	if rt.Page == intent.PageSearch {
		return intent.Route{}, false
	}
	return intent.Route{Page: rt.Page, Ref: rt.Ref}, true
}

func (b *markBook) page(rt intent.Route, create bool) *pageMarks {
	b.tick++
	for i := range b.pages {
		if b.pages[i].rt == rt {
			b.pages[i].used = b.tick
			return &b.pages[i]
		}
	}
	if !create {
		return nil
	}
	if len(b.pages) >= persist.MaxMarkPages {
		old := 0
		for i := range b.pages {
			if b.pages[i].used < b.pages[old].used {
				old = i
			}
		}
		b.pages = slices.Delete(b.pages, old, old+1)
	}
	b.pages = append(b.pages, pageMarks{rt: rt, used: b.tick, at: map[rune]markPos{}})
	return &b.pages[len(b.pages)-1]
}

func (b *markBook) get(rt intent.Route, name rune) (markPos, bool) {
	p := b.page(rt, false)
	if p == nil {
		return markPos{}, false
	}
	pos, ok := p.at[name]
	return pos, ok
}

func (b *markBook) apply(e markEdit) {
	if e.set {
		b.page(e.rt, true).at[e.name] = e.pos
		return
	}
	if p := b.page(e.rt, false); p != nil {
		delete(p.at, e.name)
	}
}

func (b *markBook) save() []persist.Mark {
	var out []persist.Mark
	pages := slices.Clone(b.pages)
	slices.SortStableFunc(pages, func(x, y pageMarks) int { return cmp.Compare(y.used, x.used) })
	for _, p := range pages {
		if !persist.ValidID(p.rt.Ref.ID) {
			continue
		}
		names := make([]rune, 0, len(p.at))
		for n := range p.at {
			if n >= 'a' && n <= 'z' {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		for _, n := range names {
			pos := p.at[n]
			out = append(out, persist.Mark{Page: uint8(p.rt.Page), Kind: uint8(p.rt.Ref.Kind), Origin: uint8(p.rt.Ref.Origin), ID: p.rt.Ref.ID, Name: string(n), Item: pos.item, Index: pos.idx})
		}
	}
	return out
}

func (b *markBook) load(marks []persist.Mark) {
	b.pages = b.pages[:0]
	for _, m := range marks {
		if len(m.Name) != 1 || intent.PageID(m.Page) >= intent.PageCount {
			continue
		}
		rt := intent.Route{Page: intent.PageID(m.Page), Ref: music.ItemRef{Kind: music.Kind(m.Kind), Origin: music.Origin(m.Origin), ID: m.ID}}
		b.page(rt, true).at[rune(m.Name[0])] = markPos{item: m.Item, idx: m.Index}
	}
}

func (a *App) pageList() (intent.Route, selector, *listview.View, bool) {
	rt, _ := a.router.Current()
	key, ok := markRoute(rt)
	if !ok {
		return intent.Route{}, nil, nil, false
	}
	actor, _ := a.comps[layout.RegPage].(comp.Actor)
	s, v := a.selection(actor)
	if v == nil {
		return intent.Route{}, nil, nil, false
	}
	return key, s, v, true
}

func posOf(s selector, v *listview.View) markPos {
	pos := markPos{idx: max(v.Cursor, 0)}
	if refs := s.Refs(pos.idx, pos.idx); len(refs) == 1 && persist.ValidID(refs[0].ID) {
		pos.item = refs[0].ID
	}
	return pos
}

func (a *App) setMark(name rune) {
	if library.PinLetter(name) {
		rt, _ := a.router.Current()
		if rt.Ref.IsZero() {
			a.notice(event.SevError, i18n.InputMsgPinUnavailable)
			return
		}
		a.dispatch(intent.Pin{Ref: rt.Ref, Mark: name, On: true})
		return
	}
	rt, s, v, ok := a.pageList()
	if !ok {
		a.notice(event.SevError, i18n.InputMsgMarkNeedsPage)
		return
	}
	a.markChange(markEdit{rt: rt, name: name, pos: posOf(s, v), set: true})
}

func (a *App) markChange(e markEdit) {
	st := a.ist()
	prev, had := st.marks.get(e.rt, e.name)
	if had == e.set && prev == e.pos {
		return
	}
	st.marks.apply(e)
	back := markEdit{rt: e.rt, name: e.name, pos: prev, set: had}
	a.undo.record(edit{marks: []markEdit{e}}, edit{marks: []markEdit{back}})
}

func (a *App) noteJump(actor comp.Actor, inv keymap.Invocation) {
	switch inv.Action {
	case keymap.ActFirst, keymap.ActLast, keymap.ActMatchNext, keymap.ActMatchPrev, keymap.ActStarForward, keymap.ActStarBackward:
	default:
		return
	}
	if page, ok := a.comps[layout.RegPage].(comp.Actor); !ok || page != actor {
		return
	}
	if rt, s, v, ok := a.pageList(); ok {
		a.ist().marks.apply(markEdit{rt: rt, name: lastJump, pos: posOf(s, v), set: true})
	}
}

func (a *App) jumpMark(name rune) {
	if library.PinLetter(name) {
		ref, ok := a.lib.Marked(name)
		rt, routable := pane.RouteFor(ref)
		if !ok || !routable {
			a.notice(event.SevError, i18n.InputMsgMarkNotSet)
			return
		}
		a.dispatch(intent.Open{Route: rt})
		return
	}
	if name == '`' {
		name = lastJump
	}
	cur, _ := a.router.Current()
	rt, ok := markRoute(cur)
	st := a.ist()
	pos, set := st.marks.get(rt, name)
	if !ok || !set {
		a.notice(event.SevError, i18n.InputMsgMarkNotSet)
		return
	}
	_, s0, v0, hadRow := a.pageList()
	var from markPos
	if hadRow {
		from = posOf(s0, v0)
	}
	if h, ok := a.comps[layout.RegPage].(interface{ LeaveHero() }); ok {
		h.LeaveHero()
	}
	_, s, v, ok := a.pageList()
	if !ok {
		a.notice(event.SevError, i18n.InputMsgMarkNotSet)
		return
	}
	if hadRow {
		st.marks.apply(markEdit{rt: rt, name: lastJump, pos: from, set: true})
	}
	idx := min(pos.idx, max(v.Len-1, 0))
	if pos.item != "" && v.Len > 0 {
		refs := s.Refs(0, v.Len-1)
		if i := slices.IndexFunc(refs, func(r music.ItemRef) bool { return r.ID == pos.item }); i >= 0 {
			idx = i
		}
	}
	v.GoTo(idx)
	s.Touch()
	if a.focus.pane != layout.RegPage {
		a.setFocus(layout.RegPage)
	}
}

func (a *App) delMarks(arg string) {
	rt, ok := markRoute(func() intent.Route { r, _ := a.router.Current(); return r }())
	st := a.ist()
	if arg == "" {
		if !ok {
			return
		}
		for n := 'a'; n <= 'z'; n++ {
			if _, had := st.marks.get(rt, n); had {
				a.markChange(markEdit{rt: rt, name: n})
			}
		}
		return
	}
	for _, n := range arg {
		switch {
		case library.PinLetter(n):
			if ref, held := a.lib.Marked(n); held {
				a.dispatch(intent.Pin{Ref: ref, On: false})
			}
		case ok && (n >= 'a' && n <= 'z' || n == lastJump):
			if _, had := st.marks.get(rt, n); had {
				a.markChange(markEdit{rt: rt, name: n})
			}
		}
	}
}

func (a *App) marksContent(filter string) (help.Content, bool) {
	cat := a.env.Text
	g := help.Group{Title: cat.T(i18n.InputHelpMarksTitle)}
	want := func(n rune) bool { return filter == "" || strings.ContainsRune(filter, n) }
	if rt, s, v, ok := a.pageList(); ok {
		p := a.ist().marks.page(rt, false)
		names := []rune{}
		if p != nil {
			for n := range p.at {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		for _, n := range names {
			if !want(n) {
				continue
			}
			pos := p.at[n]
			label := strconv.Itoa(pos.idx + 1)
			if pos.idx < v.Len {
				if l := s.Labels(pos.idx, pos.idx); len(l) == 1 {
					label += "  " + l[0]
				}
			}
			g.Items = append(g.Items, help.Item{Keys: string(n), Text: label})
		}
	}
	pins, letters := a.lib.Pinned()
	order := make([]int, 0, len(pins))
	for i := range pins {
		if library.PinLetter(letters[i]) && want(letters[i]) {
			order = append(order, i)
		}
	}
	slices.SortFunc(order, func(x, y int) int { return int(letters[x]) - int(letters[y]) })
	for _, i := range order {
		g.Items = append(g.Items, help.Item{Keys: string(letters[i]), Text: pins[i].Title})
	}
	return help.Content{Title: cat.T(i18n.InputHelpMarksTitle), Groups: []help.Group{g}}, len(g.Items) > 0
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func (a *App) registersContent(filter string) (help.Content, bool) {
	cat := a.env.Text
	g := help.Group{Title: cat.T(i18n.InputHelpRegistersTitle)}
	regs := &a.ist().regs
	names := []rune{'"', '0'}
	for n := 'a'; n <= 'z'; n++ {
		names = append(names, n)
	}
	for _, n := range names {
		if filter != "" && !strings.ContainsRune(filter, n) && !strings.ContainsRune(filter, n-'a'+'A') {
			continue
		}
		e := regs.entry(n)
		if len(e.refs) == 0 {
			continue
		}
		shown := e.labels[:min(len(e.labels), 3)]
		text := strings.Join(shown, " · ")
		if len(e.labels) > len(shown) {
			text += " …"
		}
		g.Items = append(g.Items, help.Item{Keys: registerName(n), Text: cat.P(i18n.InputMsgRegisterItems, len(e.refs), strconv.Itoa(len(e.refs)), text)})
	}
	return help.Content{Title: cat.T(i18n.InputHelpRegistersTitle), Groups: []help.Group{g}}, len(g.Items) > 0
}
