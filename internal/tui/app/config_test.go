package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func TestFS06_StateDirectoryFailureAppearsInView(t *testing.T) {
	m := New(Deps{StateOpenError: errors.New("directory permission denied")})
	defer m.Close()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.a.onLoaded(event.StateLoaded{})
	if view := m.View(); !strings.Contains(view, "Cannot save this session") || !strings.Contains(view, "permission denied") {
		t.Fatalf("missing persistence warning in frame: %q", view)
	}
}

type cfgSpy struct {
	rev    uint64
	events []event.Event
	saved  persist.UI
	loaded []persist.UI
}

func (s *cfgSpy) Rev() uint64 { return s.rev }

func (s *cfgSpy) View(env *comp.Env, box comp.Box) []string { return make([]string, max(box.H, 0)) }

func (s *cfgSpy) Handle(env *comp.Env, ev event.Event) comp.Effect {
	s.events = append(s.events, ev)
	return comp.Effect{}
}

func (s *cfgSpy) Kinds() []event.Kind {
	return []event.Kind{event.KindKeyOptionsChanged, event.KindLayoutOptionsChanged, event.KindArtworkModeChanged, event.KindLyricsProvidersChanged}
}

func (s *cfgSpy) SaveUI(ui *persist.UI) { ui.Folds = append(ui.Folds, s.saved.Folds...) }

func (s *cfgSpy) LoadUI(ui persist.UI) { s.loaded = append(s.loaded, ui) }

func cfgApp(t testing.TB) (*App, *cfgSpy) {
	t.Helper()
	a := New(Deps{Strict: true}).a
	spy := &cfgSpy{rev: 1}
	a.setRegion(int(layout.RegStatusline), spy)
	return a, spy
}

func spyEvent[T event.Event](s *cfgSpy) (T, bool) {
	for _, e := range s.events {
		if v, ok := e.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func TestOnConfigWithoutAreasOnlyRecordsTheEffective(t *testing.T) {
	a, spy := cfgApp(t)
	eff := config.Defaults()
	rev := a.env.Rev
	a.pump(svcOut(event.ConfigChanged{Eff: eff}))
	if a.deps.Config != eff || a.env.Rev != rev || len(spy.events) != 0 {
		t.Fatalf("announce changed the frame: rev %d→%d events %v", rev, a.env.Rev, spy.events)
	}
}

func TestLocaleSwapReplacesTheCatalogAndBumpsTheRevision(t *testing.T) {
	a, _ := cfgApp(t)
	eff := config.Defaults()
	eff.Language = "es"
	rev := a.env.Rev
	a.pump(svcOut(event.ConfigChanged{Areas: config.AreaSet(config.AreaLocale), Eff: eff}))
	if a.env.Text.Lang() != "es" || a.env.Rev != rev+1 {
		t.Fatalf("lang %s rev %d→%d", a.env.Text.Lang(), rev, a.env.Rev)
	}
	a.pump(svcOut(event.ConfigChanged{Areas: config.AreaSet(config.AreaLocale), Eff: eff}))
	if a.env.Rev != rev+1 {
		t.Fatal("an unchanged language invalidated the frame")
	}
}

func TestThemeAreaRecompilesTheTheme(t *testing.T) {
	a, _ := cfgApp(t)
	old := a.env.Theme
	eff := config.Defaults()
	eff.Theme.Mode = config.ModeLight
	a.pump(svcOut(event.ConfigChanged{Areas: config.AreaSet(config.AreaTheme), Eff: eff}))
	if a.env.Theme == old {
		t.Fatal("theme not recompiled")
	}
}

func TestNarrowEventsFollowTheirAreas(t *testing.T) {
	a, spy := cfgApp(t)
	eff := config.Defaults()
	eff.Keys.TimeoutLen = 400
	eff.Layout.Sections[2].On = false
	eff.Backend.Kind = "mpd"
	areas := config.AreaSet(config.AreaKeys | config.AreaLayout | config.AreaLyrics | config.AreaArtwork)
	a.pump(svcOut(event.ConfigChanged{Areas: areas, Eff: eff}))
	k, ok := spyEvent[event.KeyOptionsChanged](spy)
	if !ok || k.Opts.TimeoutMS != 400 {
		t.Fatalf("keys %+v", k)
	}
	l, ok := spyEvent[event.LayoutOptionsChanged](spy)
	if !ok || len(l.Opts.Sections) != 4 {
		t.Fatalf("layout %+v", l)
	}
	ly, ok := spyEvent[event.LyricsProvidersChanged](spy)
	if !ok || len(ly.Enabled) != 3 || !ly.Enabled[0] || ly.Enabled[1] || ly.Enabled[2] {
		t.Fatalf("remote providers enabled for mpd by default: %+v", ly)
	}
	if _, ok := spyEvent[event.ArtworkModeChanged](spy); !ok {
		t.Fatal("artwork mode not announced")
	}
}

func TestSnapshotAndRestoreUIGoThroughPersisters(t *testing.T) {
	a, spy := cfgApp(t)
	spy.saved.Folds = []string{"library"}
	ui := a.snapshotUI()
	if ui.Right != "upnext" || !slices.Contains(ui.Folds, "library") {
		t.Fatalf("snapshot %+v", ui)
	}
	a.restoreUI(persist.UI{Right: "lyrics", Folds: []string{"pins"}})
	if a.right != intent.RightLyrics || len(spy.loaded) != 1 || spy.loaded[0].Folds[0] != "pins" {
		t.Fatalf("restore right=%v loaded=%v", a.right, spy.loaded)
	}
	a.restoreUI(persist.UI{Right: "sideways"})
	if a.right != intent.RightLyrics {
		t.Fatal("an unknown right mode changed the panel")
	}
}

func BenchmarkLocaleSwap(b *testing.B) {
	a, _ := cfgApp(b)
	a.size = layout.Size{W: 120, H: 40}
	a.relayout()
	en, es := config.Defaults(), config.Defaults()
	en.Language, es.Language = "en", "es"
	effs := [2]*config.Effective{en, es}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		a.pump(svcOut(event.ConfigChanged{Areas: config.AreaSet(config.AreaLocale), Eff: effs[i%2]}))
		_ = a.compose()
	}
}

func svcOut(evs ...event.Event) svc.Out { return svc.Out{Events: evs} }

func TestBootResolvesAutoLanguageOnce(t *testing.T) {
	t.Setenv("LAZYCIDER_LANG", "es")
	a, _ := cfgApp(t)
	rev := a.env.Rev
	a.bootConfig()
	if a.env.Text.Lang() != "es" || a.env.Rev != rev+1 {
		t.Fatalf("lang %s rev %d→%d", a.env.Text.Lang(), rev, a.env.Rev)
	}
}

func TestLyricsConfigIDsMatchEveryProvider(t *testing.T) {
	want := config.LyricsIDs()
	for _, kind := range []string{"cider", "mpd", "mpris"} {
		cfg := config.Defaults()
		cfg.Backend.Kind = kind
		for i := range cfg.Lyrics {
			cfg.Lyrics[i].On = true
		}
		cfg.Origin[config.PathLyricsProviders] = config.SourceFile
		chain := lyrics.NewChain(lyricsall.Providers(), lyrics.Env{}, LyricsConfig(cfg))
		var got []string
		for _, h := range chain.Health() {
			if h.Enabled {
				got = append(got, h.ID)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: configured providers %v reach the chain as %v", kind, want, got)
		}
	}
}
