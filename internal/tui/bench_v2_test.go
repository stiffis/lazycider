package tui_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"

	"github.com/stiffis/lazycider/internal/ui/image"
	"github.com/stiffis/lazycider/internal/ui/theme"
)

var benchV2 = v2Variant("", false, func() image.Renderer { return image.NewRenderer(image.ModeBlocks, image.Caps{}) })

var hotPathDirs = []string{
	"app",
	"comp/transport",
	"comp/navbar",
	"comp/bottombar",
	"comp/statusline",
	"comp/cover",
	"../ui/text",
	"../ui/theme",
	"../ui/layout",
	"../ui/memo",
	"../ui/image",
}

var lipglossLayout = regexp.MustCompile(`lipgloss\.(Width|Height|Join\w*|Place\w*|NewStyle)|\.MaxWidth\(|\.MaxHeight\(`)

func TestV2RenderPathHasNoLipglossLayout(t *testing.T) {
	for _, dir := range hotPathDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			src, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if loc := lipglossLayout.FindIndex(src); loc != nil {
				t.Errorf("%s/%s uses lipgloss layout on the render path: %q", dir, name, src[loc[0]:loc[1]])
			}
		}
	}
}

func TestV2HotFrameDoesNotAllocate(t *testing.T) {
	for _, size := range benchSizes {
		s := newVariantSession(t, startLoopbackCider(t), benchV2)
		s.boot(size[0], size[1])
		_ = s.view()
		if n := testing.AllocsPerRun(50, func() { _ = s.view() }); n != 0 {
			t.Fatalf("%dx%d: a hot frame allocates %v times", size[0], size[1], n)
		}
	}
}

func frameMsgType(tb testing.TB, s *session) reflect.Type {
	tb.Helper()
	timers := s.takeTimers()
	done := make(chan tea.Msg, len(timers))
	for _, c := range timers {
		go func() { done <- c() }()
	}
	deadline := time.After(3 * time.Second)
	for {
		select {
		case msg := <-done:
			if msg == nil {
				continue
			}
			if t := reflect.TypeOf(msg); strings.HasSuffix(t.String(), ".frameMsg") {
				return t
			}
		case <-deadline:
			tb.Fatal("the frame clock was never armed")
			return nil
		}
	}
}

func frameAt(t reflect.Type, at time.Time) tea.Msg {
	return reflect.ValueOf(at).Convert(t).Interface().(tea.Msg)
}

func BenchmarkViewV2(b *testing.B) {
	for _, sc := range scenarios {
		for _, size := range benchSizes {
			b.Run(variantName(benchV2, "%s/%dx%d", sc.name, size[0], size[1]), func(b *testing.B) {
				s := playVariant(b, startLoopbackCider(b), benchV2, sc, size[0], size[1], nil)
				_ = s.view()
				b.ReportAllocs()
				for b.Loop() {
					_ = s.view()
				}
			})
		}
	}
}

func BenchmarkViewColdV2(b *testing.B) {
	for _, sc := range scenarios {
		for _, size := range benchSizes {
			b.Run(variantName(benchV2, "%s/%dx%d", sc.name, size[0], size[1]), func(b *testing.B) {
				s := playVariant(b, startLoopbackCider(b), benchV2, sc, size[0], size[1], nil)
				sizes := [2]tea.WindowSizeMsg{{Width: size[0] - 1, Height: size[1]}, {Width: size[0], Height: size[1]}}
				i := 0
				b.ReportAllocs()
				for b.Loop() {
					next, _ := s.model.Update(sizes[i&1])
					s.model = next
					_ = s.view()
					i++
				}
			})
		}
	}
}

func BenchmarkStatusTickV2(b *testing.B) {
	for _, size := range benchSizes {
		b.Run(variantName(benchV2, "%dx%d", size[0], size[1]), func(b *testing.B) {
			s := newVariantSession(b, startLoopbackCider(b), benchV2)
			s.boot(size[0], size[1])
			typ := frameMsgType(b, s)
			_ = s.view()
			at := time.Now()
			b.ReportAllocs()
			for b.Loop() {
				at = at.Add(time.Second)
				next, _ := s.model.Update(frameAt(typ, at))
				s.model = next
				_ = s.view()
			}
		})
	}
}

func BenchmarkThemeSwapV2(b *testing.B) {
	specs := [2]theme.Spec{{Mode: theme.ModeDark, Family: theme.FamilyGruvbox}, {Mode: theme.ModeDark, Family: theme.FamilyEverforest}}
	for _, size := range benchSizes {
		b.Run(variantName(benchV2, "%dx%d", size[0], size[1]), func(b *testing.B) {
			s := newVariantSession(b, startLoopbackCider(b), benchV2)
			s.boot(size[0], size[1])
			sizes := [2]tea.WindowSizeMsg{{Width: size[0] - 1, Height: size[1]}, {Width: size[0], Height: size[1]}}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				_ = theme.Compile(specs[i&1], termenv.TrueColor)
				next, _ := s.model.Update(sizes[i&1])
				s.model = next
				_ = s.view()
				i++
			}
		})
	}
}
