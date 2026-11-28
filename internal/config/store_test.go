package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/i18n"
)

func envMap(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

func parentWith(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	parent := t.TempDir()
	if body == "" {
		return parent
	}
	dir := filepath.Join(parent, DirName)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, FileName)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return parent
}

func open(t *testing.T, parent string, env map[string]string) (*Store, *Effective) {
	t.Helper()
	s := OpenStore(parent, envMap(env))
	t.Cleanup(func() { s.Close() })
	return s, s.Load()
}

func hasWarning(e *Effective, key i18n.Key, path string) bool {
	for _, w := range e.Warnings {
		if w.Key == key && (path == "" || w.Path == path) {
			return true
		}
	}
	return false
}

func TestConfigAbsentFileGivesDefaultsAndCreatesNothing(t *testing.T) {
	parent := t.TempDir()
	s, e := open(t, parent, nil)
	if e.File.State != FileAbsent || e.Theme.Mode != ModeSystem || e.Backend.Cider.APIBase != "http://localhost:10767" {
		t.Fatalf("defaults: %+v", e.File)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(parent, DirName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("an idle load and save created the config dir")
	}
}

func TestConfigEnvBeatsFileAndInvalidEnvIsSkipped(t *testing.T) {
	parent := parentWith(t, `{"version":1,"theme":{"mode":"dark","family":"gruvbox"},"polling":{"profile":"saver"}}`, 0o600)
	_, e := open(t, parent, map[string]string{"LAZYCIDER_THEME": "light", "LAZYCIDER_POLLING": "turbo"})
	if e.Theme.Mode != ModeLight || e.SourceOf(PathThemeMode) != SourceEnv || e.EnvName[PathThemeMode] != "LAZYCIDER_THEME" {
		t.Fatalf("env did not win: %v %v", e.Theme.Mode, e.SourceOf(PathThemeMode))
	}
	if e.Theme.Family != FamilyGruvbox || e.SourceOf(PathThemeFamily) != SourceFile {
		t.Fatal("file value lost")
	}
	if e.Polling.Profile != ProfileSaver || !hasWarning(e, i18n.SettingsWarnEnvInvalid, "polling.profile") {
		t.Fatalf("invalid env not skipped with a warning: %v %+v", e.Polling.Profile, e.Warnings)
	}
}

func TestConfigEnvLockRefusesEdits(t *testing.T) {
	s, e := open(t, t.TempDir(), map[string]string{"CIDER_API_BASE": "http://127.0.0.1:1"})
	_, _, err := s.Apply(e, Patch{Path: PathCiderAPIBase, Value: "http://localhost:2"})
	var le *EnvLockError
	if !errors.As(err, &le) || le.Name != "CIDER_API_BASE" {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigFieldRejectedKeepsTheRest(t *testing.T) {
	parent := parentWith(t, `{"theme":{"mode":"neon","family":"term"},"keys":{"timeoutlen":"x","whichkey":false},"layout":{"sidebarWidth":99}}`, 0o600)
	_, e := open(t, parent, nil)
	if e.Theme.Mode != ModeSystem || !hasWarning(e, i18n.SettingsWarnInvalid, "theme.mode") {
		t.Fatalf("bad enum: %v %+v", e.Theme.Mode, e.Warnings)
	}
	if e.Theme.Family != FamilyTerminal || e.Keys.WhichKey || e.Keys.TimeoutLen != 1000 {
		t.Fatalf("rest of the file: %+v", e.Keys)
	}
	if !hasWarning(e, i18n.SettingsWarnInvalid, "layout.sidebarWidth") || !e.Layout.SidebarWidth.Auto {
		t.Fatal("out of range width accepted")
	}
}

func TestConfigUnknownKeysAreListedSanitisedAndCapped(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"keymap":{},"theme":{"mode":"dark","glyphs":1},"evil\u001b[2J":1`)
	for i := range 20 {
		b.WriteString(`,"k` + string(rune('a'+i)) + `":1`)
	}
	b.WriteString(`,"lyrics":{"providers":[{"id":"genius","enabled":true},{"id":"lrclib","enabled":false}]}}`)
	_, e := open(t, parentWith(t, b.String(), 0o600), nil)
	n := 0
	for _, w := range e.Warnings {
		if w.Key == i18n.SettingsWarnUnknownKey {
			n++
			if strings.ContainsRune(w.Detail, 0x1b) {
				t.Fatalf("unsanitised key %q", w.Detail)
			}
		}
	}
	if n != maxUnknown {
		t.Fatalf("%d unknown-key warnings, want %d", n, maxUnknown)
	}
	if e.Theme.Mode != ModeDark || formatToggles(e.Lyrics) != "!lrclib,backend,lyricsovh" {
		t.Fatalf("known keys: %v %q", e.Theme.Mode, formatToggles(e.Lyrics))
	}
}

func TestConfigWholeFileRejectionIsPreservedUntilConfirmed(t *testing.T) {
	for _, body := range []string{`{"theme":`, `[1,2]`, `{"version":0}`, `{"version":"1"}`, `{} {}`} {
		parent := parentWith(t, body, 0o600)
		s, e := open(t, parent, nil)
		if e.File.State != FileRejected || e.Theme.Mode != ModeSystem {
			t.Fatalf("%s: state %v", body, e.File.State)
		}
		e2, _, err := s.Apply(e, Patch{Path: PathThemeMode, Value: "dark"})
		if err != nil || e2.Theme.Mode != ModeDark {
			t.Fatalf("%s: session edit refused: %v", body, err)
		}
		if err := s.Save(); !errors.Is(err, ErrRejected) {
			t.Fatalf("%s: save over a rejected file: %v", body, err)
		}
		p := filepath.Join(parent, DirName, FileName)
		if got, _ := os.ReadFile(p); string(got) != body {
			t.Fatalf("%s: rejected file modified", body)
		}
		if err := s.ReplaceRejected(); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(filepath.Join(parent, DirName, RejectedName)); string(got) != body {
			t.Fatalf("%s: backup slot holds %q", body, got)
		}
		if _, again := open(t, parent, nil); again.Theme.Mode != ModeDark || again.File.State != FileLoaded {
			t.Fatalf("%s: replacement not loaded: %v", body, again.File.State)
		}
	}
}

func TestConfigNewerVersionIsReadOnly(t *testing.T) {
	s, e := open(t, parentWith(t, `{"version":2,"theme":{"mode":"light"},"future":true}`, 0o600), nil)
	if e.File.State != FileNewer || e.Theme.Mode != ModeLight || hasWarning(e, i18n.SettingsWarnUnknownKey, "") {
		t.Fatalf("newer: %v %v", e.File.State, e.Warnings)
	}
	if _, _, err := s.Apply(e, Patch{Path: PathThemeMode, Value: "dark"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("save: %v", err)
	}
}

func TestConfigReadableFileIsTightened(t *testing.T) {
	parent := parentWith(t, `{"version":1}`, 0o644)
	_, e := open(t, parent, nil)
	if !hasWarning(e, i18n.SettingsWarnTightened, "") {
		t.Fatal("no tightened notice")
	}
	if fi, _ := os.Stat(filepath.Join(parent, DirName, FileName)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
	if _, e := open(t, parentWith(t, `{"version":1}`, 0o666), nil); e.File.State != FileUnsafe {
		t.Fatalf("world-writable file: %v", e.File.State)
	}
}

func TestREQ02FS_ManagedConfigIsSessionOnly(t *testing.T) {
	parent := parentWith(t, "", 0)
	dir := filepath.Join(parent, DirName)
	os.Mkdir(dir, 0o700)
	target := filepath.Join(t.TempDir(), "dotfiles.json")
	os.WriteFile(target, []byte(`{"theme":{"mode":"dark"}}`), 0o644)
	if err := os.Symlink(target, filepath.Join(dir, FileName)); err != nil {
		t.Fatal(err)
	}
	s, e := open(t, parent, nil)
	if e.File.State != FileManaged || e.Theme.Mode != ModeDark {
		t.Fatalf("managed: %v %v", e.File.State, e.Theme.Mode)
	}
	if _, _, err := s.Apply(e, Patch{Path: PathThemeMode, Value: "light"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("save: %v", err)
	}
	if li, _ := os.Lstat(filepath.Join(dir, FileName)); li.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the managed link was replaced")
	}
}

func TestREQ02FS_ManagedFIFOConfigFallsBackToDefaults(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, DirName)
	os.Mkdir(dir, 0o700)
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	os.Symlink(fifo, filepath.Join(dir, FileName))
	start := time.Now()
	_, e := open(t, parent, nil)
	if time.Since(start) > time.Second {
		t.Fatalf("load took %v", time.Since(start))
	}
	if e.File.State != FileUnsafe || e.Theme.Mode != ModeSystem {
		t.Fatalf("fifo: %v", e.File.State)
	}
}

func TestREQ03RES_ProfileClamps(t *testing.T) {
	hostile := Cadence{Playing: time.Nanosecond, Paused: -time.Second, Stopped: time.Hour, Blurred: 0, Slow: time.Millisecond, Queue: time.Millisecond, Cover: 0, Frame: time.Microsecond, BackoffMax: 0}
	c := ClampCadence(hostile)
	if c.Playing != MinPoll || c.Paused != MinPoll || c.Stopped != MaxPoll || c.Blurred != MinPoll {
		t.Fatalf("poll clamps: %+v", c)
	}
	if c.Slow != MinOnChange || c.Queue != MinOnChange || c.Cover != 0 || c.Frame != MinFrame || c.BackoffMax != MinBackoffMax {
		t.Fatalf("other clamps: %+v", c)
	}
	if ClampCadence(c) != c {
		t.Fatal("clamp is not idempotent")
	}
	refused := []Patch{
		{Path: PathKeysTimeoutLen, Value: "10"},
		{Path: PathKeysTimeoutLen, Value: "99999"},
		{Path: PathArtworkCacheMaxMB, Value: "5000"},
		{Path: PathArtworkCacheMaxMB, Value: "-1"},
		{Path: PathLayoutSidebarWidth, Value: "17"},
		{Path: PathLayoutRightWidth, Value: "65"},
		{Path: PathLyricsProviders, Value: "lrclib,lrclib,lrclib,lrclib,lrclib,lrclib,lrclib,lrclib,lrclib"},
		{Path: PathLyricsProviders, Value: "genius"},
		{Path: PathCiderAPIBase, Value: "ftp://localhost:1"},
		{Path: PathCiderAPIBase, Value: "http://10.0.0.1:10767"},
		{Path: PathCiderAPIBase, Value: "http://user:pw@localhost:1"},
	}
	for _, p := range refused {
		if _, err := Validate(p.Path, p.Value, &Settings{}); err == nil {
			t.Errorf("%s=%q accepted", p.Path, p.Value)
		}
	}
	if v, err := Validate(PathCiderAPIBase, "http://10.0.0.1:10767/", &Settings{Backend: BackendSettings{Cider: CiderSettings{AllowInsecureRemote: true}}}); err != nil || v != "http://10.0.0.1:10767" {
		t.Errorf("allowInsecureRemote: %q %v", v, err)
	}
	for _, total := range []int{40, 60, 80, 120, 200} {
		l := LayoutSettings{SidebarWidth: Width{Cols: 48}, RightWidth: Width{Cols: 64}}
		sb, rw := ClampWidths(total, l)
		if total >= 18+24+CentreMin && total-sb-rw < CentreMin {
			t.Errorf("total %d: centre %d", total, total-sb-rw)
		}
		if sb < 18 || rw < 24 {
			t.Errorf("total %d: widths %d %d under the minimums", total, sb, rw)
		}
	}
}

func TestConfigValidBaseAgreesWithHTTPX(t *testing.T) {
	for _, raw := range []string{
		"http://localhost:10767", "https://cider.example", "http://[::1]:10767/", "http://localhost:0",
		"http://localhost:", "http://0.0.0.0:1", "http://h/x", "http://h?x", "mailto:x", "http://", "http://u@h",
		"http://h:65536", "https://h:443", " http://h", "http://h\x00",
	} {
		_, a := ValidBase(raw, true)
		_, b := httpx.ParseBase(raw)
		if (a == nil) != (b == nil) {
			t.Errorf("%q: config %v, httpx %v", raw, a, b)
		}
	}
}

func TestConfigIdleSaveWritesNothing(t *testing.T) {
	parent := t.TempDir()
	s, e := open(t, parent, nil)
	e, areas, err := s.Apply(e, Patch{Path: PathThemeMode, Value: "dark"})
	if err != nil || !areas.Has(AreaTheme) {
		t.Fatalf("apply: %v %v", areas, err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(parent, DirName, FileName)
	fi1, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	syncs := s.Syncs()
	for range 3 {
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	}
	e, areas, _ = s.Apply(e, Patch{Path: PathThemeMode, Value: "dark"})
	if areas != 0 {
		t.Fatalf("same value changed areas %v", areas)
	}
	s.Save()
	fi2, _ := os.Stat(p)
	if s.Syncs() != syncs || !fi1.ModTime().Equal(fi2.ModTime()) {
		t.Fatalf("idle saves synced %d times", s.Syncs()-syncs)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "{\n  \"theme\": {\n    \"mode\": \"dark\"\n  },\n  \"version\": 1\n}\n" {
		t.Fatalf("sparse file:\n%s", b)
	}
	if fi2.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", fi2.Mode().Perm())
	}
	e, _, _ = s.Apply(e, Patch{Path: PathThemeMode, Reset: true})
	if e.Theme.Mode != ModeSystem || e.SourceOf(PathThemeMode) != SourceDefault {
		t.Fatal("reset did not restore the default")
	}
}

func TestConfigExternalEditIsMerged(t *testing.T) {
	parent := parentWith(t, `{"theme":{"mode":"dark"}}`, 0o600)
	s, e := open(t, parent, nil)
	p := filepath.Join(parent, DirName, FileName)
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(p, []byte(`{"theme":{"mode":"light"},"language":"es"}`), 0o600)
	if !s.Changed() {
		t.Fatal("external edit not detected")
	}
	if _, _, err := s.Apply(e, Patch{Path: PathPollingProfile, Value: "saver"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	_, again := open(t, parent, nil)
	if again.Theme.Mode != ModeLight || again.Language != "es" || again.Polling.Profile != ProfileSaver {
		t.Fatalf("merge lost an edit: %+v", again.Settings)
	}
	if !hasWarning(s.Effective(), i18n.SettingsWarnMerged, "") {
		t.Fatal("no merge warning")
	}
}

func TestConfigNoColorIsReported(t *testing.T) {
	if _, e := open(t, t.TempDir(), map[string]string{"NO_COLOR": "1"}); !e.NoColor {
		t.Fatal("NO_COLOR ignored")
	}
}

func TestConfigEveryPathHasASpecAndRoundTrips(t *testing.T) {
	def := DefaultSettings()
	for p := PathThemeMode; p < PathCount; p++ {
		if p.String() == "" {
			t.Fatalf("path %d has no name", p)
		}
		if q, ok := PathByName(p.String()); !ok || q != p {
			t.Fatalf("PathByName(%q)", p.String())
		}
		v := Format(&def, p)
		if SpecOf(p).Kind == KindMap || p == PathCiderCAFile || p == PathMPDMusicDir || p == PathMPRISPlayer {
			continue
		}
		got, err := Validate(p, v, &def)
		if err != nil || got != v {
			t.Errorf("%s: Validate(Format(default)) = %q, %v; want %q", p, got, err, v)
		}
	}
}

func TestRemoteLyricsOffByDefaultOutsideCider(t *testing.T) {
	for kind, remote := range map[string]bool{"cider": true, "mpd": false, "mpris": false} {
		e := Defaults()
		e.Backend.Kind = kind
		for _, p := range e.LyricsProviders() {
			if p.ID != "backend" && p.On != remote {
				t.Fatalf("%s: %s on=%v", kind, p.ID, p.On)
			}
		}
	}
	e := Defaults()
	e.Backend.Kind = "mpd"
	e.Origin[PathLyricsProviders] = SourceFile
	if got := e.LyricsProviders(); !got[1].On {
		t.Fatal("an explicit file value was overridden")
	}
}
