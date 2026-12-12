package tui_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestVisualLineYankInUpNext(t *testing.T) {
	be, _ := startIntercepted(t, nil)
	s := newSession(t, be)
	s.boot(200, 60)
	scan := func(label string) string {
		view := s.view()
		for _, is := range ansiwalk(view) {
			t.Fatalf("%s frame byte %d: %s", label, is.at, is.what)
		}
		return ansi.Strip(view)
	}
	if !strings.Contains(scan("boot"), "History") {
		s.do("upnext")
	}
	s.do("focus-right")
	if plain := scan("before"); !strings.Contains(plain, "«Queue") || strings.Contains(plain, "-- VISUAL LINE --") {
		t.Fatalf("Up Next queue not focused:\n%s", plain)
	}
	if strings.Contains(scan("before"), "-- VISUAL LINE --") {
		t.Fatal("Visual indicator shown before V")
	}
	s.press(runes("V"), runes("j"))
	if plain := scan("visual"); !strings.Contains(plain, "-- VISUAL LINE --") {
		t.Fatalf("V j shows no Visual indicator:\n%s", plain)
	}
	s.press(runes("y"))
	plain := scan("yanked")
	if strings.Contains(plain, "-- VISUAL LINE --") || !strings.Contains(plain, "2 items yanked") {
		t.Fatalf("y did not yank two rows and leave Visual mode:\n%s", plain)
	}
	s.press(runes("V"), tea.KeyMsg{Type: tea.KeyEsc})
	if strings.Contains(scan("escaped"), "-- VISUAL LINE --") {
		t.Fatal("Esc did not leave Visual mode")
	}
}
