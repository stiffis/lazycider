package settings

import (
	"math/bits"
	"net/url"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/text"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

const foldPrefix = "settings."

type line struct {
	header bool
	sec    secID
	field  Field
	item   int
	idx    int
}

type Model struct {
	rev    uint64
	eff    *config.Effective
	token  event.TokenChanged
	caps   caps.Set
	closed uint16
	cursor int
	top    int
	height int
	lines  []line
	known  bool
	stage  stage
	ed     editor
}

func New(env *comp.Env) *Model {
	m := &Model{rev: 1, eff: config.Defaults(), closed: 1 << secDiagnostics}
	if env != nil {
		m.caps = env.Caps
	}
	m.rebuild()
	return m
}

func (m *Model) Rev() uint64 { return m.rev }

func (m *Model) Kinds() []event.Kind {
	return []event.Kind{event.KindConfigChanged, event.KindTokenChanged, event.KindCapsChanged, event.KindRouteChanged}
}

func (m *Model) Context() keymap.Context { return keymap.CtxSettings }

func (m *Model) touch() { m.rev++ }

func (m *Model) Handle(env *comp.Env, ev event.Event) comp.Effect {
	switch ev := ev.(type) {
	case event.RouteChanged:
		if !m.known && ev.Route.Page == intent.PageSettings {
			return comp.Effect{Intent: intent.SetConfig{Patch: config.Patch{Path: config.PathVersion}}}
		}
	case event.ConfigChanged:
		if ev.Eff != nil {
			m.known = true
			m.eff = ev.Eff
			if len(ev.Eff.Warnings) > 0 {
				m.closed &^= 1 << secDiagnostics
			}
			m.rebuild()
			m.touch()
		}
	case event.TokenChanged:
		if ev != m.token {
			m.token = ev
			m.touch()
		}
	case event.CapsChanged:
		if ev.Caps != m.caps {
			m.caps = ev.Caps
			m.touch()
		}
	}
	return comp.Effect{}
}

func (m *Model) SaveUI(ui *persist.UI) {
	for s := secID(0); s < secCount; s++ {
		if m.closed&(1<<s) != 0 {
			ui.Folds = append(ui.Folds, foldPrefix+sectionName(s))
		}
	}
}

func (m *Model) LoadUI(ui persist.UI) {
	var closed uint16
	found := false
	for _, f := range ui.Folds {
		name, ok := strings.CutPrefix(f, foldPrefix)
		if !ok {
			continue
		}
		for s := secID(0); s < secCount; s++ {
			if sectionName(s) == name {
				closed |= 1 << s
				found = true
			}
		}
	}
	if found {
		m.closed = closed
		m.rebuild()
		m.touch()
	}
}

func (m *Model) sectionFields(s secID) []Field {
	switch s {
	case secConnection:
		return connectionFields(m.eff.Backend.Kind)
	case secLyrics:
		out := make([]Field, len(m.eff.LyricsProviders()))
		for i := range out {
			out[i] = Field{Path: config.PathLyricsProviders, Kind: rowProvider, Help: i18n.SettingsHelpLyrics, Option: "lyricsproviders"}
		}
		return out
	case secLayout:
		out := append([]Field(nil), Registry()[secLayout]...)
		for range m.eff.Layout.Sections {
			out = append(out, Field{Path: config.PathLayoutSections, Kind: rowSectionItem, Help: i18n.SettingsHelpSections, Option: "sections"})
		}
		return out
	}
	return Registry()[s]
}

func (m *Model) rebuild() {
	m.lines = m.lines[:0]
	for s := secID(0); s < secCount; s++ {
		m.lines = append(m.lines, line{header: true, sec: s, idx: len(m.lines)})
		if m.closed&(1<<s) != 0 {
			continue
		}
		item := 0
		for _, f := range m.sectionFields(s) {
			l := line{sec: s, field: f, idx: len(m.lines)}
			if f.Kind == rowProvider || f.Kind == rowSectionItem {
				l.item = item
				item++
			}
			m.lines = append(m.lines, l)
		}
	}
	m.cursor = min(m.cursor, len(m.lines)-1)
}

func (m *Model) move(to int) {
	to = max(0, min(to, len(m.lines)-1))
	if to != m.cursor {
		m.drop()
		m.cursor = to
		m.touch()
	}
}

func (m *Model) header(dir int, n int) {
	i := m.cursor
	for ; n > 0; n-- {
		for j := i + dir; j >= 0 && j < len(m.lines); j += dir {
			if m.lines[j].header {
				i = j
				break
			}
		}
	}
	m.move(i)
}

func (m *Model) fold(s secID, close bool) {
	bit := uint16(1) << s
	if (m.closed&bit != 0) == close {
		return
	}
	m.drop()
	m.closed ^= bit
	m.rebuild()
	for i, l := range m.lines {
		if l.header && l.sec == s {
			m.cursor = i
		}
	}
	m.touch()
}

func (m *Model) foldAll(close bool) {
	m.drop()
	m.closed = 0
	if close {
		m.closed = 1<<secCount - 1
	}
	sec := m.lines[m.cursor].sec
	m.rebuild()
	for i, l := range m.lines {
		if l.header && l.sec == sec {
			m.cursor = i
		}
	}
	m.touch()
}

func (m *Model) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome {
	n := inv.N()
	page := max(m.height-1, 1)
	cur := m.lines[m.cursor]
	switch inv.Action {
	case keymap.ActDown:
		m.move(m.cursor + n)
	case keymap.ActUp:
		m.move(m.cursor - n)
	case keymap.ActFirst:
		m.move(max(inv.Count, 1) - 1)
	case keymap.ActLast:
		if inv.Count > 0 {
			m.move(inv.Count - 1)
		} else {
			m.move(len(m.lines) - 1)
		}
	case keymap.ActHalfDown:
		m.move(m.cursor + max(page/2, 1)*n)
	case keymap.ActHalfUp:
		m.move(m.cursor - max(page/2, 1)*n)
	case keymap.ActPageDown:
		m.move(m.cursor + page*n)
	case keymap.ActPageUp:
		m.move(m.cursor - page*n)
	case keymap.ActScreenTop:
		m.move(m.top)
	case keymap.ActScreenMiddle:
		m.move(m.top + page/2)
	case keymap.ActScreenBottom:
		m.move(m.top + page - 1)
	case keymap.ActSectionNext, keymap.ActFoldNext:
		m.header(1, n)
	case keymap.ActSectionPrev, keymap.ActFoldPrev:
		m.header(-1, n)
	case keymap.ActFoldToggle:
		m.fold(cur.sec, m.closed&(1<<cur.sec) == 0)
	case keymap.ActFoldOpen:
		m.fold(cur.sec, false)
	case keymap.ActFoldClose:
		m.fold(cur.sec, true)
	case keymap.ActFoldOpenAll:
		m.foldAll(false)
	case keymap.ActFoldCloseAll:
		m.foldAll(true)
	case keymap.ActValueNext, keymap.ActIncrement:
		return m.step(cur, n)
	case keymap.ActValuePrev, keymap.ActDecrement:
		return m.step(cur, -n)
	case keymap.ActApply:
		if cur.header {
			m.fold(cur.sec, m.closed&(1<<cur.sec) == 0)
			break
		}
		return m.apply(cur)
	case keymap.ActEdit:
		return m.openEditor(cur, true)
	case keymap.ActInsert:
		return m.openEditor(cur, false)
	case keymap.ActReset:
		if cur.header || cur.field.Kind == rowToken || cur.field.Kind >= rowFile {
			return comp.Outcome{Handled: true}
		}
		return set(config.Patch{Path: cur.field.Path, Reset: true})
	default:
		return comp.Outcome{}
	}
	return comp.Outcome{Handled: true}
}

func set(p config.Patch) comp.Outcome {
	return comp.Outcome{Handled: true, Effect: comp.Effect{Intent: intent.SetConfig{Patch: p}}}
}

func (m *Model) step(l line, n int) comp.Outcome {
	if l.header {
		m.fold(l.sec, n < 0)
		return comp.Outcome{Handled: true}
	}
	if l.field.Kind != rowField {
		return comp.Outcome{Handled: true}
	}
	p := l.field.Path
	if staged(p) {
		return m.stageStep(l, n)
	}
	spec := config.SpecOf(p)
	s := &m.eff.Settings
	cur := config.Format(s, p)
	switch spec.Kind {
	case config.KindEnum:
		i := 0
		for j, v := range spec.Values {
			if v == cur {
				i = j
			}
		}
		k := len(spec.Values)
		return set(config.Patch{Path: p, Value: spec.Values[((i+n)%k+k)%k]})
	case config.KindBool:
		return set(config.Patch{Path: p, Value: strconv.FormatBool(n > 0)})
	case config.KindInt, config.KindWidth:
		v, err := strconv.Atoi(cur)
		if err != nil {
			v = spec.Min
			if n < 0 {
				v = spec.Max
			}
		} else {
			v = max(spec.Min, min(spec.Max, v+n*max(spec.Step, 1)))
		}
		return set(config.Patch{Path: p, Value: strconv.Itoa(v)})
	}
	return comp.Outcome{Handled: true}
}

func (m *Model) apply(l line) comp.Outcome {
	s := &m.eff.Settings
	if m.stage.on && m.stage.line == m.cursor {
		return m.applyStage()
	}
	if m.textRow(l) {
		return m.openEditor(l, false)
	}
	switch l.field.Kind {
	case rowProvider:
		return set(config.Patch{Path: l.field.Path, Value: toggleList(m.eff.LyricsProviders(), l.item)})
	case rowSectionItem:
		return set(config.Patch{Path: l.field.Path, Value: toggleList(s.Layout.Sections, l.item)})
	case rowField:
		switch config.SpecOf(l.field.Path).Kind {
		case config.KindBool:
			return set(config.Patch{Path: l.field.Path, Value: strconv.FormatBool(config.Format(s, l.field.Path) != "true")})
		case config.KindEnum:
			return m.step(l, 1)
		}
	}
	return comp.Outcome{Handled: true}
}

func toggleList(ts []config.Toggle, i int) string {
	var b strings.Builder
	for j, t := range ts {
		if j > 0 {
			b.WriteByte(',')
		}
		if t.On == (j == i) {
			b.WriteByte('!')
		}
		b.WriteString(t.ID)
	}
	return b.String()
}

func displayBase(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme == "https" {
		return "https://" + u.Host
	}
	return u.Host
}

func insecure(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "http" && !config.IsLoopback(u.Hostname())
}

type cells struct {
	label, value, note, badge, short string
	warn, edit                       bool
}

func (m *Model) cellsFor(env *comp.Env, l line, focused bool) cells {
	t := env.Text
	s := &m.eff.Settings
	f := l.field
	c := cells{label: t.T(f.Label)}
	switch f.Kind {
	case rowToken:
		c.value = t.T([...]i18n.Key{i18n.SettingsTokenNotSet, i18n.SettingsTokenSetEnv, i18n.SettingsTokenSetFile, i18n.SettingsTokenSetSecrets}[min(int(m.token.Source), 3)])
		if m.token.Withheld {
			c.note, c.warn = t.F(i18n.BackendTokenWithheld, displayBase(s.Backend.Cider.APIBase)), true
		}
		return c
	case rowProvider:
		ps := m.eff.LyricsProviders()
		if l.item >= len(ps) {
			return c
		}
		p := ps[l.item]
		c.label = strconv.Itoa(l.item+1) + "  " + providerLabel(p.ID)
		if p.ID == "backend" {
			c.label = strconv.Itoa(l.item+1) + "  " + t.T(backendName(s.Backend.Kind))
		}
		c.value = mark(p.On)
		if host := providerHost(p.ID); host != "" && p.On {
			c.note = t.F(i18n.SettingsNotePrivacy, host)
		}
		return c
	case rowSectionItem:
		if l.item < len(s.Layout.Sections) {
			sec := s.Layout.Sections[l.item]
			c.label, c.value = "   "+sec.ID, mark(sec.On)
		}
		return c
	case rowFile:
		c.value = fileState(t, m.eff.File)
		return c
	case rowWarning:
		c.value = strconv.Itoa(len(m.eff.Warnings))
		return c
	case rowCaps:
		c.value = t.P(i18n.SettingsNoteCaps, bits.OnesCount64(uint64(m.caps)))
		return c
	}
	spec := config.SpecOf(f.Path)
	v := config.Format(s, f.Path)
	switch {
	case f.Path == config.PathCiderAPIBase:
		v = displayBase(s.Backend.Cider.APIBase)
		if insecure(s.Backend.Cider.APIBase) {
			c.note, c.warn = t.T(i18n.SettingsNoteInsecure), true
		}
	case spec.Kind == config.KindBool:
		v = onOff(t, v == "true")
	case v == "auto":
		v = t.T(i18n.SettingsAuto)
	}
	if f.Path == config.PathBackendKind {
		v = t.T(backendName(v))
		if m.stage.on && m.stage.line == l.idx {
			v = t.T(backendName(m.stage.value))
		}
	}
	if f.Path == config.PathLanguage && s.Language == "auto" {
		c.note = t.F(i18n.SettingsAutoResolved, t.Lang())
	}
	if f.Path == config.PathThemeFamily && s.Theme.Family == config.FamilyTerminal {
		c.note = t.T(i18n.SettingsNoteTerminalFamily)
	}
	if f.Path == config.PathThemeMode && m.eff.NoColor {
		c.note = t.T(i18n.SettingsNoteNoColor)
	}
	if m.stage.on && m.stage.line == l.idx {
		c.note = t.T(i18n.SettingsBadgeStaged)
	}
	if focused && spec.Kind == config.KindEnum {
		v = "‹ " + v + " ›"
	}
	c.value = v
	if m.ed.line == l.idx && (m.ed.open || m.ed.draft) && m.ed.path == f.Path {
		c.value, c.edit = m.ed.in.Value(), m.ed.open
		if m.ed.draft {
			c.note = t.T(i18n.SettingsBadgeDraft)
		}
		if m.ed.err != "" {
			c.note, c.warn = m.ed.err, true
		}
	}
	if m.eff.SourceOf(f.Path) == config.SourceEnv {
		c.badge = t.F(i18n.SettingsBadgeEnv, m.eff.EnvName[f.Path])
		c.short = "[" + t.Short(i18n.SettingsBadgeEnv) + "]"
	}
	return c
}

func mark(on bool) string {
	if on {
		return "✓"
	}
	return "✗"
}

func onOff(t *i18n.Catalog, on bool) string {
	if on {
		return t.T(i18n.SettingsOn)
	}
	return t.T(i18n.SettingsOff)
}

func fileState(t *i18n.Catalog, f config.FileStatus) string {
	switch f.State {
	case config.FileLoaded:
		return t.T(i18n.SettingsFileLoaded)
	case config.FileManaged:
		return t.T(i18n.SettingsFileManaged)
	case config.FileNewer:
		return t.T(i18n.SettingsFileNewer)
	case config.FileRejected:
		return t.F(i18n.SettingsFileRejected, f.Reason)
	case config.FileUnsafe:
		return t.F(i18n.SettingsFileUnsafe, f.Reason)
	}
	return t.T(i18n.SettingsFileAbsent)
}

func (m *Model) headerText(env *comp.Env, s secID) string {
	k := sectionKey(s)
	if s == secConnection {
		return env.Text.F(k, env.Text.T(backendName(m.eff.Backend.Kind)))
	}
	return env.Text.T(k)
}

func (m *Model) helpText(env *comp.Env) string {
	l := m.lines[m.cursor]
	if l.header {
		return ""
	}
	if m.ed.open {
		return l.field.Path.String() + " · " + env.Text.T(i18n.SettingsLabelEditing)
	}
	h := env.Text.T(l.field.Help)
	if l.field.Option != "" && l.field.Kind != rowToken {
		h += "   :set " + l.field.Option + "="
	}
	if l.field.Path != config.PathVersion && l.field.Kind < rowFile {
		h = l.field.Path.String() + " · " + h
	}
	return h
}

func (m *Model) View(env *comp.Env, box comp.Box) []string {
	if box.H <= 0 || box.W <= 0 {
		return nil
	}
	th := env.Theme
	out := make([]string, 0, box.H)
	w := box.W
	title := " " + env.Text.T(i18n.SettingsTitle)
	file := text.Truncate(config.FileName+" · "+fileState(env.Text, m.eff.File), max(w/2, 1)) + " "
	if text.Width(title)+text.Width(file)+1 <= w {
		out = append(out, th.Paint(theme.SectionHeader, title)+text.Pad("", w-text.Width(title)-text.Width(file))+th.Paint(theme.TextMuted, file))
	} else {
		out = append(out, th.Paint(theme.SectionHeader, text.Fit(title, w)))
	}
	if box.H >= 2 {
		out = append(out, th.Paint(theme.Divider, strings.Repeat("─", w)))
	}
	foot := 0
	if box.H >= 6 {
		foot = 2
	}
	body := box.H - len(out) - foot
	m.height = max(body, 1)
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+body {
		m.top = m.cursor - body + 1
	}
	m.top = max(0, min(m.top, len(m.lines)-body))
	for i := 0; i < body; i++ {
		j := m.top + i
		if j >= len(m.lines) {
			out = append(out, text.Pad("", w))
			continue
		}
		out = append(out, m.row(env, m.lines[j], j == m.cursor, box.Focused, w))
	}
	if foot == 2 {
		out = append(out, th.Paint(theme.TextMuted, text.Fit(" "+m.helpText(env), w)))
		out = append(out, th.Paint(theme.KeyHint, text.Fit(" "+env.Text.T(i18n.SettingsHints), w)))
	}
	return out
}

func (m *Model) row(env *comp.Env, l line, cursor, focused bool, w int) string {
	th := env.Theme
	if l.header {
		g := "▾ "
		if m.closed&(1<<l.sec) != 0 {
			g = "▸ "
		}
		s := text.Fit(g+m.headerText(env, l.sec), max(w-1, 0))
		if cursor && focused {
			return m.mark(th, true) + th.Paint(theme.Selection, s)
		}
		return m.mark(th, false) + th.Paint(theme.SectionHeader, s)
	}
	c := m.cellsFor(env, l, cursor)
	indent := 5
	lw := min(28, max((w-indent)*2/5, 8))
	room := max(w-indent-lw-1, 1)
	vw := min(18, room)
	if c.note == "" && (c.edit || text.Width(c.value) > vw) {
		vw = max(vw, room-text.Width(c.badge)-1)
	}
	rest := w - indent - lw - 1 - vw
	label := c.label + " "
	if pad := lw - text.Width(label); pad > 1 {
		label += strings.Repeat(".", pad-1) + " "
	}
	var b strings.Builder
	b.WriteString(m.mark(th, cursor && focused))
	b.WriteString(text.Pad("", indent-1))
	b.WriteString(th.Paint(theme.FieldLabel, text.Fit(label, lw)))
	b.WriteByte(' ')
	vrole := theme.FieldValue
	if cursor {
		vrole = theme.FieldValueFocused
		if focused {
			vrole = theme.Selection
		}
	}
	if c.edit {
		c.value = m.editValue(vw)
	}
	b.WriteString(th.Paint(vrole, text.Fit(c.value, vw)))
	if rest > 0 {
		b.WriteString(m.tail(th, c, rest))
	}
	return b.String()
}

func (m *Model) mark(th *theme.Theme, on bool) string {
	if on {
		return th.Paint(theme.FocusMark, "█")
	}
	return " "
}

func (m *Model) tail(th *theme.Theme, c cells, w int) string {
	badge := ""
	if c.badge != "" {
		badge = " " + c.badge
	}
	if text.Width(badge) >= w && c.short != "" {
		badge = " " + c.short
	}
	if text.Width(badge) >= w {
		badge = ""
	}
	nw := w - text.Width(badge)
	note := ""
	if c.note != "" && nw > 2 {
		note = text.Fit(" "+c.note, nw)
	} else {
		note = text.Pad("", nw)
	}
	nrole := theme.TextMuted
	if c.warn {
		nrole = theme.Warning
	}
	return th.Paint(nrole, note) + th.Paint(theme.FieldSourceBadge, badge)
}

var (
	_ comp.Subscriber = (*Model)(nil)
	_ comp.Actor      = (*Model)(nil)
	_ comp.Persister  = (*Model)(nil)
)
