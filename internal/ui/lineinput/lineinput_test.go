package lineinput

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	uitext "github.com/stiffis/lazycider/internal/ui/text"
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

func TestFilteredHistoryNeverStoresRejectedLines(t *testing.T) {
	h := NewFilteredHistory(3, func(s string) bool { return strings.HasPrefix(s, "set token") })
	m := New()
	for _, line := range []string{"set token=abc", "set bg=dark", "q", "e", "w"} {
		m.Reset(line, Options{History: h})
		m.Update(key(tea.KeyEnter))
	}
	if h.Len() != 3 || h.At(0) != "w" || h.At(2) != "q" {
		t.Fatalf("history = %d %q", h.Len(), h.items)
	}
	for _, s := range h.items {
		if strings.Contains(s, "token") {
			t.Fatalf("rejected line stored: %q", s)
		}
	}
}

func TestViewKeepsTheCursorVisibleByCells(t *testing.T) {
	m := New()
	m.Reset("日本語のタイトル", Options{})
	s, col := m.View(6)
	if col > 6 || uitext.Width(s) > 6 {
		t.Fatalf("view %q col %d overflows", s, col)
	}
	m.Update(key(tea.KeyHome))
	s, col = m.View(6)
	if col != 0 || !strings.HasPrefix(s, "日") {
		t.Fatalf("home view %q col %d", s, col)
	}
	m.Reset("secret", Options{Masked: true})
	if s, _ := m.View(20); strings.Contains(s, "secret") {
		t.Fatalf("masked view shows the text: %q", s)
	}
}

func TestTypedSpacesAreKept(t *testing.T) {
	m := New()
	m.Reset("", Options{})
	m.Update(runes("set"))
	m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	m.Update(runes(" "))
	m.Update(runes("bg"))
	if m.Value() != "set  bg" {
		t.Fatalf("spaces lost: %q", m.Value())
	}
}

func TestWindowMatchesTheModelView(t *testing.T) {
	m := New()
	m.Reset("日本語のタイトル and more", Options{Masked: false})
	m.Update(key(tea.KeyCtrlLeft))
	view, caret := m.View(9)
	wv, wc := Window(m.Value(), m.Cursor(), 9, false)
	if view != wv || caret != wc {
		t.Fatalf("Window %q %d, View %q %d", wv, wc, view, caret)
	}
	if mv, _ := Window("secret", 6, 20, true); strings.Contains(mv, "secret") || uitext.Width(mv) != 6 {
		t.Fatalf("masked window leaks: %q", mv)
	}
}
