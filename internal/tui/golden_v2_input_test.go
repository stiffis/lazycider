package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

type inputStep struct {
	label string
	keys  []string
}

var inputScenarios = []struct {
	name  string
	steps []inputStep
}{
	{"input_help", []inputStep{
		{"g?", []string{"help"}},
		{"j", []string{"down"}},
		{"G", []string{"bottom"}},
		{"q", []string{"type:q"}},
	}},
	{"input_command", []inputStep{
		{":", []string{"command"}},
		{"set bg", []string{"type:set bg"}},
		{"<Left><Left>", []string{"left", "left"}},
		{"<Esc>", []string{"escape"}},
		{":nosuch<CR>", []string{"command", "type:nosuch", "submit"}},
	}},
	{"input_wildmenu", []inputStep{
		{":set backg<Tab>", []string{"command", "type:set backg", "tab"}},
		{"=<Tab>", []string{"type:=", "tab"}},
		{"<Tab>", []string{"tab"}},
		{"<S-Tab>", []string{"backtab"}},
	}},
}

var inputKeys = map[string]tea.KeyMsg{
	"left":    {Type: tea.KeyLeft},
	"escape":  {Type: tea.KeyEsc},
	"tab":     {Type: tea.KeyTab},
	"backtab": {Type: tea.KeyShiftTab},
}

func (s *session) doInput(action string) {
	s.tb.Helper()
	if k, ok := inputKeys[action]; ok {
		s.press(k)
		return
	}
	s.do(action)
}

func TestGoldenV2Input(t *testing.T) {
	for _, sc := range inputScenarios {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			name := goldenName(sc.name, w, h)
			t.Run(name, func(t *testing.T) {
				be := startLoopbackCider(t)
				s := newVariantSession(t, be, v2)
				s.boot(w, h)
				var out strings.Builder
				n := 0
				for _, st := range sc.steps {
					for _, a := range st.keys {
						s.doInput(a)
					}
					view := s.view()
					if err := frameExact(view, w, h); err != nil {
						t.Fatalf("after %s: %v", st.label, err)
					}
					if strings.Contains(view, be.host) || strings.Contains(view, "127.0.0.1") {
						t.Fatalf("after %s the frame leaks the test server address", st.label)
					}
					n++
					fmt.Fprintf(&out, "=== frame %d: %s ===\n%s\n", n, st.label, view)
				}
				if s.quit {
					t.Fatal("the input scenario quit the program")
				}
				compareGolden(t, inputVariant, name, out.String())
			})
		}
	}
}

var inputVariant = func() *variant {
	v := *v2
	v.goldenTest = "TestGoldenV2Input"
	return &v
}()
