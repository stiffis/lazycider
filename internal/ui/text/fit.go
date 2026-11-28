package text

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	core "github.com/stiffis/lazycider/internal/text"
)

const ellipsis = "…"

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

func cut(s string, w int) string {
	limit := 4*w + 16
	if len(s) <= limit {
		return s
	}
	n := 0
	for i := range s {
		if n == limit {
			return s[:i]
		}
		n++
	}
	return s
}

func clean(s string, w int) string { return core.Sanitize(cut(s, w)) }

func measure(s string) int {
	if ascii(s) {
		return len(s)
	}
	return ansi.StringWidth(s)
}

func truncate(s string, w int) string {
	if measure(s) <= w {
		return s
	}
	if ascii(s) {
		return s[:w-1] + ellipsis
	}
	out := ansi.Truncate(s, w, ellipsis)
	if gap := w - measure(out); gap > 0 {
		out += strings.Repeat(" ", gap)
	}
	return out
}

func pad(s string, w int) string {
	if n := measure(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func width(s string) int { return measure(core.Sanitize(s)) }

func truncateTo(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return truncate(clean(s, w), w)
}

func padTo(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return pad(truncate(clean(s, w), w), w)
}

func fit(s string, w int) string { return padTo(s, w) }

func appendFit(dst []byte, s string, w int) []byte {
	if w <= 0 {
		return dst
	}
	if len(s) <= w && ascii(s) {
		dst = append(dst, s...)
		for i := len(s); i < w; i++ {
			dst = append(dst, ' ')
		}
		return dst
	}
	return append(dst, fit(s, w)...)
}
