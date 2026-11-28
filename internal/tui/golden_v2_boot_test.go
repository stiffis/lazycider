package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/tui"
)

var v2 = &variant{
	name:       "v2",
	goldenDir:  "testdata/golden-v2",
	goldenTest: "TestGoldenV2Boot",
	Strict:     true,
	newModel:   func(c *cider.Client) tea.Model { return tui.NewModelWithClientV2(c) },
	actions:    v2Actions,
}

func TestGoldenV2Boot(t *testing.T) {
	for _, size := range goldenSizes {
		w, h := size[0], size[1]
		name := goldenName("boot", w, h)
		t.Run(name, func(t *testing.T) {
			be := startLoopbackCider(t)
			s := newVariantSession(t, be, v2)
			s.boot(w, h)
			if len(s.stalled) > 0 {
				t.Fatalf("commands blocked longer than %s: %v", cmdWatchdog, s.stalled)
			}
			if s.quit {
				t.Fatal("boot quit the program")
			}
			view := s.view()
			if err := frameExact(view, w, h); err != nil {
				t.Fatalf("boot frame: %v", err)
			}
			if strings.Contains(view, be.host) || strings.Contains(view, "127.0.0.1") {
				t.Fatal("boot frame leaks the test server address")
			}
			if be.fake.servedCount() == 0 {
				t.Fatal("v2 boot never reached the backend")
			}
			compareGolden(t, v2, name, fmt.Sprintf("=== frame 1: boot ===\n%s\n", view))
		})
	}
}

func TestGoldenV2BootFrameIsStableAcrossViews(t *testing.T) {
	be := startLoopbackCider(t)
	s := newVariantSession(t, be, v2)
	s.boot(120, 40)
	first := s.view()
	if second := s.view(); second != first {
		t.Fatal("two Views without an Update differ")
	}
	s.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	if err := frameExact(s.view(), 80, 24); err != nil {
		t.Fatalf("after resize: %v", err)
	}
}

func TestV2BootstrapKeysKeepTheFrameExact(t *testing.T) {
	for _, size := range goldenSizes {
		w, h := size[0], size[1]
		t.Run(goldenName("keys", w, h), func(t *testing.T) {
			be := startLoopbackCider(t)
			s := newVariantSession(t, be, v2)
			s.boot(w, h)
			for _, a := range []string{"down", "up", "top", "bottom", "open", "lyrics", "lyrics", "upnext", "lyrics", "focus-right", "focus-right", "pane-left", "search", "type:tokyo", "submit", "command", "type:nosuch", "submit", "settings", "help", "tab-next"} {
				s.do(a)
				if err := frameExact(s.view(), w, h); err != nil {
					t.Fatalf("after %s: %v", a, err)
				}
			}
			if s.quit {
				t.Fatal("bootstrap keys quit the program")
			}
			s.press(tea.KeyMsg{Type: tea.KeyCtrlC})
			if !s.quit {
				t.Fatal("ctrl+c did not quit")
			}
		})
	}
}

func TestV2ColonQQuits(t *testing.T) {
	be := startLoopbackCider(t)
	s := newVariantSession(t, be, v2)
	s.boot(120, 40)
	s.do("command")
	s.do("type:q")
	s.do("submit")
	if !s.quit {
		t.Fatal(":q did not quit")
	}
}

func TestV2KeysAreDroppedBeforeBoot(t *testing.T) {
	be := startInProcessCider(t)
	s := newVariantSession(t, be, v2)
	s.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	before := s.view()
	s.do("command")
	s.do("type:q")
	s.do("submit")
	if s.quit || s.view() != before {
		t.Fatal("keys were handled before the state loaded")
	}
	if be.fake.servedCount() != 0 {
		t.Fatal("v2 reached the network before the state loaded")
	}
}
