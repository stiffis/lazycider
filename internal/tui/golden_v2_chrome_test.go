package tui_test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/artwork"
	be "github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui"
	"github.com/stiffis/lazycider/internal/tui/app"
	"github.com/stiffis/lazycider/internal/ui/image"
)

var chromeScenarios = []scenario{
	{"chrome_playing", []step{{label: "playing, Up Next open", frame: true}}},
	{"chrome_lyrics", []step{{label: "Lyrics toggle active", actions: []string{"lyrics"}, frame: true}}},
	{"chrome_closed", []step{{label: "right panel closed", actions: []string{"upnext"}, frame: true}}},
	{"chrome_prompt", []step{{label: "command line typed", actions: []string{"command", "type:set"}, frame: true}}},
}

var chromeV2 = &variant{
	name:       "v2",
	goldenDir:  "testdata/golden-v2",
	goldenTest: "TestGoldenV2Chrome",
	Strict:     true,
	newModel:   func(c *cider.Client) tea.Model { return tui.NewModelWithClientV2(c) },
	actions:    v2Actions,
}

func TestGoldenV2Chrome(t *testing.T) {
	for _, sc := range chromeScenarios {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			name := goldenName(sc.name, w, h)
			t.Run(name, func(t *testing.T) {
				be := startLoopbackCider(t)
				var out strings.Builder
				n := 0
				playVariant(t, be, chromeV2, sc, w, h, func(label, view string) {
					if err := frameExact(view, w, h); err != nil {
						t.Fatalf("frame %q: %v", label, err)
					}
					n++
					fmt.Fprintf(&out, "=== frame %d: %s ===\n%s\n", n, label, view)
				})
				compareGolden(t, chromeV2, name, out.String())
			})
		}
	}
}

func TestGoldenV2ChromeFilesMatchScenarios(t *testing.T) {
	expected := map[string]bool{}
	for _, sc := range chromeScenarios {
		for _, size := range goldenSizes {
			base := goldenName(sc.name, size[0], size[1])
			expected[base+".golden"], expected[base+".txt"] = true, true
		}
	}
	entries, err := os.ReadDir(chromeV2.goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "chrome_") && !expected[e.Name()] {
			t.Errorf("orphan chrome golden %s", e.Name())
		}
	}
}

func TestV2ChromeRowsFollowTheFrameGrammar(t *testing.T) {
	for _, size := range goldenSizes {
		w, h := size[0], size[1]
		t.Run(goldenName("grammar", w, h), func(t *testing.T) {
			s := newVariantSession(t, startLoopbackCider(t), chromeV2)
			s.boot(w, h)
			rows := frameLines(ansi.Strip(s.view()))
			if h >= 16 && !strings.HasPrefix(rows[0], " ⇄ ") {
				t.Fatalf("row 1 is not the transport bar: %q", rows[0])
			}
			if h >= 30 && (!strings.Contains(rows[1], "━") || !strings.Contains(rows[h-3], "┴")) {
				t.Fatalf("rules missing or unfocused: %q / %q", rows[1], rows[h-3])
			}
			bottom := rows[h-1]
			if h >= 20 {
				bottom = rows[h-2]
			}
			if !strings.Contains(bottom, "Un año de amor") {
				t.Fatalf("bottom bar row: %q", bottom)
			}
			if h < 16 && !strings.HasPrefix(bottom, " ❚❚ ") {
				t.Fatalf("compact bottom bar must lead with the play state: %q", bottom)
			}
		})
	}
}

func v2Variant(goldenTest string, strict bool, renderer func() image.Renderer) *variant {
	return &variant{
		name:       "v2",
		goldenDir:  "testdata/golden-v2",
		goldenTest: goldenTest,
		Strict:     strict,
		actions:    v2Actions,
		newModel: func(c *cider.Client) tea.Model {
			clk := clock.Real{}
			adapter := cider.NewAdapter(c, clk)
			info := adapter.Info()
			cfg := config.Defaults()
			cfg.Language = i18n.Detect(cfg.Language, os.Getenv)
			state, err := persist.Open()
			if err != nil {
				state = nil
			}
			store, err := artwork.NewStore(artwork.StoreOptions{Clock: clk})
			if err != nil {
				store = nil
			}
			chain := lyrics.NewChain(lyricsall.Providers(), lyrics.Env{Backend: adapter.Facets().Lyrics, Name: info.Name, Clock: clk}, lyricsall.Defaults(info.Kind))
			return tui.New(app.Deps{
				Backend:  adapter,
				Backends: []be.Descriptor{cider.Descriptor()},
				Config:   cfg,
				Lyrics:   chain,
				Artwork:  store,
				Image:    renderer(),
				Profile:  lipgloss.ColorProfile(),
				State:    state,
				Clock:    clk,
				Rand:     func() float64 { return 0.5 },
				Strict:   strict,
			})
		},
	}
}

func kittyVariant(r image.Renderer) *variant {
	return v2Variant("TestTERM05_QuitFrameDeletesOnAltScreen", true, func() image.Renderer { return r })
}

func deleteFor(id uint32) string {
	return "\x1b_Ga=d,d=I,i=" + strconv.FormatUint(uint64(id), 10) + ",q=2;\x1b\\"
}

func TestTERM05_QuitFrameDeletesOnAltScreen(t *testing.T) {
	r := image.NewRenderer(image.ModeKitty, image.Caps{Kitty: true})
	r.Acquire()
	r.Acquire()
	s := newVariantSession(t, startLoopbackCider(t), kittyVariant(r))
	s.boot(120, 40)
	if strings.Contains(s.view(), "a=d") {
		t.Fatal("a running frame deletes images")
	}
	s.do("command")
	s.do("type:q")
	s.do("submit")
	if !s.quit {
		t.Fatal(":q did not quit")
	}
	view := s.view()
	want := deleteFor(image.IDBase+1) + deleteFor(image.IDBase+2)
	if !strings.HasPrefix(view, want) {
		t.Fatalf("the quit frame does not start with the deletes for every issued id: %q", view[:min(len(view), 80)])
	}
	if err := frameExact(view, 120, 40); err != nil {
		t.Fatalf("quit frame: %v", err)
	}
	if len(s.timers) == 0 {
		t.Fatal("the quit is not delayed by a tick, so the delete frame may never be drawn")
	}
}

func TestTERM05_TooSmallResizeDeletesOnce(t *testing.T) {
	r := image.NewRenderer(image.ModeKitty, image.Caps{Kitty: true})
	r.Acquire()
	s := newVariantSession(t, startLoopbackCider(t), kittyVariant(r))
	s.boot(120, 40)
	s.send(tea.WindowSizeMsg{Width: 50, Height: 10})
	first := s.view()
	if !strings.HasPrefix(first, deleteFor(image.IDBase+1)) {
		t.Fatalf("the too-small frame does not delete the images: %q", first[:min(len(first), 60)])
	}
	s.send(tea.WindowSizeMsg{Width: 50, Height: 10})
	if strings.Contains(s.view(), "a=d") {
		t.Fatal("the deletes repeat on every too-small frame")
	}
	if err := frameExact(s.view(), 50, 10); err != nil {
		t.Fatal(err)
	}
}

func TestV2TooSmallScreenMatchesTheMockup(t *testing.T) {
	s := newVariantSession(t, startLoopbackCider(t), chromeV2)
	s.boot(50, 10)
	rows := frameLines(ansi.Strip(s.view()))
	want := map[int]string{3: "Terminal too small", 5: "needs 60×12 · now 50×10", 7: ":q quit"}
	for i, row := range rows {
		got := strings.TrimSpace(row)
		if got != want[i] {
			t.Fatalf("row %d = %q, want %q", i, got, want[i])
		}
	}
	if len(rows) != 10 {
		t.Fatalf("%d rows", len(rows))
	}
}
