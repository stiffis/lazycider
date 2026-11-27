package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxName      = 512
	MaxLabel     = 64
	MaxReason    = 200
	MaxLyricLine = 1024
	MaxLyricsDoc = 64 << 10
	MaxMarks     = 3
)

const (
	zwnj = '\u200c'
	zwj  = '\u200d'
)

type class uint8

const (
	keep class = iota
	space
	drop
	mark
	joiner
)

func classify(r rune) class {
	switch {
	case r >= 0x20 && r < 0x7f:
		return keep
	case r == '\t' || r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029':
		return space
	case r < 0xa0:
		return drop
	case r == zwnj || r == zwj:
		return joiner
	case r >= 0xfdd0 && r <= 0xfdef, r&0xfffe == 0xfffe:
		return drop
	case unicode.In(r, unicode.Cf, unicode.Co, unicode.Cs):
		return drop
	case unicode.In(r, unicode.Mn, unicode.Me):
		return mark
	}
	return keep
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func needsSanitize(s string) bool {
	marks := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x20 && c < 0x7f {
			marks = 0
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n <= 1 {
			return true
		}
		i += n
		switch classify(r) {
		case space, drop:
			return true
		case mark:
			marks++
			if marks > MaxMarks {
				return true
			}
		case keep:
			marks = 0
		}
	}
	return false
}

func Sanitize(s string) string {
	if isPrintableASCII(s) || !needsSanitize(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	marks := 0
	for _, r := range s {
		switch classify(r) {
		case keep:
			marks = 0
			b.WriteRune(r)
		case space:
			marks = 0
			b.WriteByte(' ')
		case mark:
			marks++
			if marks <= MaxMarks {
				b.WriteRune(r)
			}
		case joiner:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isTidy(s string) bool {
	if s == "" {
		return true
	}
	if s[0] == ' ' || s[len(s)-1] == ' ' {
		return false
	}
	return !strings.Contains(s, "  ")
}

func collapse(s string) string {
	s = strings.Trim(s, " ")
	if !strings.Contains(s, "  ") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	prev := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' {
			if prev {
				continue
			}
			prev = true
		} else {
			prev = false
		}
		b.WriteByte(c)
	}
	return b.String()
}

func Truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if len(s) <= maxRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == maxRunes {
			return s[:i]
		}
		n++
	}
	return s
}

func Clean(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	s = collapse(Sanitize(s))
	if t := Truncate(s, maxRunes); len(t) != len(s) {
		s = strings.TrimRight(t, " ")
	}
	return s
}

func CleanBytes(b []byte, maxRunes int) string {
	return Clean(string(b), maxRunes)
}

func IsClean(s string) bool {
	if isPrintableASCII(s) {
		return isTidy(s)
	}
	if !isTidy(s) || needsSanitize(s) {
		return false
	}
	return true
}
