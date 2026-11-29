package help

import (
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/text"
)

func TestFitKeysDropsWholeKeysAndShowsLessThan(t *testing.T) {
	cases := []struct{ in, want string }{
		{"> <lt>", "> <"},
		{"<C-w>l <C-w>h <C-l> <C-h>", "<C-w>l"},
		{"<C-d> <C-u>", "<C-d> <C-u>"},
		{"<C-w><lt> <C-w>>", "<C-w><"},
		{"abcdefghijklmnop", "abcdefghijklmnop"},
	}
	for _, c := range cases {
		if got := fitKeys(c.in, keyCols-1); got != c.want {
			t.Errorf("fitKeys(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func testEnv() *comp.Env {
	return &comp.Env{Text: i18n.Load("en"), Hints: keymap.NewHints(keymap.DefaultVim())}
}

func sample(n int) Content {
	g := Group{Title: "MOTIONS"}
	for i := 0; i < n; i++ {
		g.Items = append(g.Items, Item{Keys: "j k", Text: "row " + itoa(i)})
	}
	return Content{Title: "Help · General", Groups: []Group{g}}
}

func TestViewFitsTheBoxAndPagesBelowOneHundredColumns(t *testing.T) {
	env := testEnv()
	m := New(env)
	m.Set(sample(30))
	for _, size := range [][2]int{{60, 12}, {80, 24}, {120, 40}, {200, 60}} {
		box := comp.Box{W: size[0], H: size[1]}
		m.Resize(env, box)
		lines := m.View(env, box)
		if len(lines) != box.H {
			t.Fatalf("%dx%d: %d lines", box.W, box.H, len(lines))
		}
		for i, l := range lines {
			if w := text.Width(l); w != box.W {
				t.Fatalf("%dx%d: line %d is %d cells", box.W, box.H, i, w)
			}
		}
		if size[0] < 100 && !strings.Contains(strings.Join(lines, "\n"), "1/") {
			t.Fatalf("%dx%d: no page counter", box.W, box.H)
		}
	}
}

func TestFindMovesToTheMatchingRow(t *testing.T) {
	env := testEnv()
	m := New(env)
	m.Set(sample(30))
	box := comp.Box{W: 60, H: 12}
	m.Resize(env, box)
	m.View(env, box)
	if !m.Find("row 20", false) || m.Top() == 0 {
		t.Fatalf("find did not scroll: top %d", m.Top())
	}
	if m.Find("nothing here", false) {
		t.Fatal("a missing pattern matched")
	}
}
