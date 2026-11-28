package text

import (
	"testing"

	core "github.com/stiffis/lazycider/internal/text"
)

var sink string

func BenchmarkSanitizeASCII(b *testing.B) {
	s := "Tokyo Jihen - Kabukicho no Joou (Remastered 2024)"
	b.ReportAllocs()
	for b.Loop() {
		sink = core.Sanitize(s)
		sink = clean(s, 40)
	}
}

func BenchmarkFitASCII(b *testing.B) {
	s := "Tokyo Jihen - Kabukicho no Joou"
	b.ReportAllocs()
	for b.Loop() {
		sink = Fit(s, len(s))
	}
}

func BenchmarkFitUnicode(b *testing.B) {
	s := "東京事変 ❤️ 教育 \U0001F1EF\U0001F1F5"
	b.ReportAllocs()
	for b.Loop() {
		sink = Fit(s, 12)
	}
}
