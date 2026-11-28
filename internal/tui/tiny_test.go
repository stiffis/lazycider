package tui_test

import (
	"fmt"
	"runtime/debug"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

var tinyExtremes = [][2]int{{1, 1}, {0, 0}, {500, 5}, {5, 200}}

func tinySizes() [][2]int {
	sizes := make([][2]int, 0, 61*13+len(tinyExtremes))
	for w := 1; w <= 61; w++ {
		for h := 1; h <= 13; h++ {
			sizes = append(sizes, [2]int{w, h})
		}
	}
	return append(sizes, tinyExtremes...)
}

func renderAt(s *session, w, h int) (view string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	s.send(tea.WindowSizeMsg{Width: w, Height: h})
	view = s.view()
	return view, frameFits(view, w, h)
}

func bootAt(tb testing.TB, be *backend, v *variant, sc scenario, w, h int) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	var bad error
	s := playVariant(tb, be, v, sc, w, h, func(label, view string) {
		if e := frameFits(view, w, h); e != nil && bad == nil {
			bad = fmt.Errorf("frame %q: %w", label, e)
		}
	})
	if bad != nil {
		return bad
	}
	return frameFits(s.view(), w, h)
}

func TestINFO01_TinySizesNeverPanicOrOverflow(t *testing.T) {
	sizes := tinySizes()
	for _, v := range variants {
		for _, sc := range variantScenarios(v) {
			t.Run(variantName(v, "%s", sc.name), func(t *testing.T) {
				be := startInProcessCider(t)
				s := playVariant(t, be, v, sc, 120, 40, nil)
				failures := 0
				for _, size := range sizes {
					if _, err := renderAt(s, size[0], size[1]); err != nil {
						t.Errorf("resized to %dx%d: %v", size[0], size[1], err)
						if failures++; failures > 8 {
							t.FailNow()
						}
					}
				}
				for _, size := range tinyExtremes {
					if err := bootAt(t, startInProcessCider(t), v, sc, size[0], size[1]); err != nil {
						t.Errorf("booted at %dx%d: %v", size[0], size[1], err)
					}
				}
			})
		}
	}
}

func TestINFO01_FrameFitsRejectsOverflow(t *testing.T) {
	for _, tc := range []struct {
		view string
		w, h int
		ok   bool
	}{
		{"", 0, 0, true},
		{"x", 0, 0, false},
		{"ab\ncd", 2, 2, true},
		{"ab\ncd", 1, 2, false},
		{"ab\ncd", 2, 1, false},
		{"東", 1, 1, false},
		{"\x1b[1mab\x1b[0m", 2, 1, true},
	} {
		if err := frameFits(tc.view, tc.w, tc.h); (err == nil) != tc.ok {
			t.Errorf("frameFits(%q, %d, %d) = %v", tc.view, tc.w, tc.h, err)
		}
	}
}
