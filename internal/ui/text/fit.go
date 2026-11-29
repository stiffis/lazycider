package text

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	core "github.com/stiffis/lazycider/internal/text"
)

const (
	ellipsis = "…"
	spaces   = "                                                                                                                                "
)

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

func clean(s string, w int) string {
	s = cut(s, w)
	if ascii(s) {
		return s
	}
	return core.Sanitize(s)
}

func measure(s string) int {
	if ascii(s) {
		return len(s)
	}
	return ansi.StringWidth(s)
}

func appendSpaces(dst []byte, n int) []byte {
	for n > 0 {
		k := min(n, len(spaces))
		dst = append(dst, spaces[:k]...)
		n -= k
	}
	return dst
}

func repeatSpaces(n int) string {
	if n <= len(spaces) {
		return spaces[:n]
	}
	return strings.Repeat(" ", n)
}

func truncate(s string, w int) string {
	if ascii(s) {
		if len(s) <= w {
			return s
		}
		return s[:w-1] + ellipsis
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	out := ansi.Truncate(s, w, ellipsis)
	if gap := w - ansi.StringWidth(out); gap > 0 {
		out += repeatSpaces(gap)
	}
	return out
}

func pad(s string, w int) string {
	if n := measure(s); n < w {
		return s + repeatSpaces(w-n)
	}
	return s
}

func width(s string) int {
	if ascii(s) {
		return len(s)
	}
	n := 0
	for s != "" {
		i := strings.IndexByte(s, 0x1b)
		if i < 0 {
			return n + measureClean(s)
		}
		n += measureClean(s[:i])
		s = s[i:]
		if j := sgrLen(s); j > 0 {
			s = s[j:]
			continue
		}
		s = s[1:]
	}
	return n
}

func measureClean(s string) int {
	if ascii(s) {
		return len(s)
	}
	return ansi.StringWidth(core.Sanitize(s))
}

func sgrLen(s string) int {
	if len(s) < 3 || s[1] != '[' {
		return 0
	}
	for j := 2; j < len(s); j++ {
		switch c := s[j]; {
		case c >= '0' && c <= '9', c == ';', c == ':':
		case c == 'm':
			return j + 1
		default:
			return 0
		}
	}
	return 0
}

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
	if len(s) == w && ascii(s) {
		return s
	}
	return pad(truncate(clean(s, w), w), w)
}

func fit(s string, w int) string { return padTo(s, w) }

func appendFit(dst []byte, s string, w int) []byte {
	if w <= 0 {
		return dst
	}
	if ascii(s) {
		if len(s) <= w {
			return appendSpaces(append(dst, s...), w-len(s))
		}
		return append(append(dst, s[:w-1]...), ellipsis...)
	}
	return append(dst, fit(s, w)...)
}

func appendFitRight(dst []byte, s string, w int) []byte {
	if w <= 0 {
		return dst
	}
	if ascii(s) && len(s) <= w {
		return append(appendSpaces(dst, w-len(s)), s...)
	}
	t := truncate(clean(s, w), w)
	return append(appendSpaces(dst, w-measure(t)), t...)
}
