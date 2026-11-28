package settings

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

const sentinel = "SENTINEL-settings-page"

func effWith(edit func(e *config.Effective)) *config.Effective {
	e := config.Defaults()
	edit(e)
	return e
}

func plain(lines []string) string { return ansi.Strip(strings.Join(lines, "\n")) }

func act(m *Model, env *comp.Env, a keymap.Action, n int) comp.Outcome {
	return m.Act(env, keymap.Invocation{Action: a, Count: n})
}

func patchOf(t *testing.T, o comp.Outcome) config.Patch {
	t.Helper()
	sc, ok := o.Intent.(intent.SetConfig)
	if !ok {
		t.Fatalf("no SetConfig intent: %+v", o)
	}
	return sc.Patch
}

func find(m *Model, p config.Path, k rowKind) int {
	for i, l := range m.lines {
		if !l.header && l.field.Path == p && l.field.Kind == k {
			return i
		}
	}
	return -1
}

type unstyled struct{ m *Model }

func (u *unstyled) Rev() uint64 { return u.m.Rev() }

func (u *unstyled) View(env *comp.Env, box comp.Box) []string {
	lines := u.m.View(env, box)
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}
	return out
}

func (u *unstyled) Handle(env *comp.Env, ev event.Event) comp.Effect { return u.m.Handle(env, ev) }

func (u *unstyled) Act(env *comp.Env, inv keymap.Invocation) comp.Outcome { return u.m.Act(env, inv) }

func (u *unstyled) Context() keymap.Context { return u.m.Context() }

func TestSettingsComponentContract(t *testing.T) {
	var invs []keymap.Invocation
	for _, a := range []keymap.Action{keymap.ActDown, keymap.ActUp, keymap.ActFirst, keymap.ActLast, keymap.ActHalfDown, keymap.ActPageUp,
		keymap.ActFoldToggle, keymap.ActFoldOpenAll, keymap.ActFoldCloseAll, keymap.ActSectionNext, keymap.ActSectionPrev,
		keymap.ActValueNext, keymap.ActValuePrev, keymap.ActApply, keymap.ActReset, keymap.ActScreenBottom} {
		invs = append(invs, keymap.Invocation{Action: a}, keymap.Invocation{Action: a, Count: 3})
	}
	comptest.Run(t, comptest.Spec{
		New: func(env *comp.Env) comp.Component { return &unstyled{New(env)} },
		Events: []event.Event{
			event.ConfigChanged{Areas: config.AreaSet(config.AreaTheme), Eff: config.Defaults()},
			event.TokenChanged{Source: event.TokenSecrets},
			event.TokenChanged{Source: event.TokenEnv, Withheld: true},
		},
		Invocations: invs,
		Hostile: func(s string) []event.Event {
			return []event.Event{event.ConfigChanged{Eff: effWith(func(e *config.Effective) {
				e.Backend.Cider.Storefront = s
				e.Backend.Cider.CAFile = s
				e.File = config.FileStatus{State: config.FileRejected, Reason: s}
				e.Warnings = []config.Warning{{Path: s, Key: i18n.SettingsWarnInvalid, Detail: s}}
			})}}
		},
	})
}

func TestTERM11_SettingsValuesAreFitAndSanitized(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	evil := "\x1b]52;c;AAAA\x07‮" + strings.Repeat("界", 80)
	m.Handle(env, event.ConfigChanged{Eff: effWith(func(e *config.Effective) {
		e.Backend.Cider.Storefront = evil
		e.Backend.Cider.CAFile = evil
		e.File = config.FileStatus{State: config.FileUnsafe, Reason: evil}
	})})
	act(m, env, keymap.ActFoldOpenAll, 0)
	for _, w := range []int{40, 60, 80, 120, 200} {
		box := comp.Box{W: w, H: 60, Focused: true}
		lines := m.View(env, box)
		for i, l := range lines {
			if got := ansi.StringWidth(l); got != w {
				t.Fatalf("width %d: line %d is %d cells: %q", w, i, got, l)
			}
		}
		if err := comptest.CheckEscapes(env, strings.Join(lines, "\n")); err != nil {
			t.Fatalf("width %d: %v", w, err)
		}
		if strings.Contains(plain(m.View(env, box)), "‮") {
			t.Fatal("bidi override reached the frame")
		}
	}
}

func TestNET05_TokenRowShowsOnlyItsSource(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	box := comp.Box{W: 120, H: 40}
	for src, want := range map[event.TokenSource]string{
		event.TokenNone: "not set", event.TokenEnv: "set · env", event.TokenEnvFile: "set · file", event.TokenSecrets: "set · secrets",
	} {
		m.Handle(env, event.TokenChanged{Source: src})
		row := plain([]string{m.row(env, m.lines[find(m, config.PathCiderAPIBase, rowToken)], false, false, 120)})
		if !strings.Contains(row, want) || strings.Contains(row, "•") || strings.Contains(row, sentinel) {
			t.Fatalf("token row %q", row)
		}
	}
	m.Handle(env, event.TokenChanged{Source: event.TokenSecrets, Withheld: true})
	if v := plain(m.View(env, box)); !strings.Contains(v, "token not sent to localhost:10767") {
		t.Fatalf("withheld token not explained:\n%s", v)
	}
}

func TestNET05_APIBaseShowsHostPortOnly(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	for raw, want := range map[string]string{
		"http://localhost:10767":    "localhost:10767",
		"https://cider.example:443": "https://cider.example:443",
	} {
		m.Handle(env, event.ConfigChanged{Eff: effWith(func(e *config.Effective) { e.Backend.Cider.APIBase = raw })})
		row := plain([]string{m.row(env, m.lines[find(m, config.PathCiderAPIBase, rowField)], false, false, 120)})
		if !strings.Contains(row, want) || (want == "localhost:10767" && strings.Contains(row, "http://")) {
			t.Fatalf("api row for %s: %q", raw, row)
		}
	}
	m.Handle(env, event.ConfigChanged{Eff: effWith(func(e *config.Effective) { e.Backend.Cider.APIBase = "http://10.0.0.5:10767" })})
	row := plain([]string{m.row(env, m.lines[find(m, config.PathCiderAPIBase, rowField)], false, false, 120)})
	if !strings.Contains(row, "plain http to a remote host") {
		t.Fatalf("remote http not warned: %q", row)
	}
}

func TestRemoteLyricsProvidersCarryAPrivacyNote(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	v := plain(m.View(env, comp.Box{W: 120, H: 60}))
	if !strings.Contains(v, "sends artist and title to lrclib.net") {
		t.Fatalf("privacy note missing:\n%s", v)
	}
}

func TestValueStepsEmitOnePatchForACount(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.move(find(m, config.PathKeysTimeoutLen, rowField))
	p := patchOf(t, act(m, env, keymap.ActValueNext, 5))
	if p.Path != config.PathKeysTimeoutLen || p.Value != "1500" {
		t.Fatalf("5l = %+v", p)
	}
	m.move(find(m, config.PathThemeMode, rowField))
	if p := patchOf(t, act(m, env, keymap.ActValuePrev, 1)); p.Value != "light" {
		t.Fatalf("h on system = %q", p.Value)
	}
	if p := patchOf(t, act(m, env, keymap.ActReset, 0)); !p.Reset {
		t.Fatal("dd did not reset")
	}
	m.move(find(m, config.PathLayoutCover, rowField))
	if p := patchOf(t, act(m, env, keymap.ActApply, 0)); p.Value != "false" {
		t.Fatalf("Enter on cover = %q", p.Value)
	}
	m.move(find(m, config.PathLyricsProviders, rowProvider) + 1)
	if p := patchOf(t, act(m, env, keymap.ActApply, 0)); p.Value != "backend,!lrclib,lyricsovh" {
		t.Fatalf("Enter on LRCLIB = %q", p.Value)
	}
	m.move(find(m, config.PathCiderAPIBase, rowToken))
	if o := act(m, env, keymap.ActReset, 0); o.Intent != nil {
		t.Fatal("dd on the token row changed config")
	}
}

func TestFoldsPersistThroughUI(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.fold(secKeys, true)
	var ui persist.UI
	m.SaveUI(&ui)
	n := New(env)
	n.LoadUI(ui)
	if n.closed != m.closed || find(n, config.PathKeysTimeoutLen, rowField) >= 0 {
		t.Fatalf("folds not restored: %b vs %b", n.closed, m.closed)
	}
}

func TestEnvBadgeNamesTheVariable(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, event.ConfigChanged{Eff: config.Resolve(config.Layer{}, func(k string) string {
		if k == "LAZYCIDER_THEME" {
			return "dark"
		}
		return ""
	})})
	row := plain([]string{m.row(env, m.lines[find(m, config.PathThemeMode, rowField)], false, false, 120)})
	if !strings.Contains(row, "[env LAZYCIDER_THEME]") {
		t.Fatalf("badge missing: %q", row)
	}
}

func TestFreshPageAsksForTheEffectiveConfig(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	e := m.Handle(env, event.RouteChanged{Route: intent.Route{Page: intent.PageSettings}})
	if sc, ok := e.Intent.(intent.SetConfig); !ok || sc.Patch.Path != config.PathVersion || sc.Patch.Value != "" {
		t.Fatalf("fresh page effect %+v", e)
	}
	m.Handle(env, event.ConfigChanged{Eff: config.Defaults()})
	if e := m.Handle(env, event.RouteChanged{Route: intent.Route{Page: intent.PageSettings}}); e.Intent != nil {
		t.Fatal("asked again after the config arrived")
	}
}

func key(s string) tea.KeyMsg {
	switch s {
	case "<CR>":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "<Esc>":
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestBackendRowIsStagedUntilEnter(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.move(find(m, config.PathBackendKind, rowField))
	if o := act(m, env, keymap.ActValueNext, 1); o.Intent != nil || !o.Handled {
		t.Fatalf("l on backend applied at once: %+v", o)
	}
	row := plain([]string{m.row(env, m.lines[m.cursor], true, true, 120)})
	if !strings.Contains(row, "MPD") || !strings.Contains(row, "Enter to apply") {
		t.Fatalf("staged row %q", row)
	}
	if p := patchOf(t, act(m, env, keymap.ActApply, 0)); p.Path != config.PathBackendKind || p.Value != "mpd" {
		t.Fatalf("Enter applied %+v", p)
	}
	act(m, env, keymap.ActValueNext, 2)
	act(m, env, keymap.ActDown, 1)
	act(m, env, keymap.ActUp, 1)
	if o := act(m, env, keymap.ActApply, 0); o.Intent != nil {
		t.Fatalf("moving off did not drop the staged value: %+v", o)
	}
}

func TestTextRowEditorValidatesBeforeApplying(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.move(find(m, config.PathCiderStorefront, rowField))
	act(m, env, keymap.ActEdit, 0)
	if !m.Editing() {
		t.Fatal("cc did not open the editor")
	}
	for _, k := range []string{"x", "y", "z", "<CR>"} {
		if o := m.EditKey(env, key(k)); o.Intent != nil {
			t.Fatalf("invalid storefront applied: %+v", o)
		}
	}
	if !m.Editing() || m.ed.err == "" {
		t.Fatal("invalid value closed the editor without an error")
	}
	m.EditKey(env, tea.KeyMsg{Type: tea.KeyCtrlU})
	m.EditKey(env, key("j"))
	m.EditKey(env, key("p"))
	p := patchOf(t, m.EditKey(env, key("<CR>")))
	if p.Path != config.PathCiderStorefront || p.Value != "jp" || m.Editing() {
		t.Fatalf("submit %+v editing=%v", p, m.Editing())
	}
}

func TestEscapeKeepsADraftThatMovingDrops(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	at := find(m, config.PathCiderCAFile, rowField)
	m.move(at)
	act(m, env, keymap.ActInsert, 0)
	m.EditKey(env, key("/etc/ca.pem"))
	m.EditKey(env, key("<Esc>"))
	row := plain([]string{m.row(env, m.lines[at], true, true, 120)})
	if m.Editing() || !strings.Contains(row, "/etc/ca.pem") || !strings.Contains(row, "[not applied]") {
		t.Fatalf("draft row %q", row)
	}
	act(m, env, keymap.ActDown, 1)
	row = plain([]string{m.row(env, m.lines[at], false, true, 120)})
	if strings.Contains(row, "/etc/ca.pem") || strings.Contains(row, "[not applied]") {
		t.Fatalf("draft survived moving off: %q", row)
	}
}

func TestEnvLockedRowsDoNotOpenTheEditor(t *testing.T) {
	env := comptest.Env()
	m := New(env)
	m.Handle(env, event.ConfigChanged{Eff: config.Resolve(config.Layer{}, func(k string) string {
		if k == "CIDER_API_BASE" {
			return "http://localhost:10767"
		}
		return ""
	})})
	m.move(find(m, config.PathCiderAPIBase, rowField))
	act(m, env, keymap.ActEdit, 0)
	if m.Editing() {
		t.Fatal("editor opened on an env-locked row")
	}
	m.move(find(m, config.PathCiderAPIBase, rowToken))
	act(m, env, keymap.ActEdit, 0)
	if m.Editing() {
		t.Fatal("editor opened on the token row")
	}
}
