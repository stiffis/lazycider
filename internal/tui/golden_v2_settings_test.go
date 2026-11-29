package tui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/stiffis/lazycider/internal/artwork"
	be "github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/term/probe"
	"github.com/stiffis/lazycider/internal/tui"
	"github.com/stiffis/lazycider/internal/tui/app"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/settings"
	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

type settingsCase struct {
	name string
	env  [][2]string
}

var settingsCases = []settingsCase{
	{"settings", nil},
	{"settings_es", [][2]string{{"LAZYCIDER_LANG", "es"}}},
	{"settings_startup_light", [][2]string{{"LAZYCIDER_THEME", "light"}, {"LAZYCIDER_THEME_FAMILY", "gruvbox"}}},
}

func settingsModel(c *cider.Client) tea.Model {
	clk := clock.Real{}
	adapter := cider.NewAdapter(c, clk)
	info := adapter.Info()
	dir, err := config.Dir()
	if err != nil {
		panic(err)
	}
	store := config.OpenStore(filepath.Dir(dir), os.Getenv)
	eff := store.Load()
	state, err := persist.Open()
	if err != nil {
		state = nil
	}
	art, err := artwork.NewStore(artwork.StoreOptions{Clock: clk})
	if err != nil {
		art = nil
	}
	chain := lyrics.NewChain(lyricsall.Providers(), lyrics.Env{Backend: adapter.Facets().Lyrics, Name: info.Name, Clock: clk}, app.LyricsConfig(eff))
	return tui.New(app.Deps{
		Backend:  adapter,
		Backends: []be.Descriptor{cider.Descriptor()},
		Config:   eff,
		Store:    store,
		Secrets:  secret.Load(secret.Options{Dir: dir, Getenv: os.Getenv}),
		Lyrics:   chain,
		Artwork:  art,
		Image:    image.NewRenderer(image.ModeBlocks, image.Caps{}),
		Profile:  lipgloss.ColorProfile(),
		State:    state,
		Clock:    clk,
		Rand:     func() float64 { return 0.5 },
		Strict:   true,
	})
}

var settingsV2 = &variant{
	name:       "v2",
	goldenDir:  "testdata/golden-v2",
	goldenTest: "TestGoldenV2Settings",
	Strict:     true,
	newModel:   settingsModel,
	actions:    v2Actions,
}

type settingsPage struct {
	env *comp.Env
	m   *settings.Model
}

func startupSettings(t *testing.T, c settingsCase) settingsPage {
	t.Helper()
	isolateEnvironment(t)
	for _, kv := range c.env {
		t.Setenv(kv[0], kv[1])
	}
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	eff := config.OpenStore(filepath.Dir(dir), os.Getenv).Load()
	secrets := secret.Load(secret.Options{Dir: dir, Getenv: os.Getenv})
	spec := theme.Spec{Mode: uint8(eff.Theme.Mode), Family: uint8(eff.Theme.Family), Background: uint8(eff.Theme.Background), Probe: probe.FromEnv(os.Getenv)}
	env := &comp.Env{
		Theme: theme.Compile(spec, lipgloss.ColorProfile()),
		Text:  i18n.Load(i18n.Detect(eff.Language, os.Getenv)),
		Caps:  cider.Descriptor().Static,
		Hints: keymap.NewHints(keymap.Bootstrap()),
		Clock: clock.Real{},
		Rev:   1,
	}
	m := settings.New(env)
	m.Handle(env, event.ConfigChanged{Eff: eff})
	src := event.TokenNone
	if secrets.Source() == secret.SourceEnv {
		src = event.TokenEnv
	}
	m.Handle(env, event.TokenChanged{Source: src})
	m.Handle(env, event.CapsChanged{Caps: env.Caps, Backend: "cider"})
	return settingsPage{env: env, m: m}
}

func TestGoldenV2Settings(t *testing.T) {
	for _, c := range settingsCases {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			name := goldenName(c.name, w, h)
			t.Run(name, func(t *testing.T) {
				p := startupSettings(t, c)
				box := comp.Box{W: w, H: h, Focused: true}
				var out strings.Builder
				for i, label := range []string{"page", "walk to Cider connection", "editor open on the CA file"} {
					switch i {
					case 1:
						p.m.Act(p.env, keymap.Invocation{Action: keymap.ActSectionNext, Count: 3})
					case 2:
						p.m.Act(p.env, keymap.Invocation{Action: keymap.ActDown, Count: 5})
						p.m.Act(p.env, keymap.Invocation{Action: keymap.ActInsert})
					}
					view := strings.Join(p.m.View(p.env, box), "\n")
					if err := frameExact(view, w, h); err != nil {
						t.Fatalf("frame %q: %v", label, err)
					}
					if strings.Contains(view, sentinelToken) {
						t.Fatalf("frame %q shows the token", label)
					}
					fmt.Fprintf(&out, "=== frame %d: %s ===\n%s\n", i+1, label, view)
				}
				compareGolden(t, settingsV2, name, out.String())
			})
		}
	}
}

func TestGoldenV2SettingsFilesMatchScenarios(t *testing.T) {
	expected := map[string]bool{}
	for _, c := range settingsCases {
		for _, size := range goldenSizes {
			base := goldenName(c.name, size[0], size[1])
			expected[base+".golden"], expected[base+".txt"] = true, true
		}
	}
	entries, err := os.ReadDir(settingsV2.goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "settings_") && !expected[e.Name()] {
			t.Errorf("orphan settings golden %s", e.Name())
		}
	}
	for name := range expected {
		if _, err := os.Stat(filepath.Join(settingsV2.goldenDir, name)); err != nil {
			t.Errorf("missing %s", name)
		}
	}
}

func TestLocaleSwapRendersTheSettingsPageWithinBudget(t *testing.T) {
	p := startupSettings(t, settingsCases[0])
	box := comp.Box{W: 120, H: 40, Focused: true}
	en, es := i18n.Load("en"), i18n.Load("es")
	res := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if i%2 == 0 {
				p.env.Text = es
			} else {
				p.env.Text = en
			}
			p.env.Rev++
			_ = p.m.View(p.env, box)
		}
	})
	if per := res.NsPerOp(); per > 3_000_000 {
		t.Fatalf("locale swap render took %d ns", per)
	}
}

func TestSECFS20_SentinelInNoFileOrError(t *testing.T) {
	p := startupSettings(t, settingsCases[0])
	p.m.Act(p.env, keymap.Invocation{Action: keymap.ActFoldOpenAll})
	if v := strings.Join(p.m.View(p.env, comp.Box{W: 200, H: 80}), "\n"); strings.Contains(v, sentinelToken) || !strings.Contains(v, "set · env") {
		t.Fatal("settings page shows the token or hides its source")
	}
	sc := scenario{"settings_sentinel", []step{
		{label: "settings", actions: []string{"settings"}, frame: true},
		{label: "walk", actions: []string{"down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down"}, frame: true},
		{label: "command", actions: []string{"command", "type:set token?", "submit"}, frame: true},
	}}
	var frames []string
	playVariant(t, startLoopbackCider(t), settingsV2, sc, 120, 40, func(label, view string) { frames = append(frames, view) })
	for i, f := range frames {
		if strings.Contains(f, sentinelToken) {
			t.Fatalf("frame %d shows the token", i)
		}
	}
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(filepath.Dir(dir), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr == nil && strings.Contains(string(b), sentinelToken) {
			t.Errorf("%s holds the token", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	eff := config.OpenStore(filepath.Dir(dir), os.Getenv).Load()
	if strings.Contains(fmt.Sprintf("%+v %#v", eff, eff), sentinelToken) {
		t.Fatal("the effective config carries the token")
	}
}
