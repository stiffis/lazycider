package lineinput

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func key(t tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: t} }

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestEditingKeys(t *testing.T) {
	m := New()
	m.Reset("", Options{})
	m.Update(runes("play some music"))
	m.Update(key(tea.KeyCtrlW))
	if m.Value() != "play some " {
		t.Fatalf("C-w: %q", m.Value())
	}
	m.Update(key(tea.KeyHome))
	m.Update(key(tea.KeyDelete))
	if m.Value() != "lay some " || m.Cursor() != 0 {
		t.Fatalf("Del at start: %q %d", m.Value(), m.Cursor())
	}
	m.Update(key(tea.KeyEnd))
	m.Update(key(tea.KeyBackspace))
	m.Update(key(tea.KeyCtrlLeft))
	m.Update(key(tea.KeyCtrlU))
	if m.Value() != "some" {
		t.Fatalf("C-u: %q", m.Value())
	}
	if r := m.Update(key(tea.KeyEnter)); r.Event != EventSubmit || r.Value != "some" {
		t.Fatalf("submit: %+v", r)
	}
}

func TestPasteIsSanitizedAndCapped(t *testing.T) {
	m := New()
	m.Reset("", Options{})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a\nb\x1b]52;c;x\x07‮" + strings.Repeat("z", 400)), Paste: true})
	v := m.Value()
	if strings.ContainsAny(v, "\n\x1b\x07‮") || len([]rune(v)) > MaxRunes {
		t.Fatalf("unsafe value %q (%d runes)", v, len([]rune(v)))
	}
	if !strings.HasPrefix(v, "a b") {
		t.Fatalf("newline must become a space: %q", v)
	}
}

func TestBackspaceOnAnEmptyPromptCancels(t *testing.T) {
	m := New()
	m.Reset("", Options{CancelOnEmptyBS: true})
	if r := m.Update(key(tea.KeyBackspace)); r.Event != EventCancel {
		t.Fatalf("got %+v", r)
	}
	if r := m.Update(key(tea.KeyEsc)); r.Event != EventEscape {
		t.Fatalf("got %+v", r)
	}
}

func TestHistoryIsPrefixFilteredAndSkipsMaskedFields(t *testing.T) {
	h := NewHistory(3)
	for _, s := range []string{"set shuffle", "queue", "set repeat=all", "lyrics"} {
		h.Add(s)
	}
	if h.Len() != 3 {
		t.Fatalf("history kept %d", h.Len())
	}
	m := New()
	m.Reset("set", Options{History: h})
	m.Update(key(tea.KeyUp))
	if m.Value() != "set repeat=all" {
		t.Fatalf("up: %q", m.Value())
	}
	m.Update(key(tea.KeyUp))
	if m.Value() != "set repeat=all" {
		t.Fatalf("no older match must keep the line: %q", m.Value())
	}
	m.Update(key(tea.KeyDown))
	if m.Value() != "set" {
		t.Fatalf("down restores the typed prefix: %q", m.Value())
	}
	m.Reset("", Options{History: h, Masked: true})
	m.Update(runes("secret"))
	m.Update(key(tea.KeyEnter))
	if h.At(0) == "secret" {
		t.Fatal("a masked field reached the history")
	}
	if s, _ := m.View(10); s != "••••••" {
		t.Fatalf("masked view %q", s)
	}
}

type words []string

func (w words) Complete(line string) []string {
	var out []string
	for _, s := range w {
		if strings.HasPrefix(s, line) {
			out = append(out, s)
		}
	}
	return out
}

func TestCompletionCyclesBackToTheTypedText(t *testing.T) {
	m := New()
	m.Reset("se", Options{Source: words{"search", "set", "seek"}})
	got := []string{}
	for range 4 {
		m.Update(key(tea.KeyTab))
		got = append(got, m.Value())
	}
	if strings.Join(got, ",") != "search,set,seek,se" {
		t.Fatalf("cycle %v", got)
	}
	m.Update(key(tea.KeyShiftTab))
	if m.Value() != "seek" {
		t.Fatalf("S-Tab: %q", m.Value())
	}
}

func TestViewKeepsTheCursorVisible(t *testing.T) {
	m := New()
	m.Reset(strings.Repeat("x", 30), Options{})
	s, col := m.View(10)
	if len(s) != 9 || col != 9 {
		t.Fatalf("view %q col %d", s, col)
	}
}
