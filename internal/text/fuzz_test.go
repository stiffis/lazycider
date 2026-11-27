package text

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

var fuzzSeeds = []string{
	"",
	"plain ascii",
	"a\tb\nc\rd",
	"\x1b]52;c;SGVsbG8=\x07",
	"\x1b[2J\u009b31m",
	"\u202eevil\u2066\u2069",
	"\U0010eeee\u0305\u030d\u030e",
	"e\u0301\u0302\u0303\u0304\u0305",
	"\U0001f468\u200d\U0001f469\u200c",
	"❤\ufe0f\U000e0100",
	"\xff\xfe\xc3",
	"  many   spaces  ",
	"\ufdd0\uffff\U0001fffe",
}

func firstUnsafe(s string) (rune, bool) {
	for _, r := range s {
		switch {
		case r == '\u200c' || r == '\u200d':
		case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Co, r):
			return r, true
		case r >= 0xfdd0 && r <= 0xfdef, r&0xfffe == 0xfffe:
			return r, true
		case r == '\u2028' || r == '\u2029':
			return r, true
		}
	}
	return 0, false
}

func maxMarkRun(s string) int {
	longest, run := 0, 0
	for _, r := range s {
		switch {
		case r == '\u200c' || r == '\u200d':
		case unicode.In(r, unicode.Mn, unicode.Me):
			run++
			longest = max(longest, run)
		default:
			run = 0
		}
	}
	return longest
}

func FuzzSanitize(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := Sanitize(s)
		if !utf8.ValidString(out) {
			t.Fatalf("Sanitize(%q) = %q is not valid UTF-8", s, out)
		}
		if r, bad := firstUnsafe(out); bad {
			t.Fatalf("Sanitize(%q) = %q contains %U", s, out, r)
		}
		if strings.Contains(out, "\U0010eeee") {
			t.Fatalf("Sanitize(%q) kept the kitty placeholder", s)
		}
		if n := maxMarkRun(out); n > MaxMarks {
			t.Fatalf("Sanitize(%q) = %q keeps %d consecutive marks", s, out, n)
		}
		if again := Sanitize(out); again != out {
			t.Fatalf("Sanitize is not idempotent: %q -> %q -> %q", s, out, again)
		}
		if isPrintableASCII(s) && out != s {
			t.Fatalf("Sanitize changed printable ASCII %q to %q", s, out)
		}
	})
}

func FuzzClean(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, 8)
		f.Add(s, MaxName)
	}
	f.Fuzz(func(t *testing.T, s string, n int) {
		n %= 2 * MaxName
		out := Clean(s, n)
		if !utf8.ValidString(out) {
			t.Fatalf("Clean(%q, %d) = %q is not valid UTF-8", s, n, out)
		}
		if r, bad := firstUnsafe(out); bad {
			t.Fatalf("Clean(%q, %d) = %q contains %U", s, n, out, r)
		}
		if c := utf8.RuneCountInString(out); c > max(n, 0) {
			t.Fatalf("Clean(%q, %d) returned %d runes", s, n, c)
		}
		if again := Clean(out, n); again != out {
			t.Fatalf("Clean is not idempotent: %q -> %q -> %q", s, out, again)
		}
		if !IsClean(out) {
			t.Fatalf("IsClean(%q) = false for Clean output", out)
		}
		if IsClean(s) != (Clean(s, len(s)) == s) {
			t.Fatalf("IsClean(%q) disagrees with Clean", s)
		}
	})
}
