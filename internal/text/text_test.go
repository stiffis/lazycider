package text

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeTable(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"ascii", "Hello, World ~", "Hello, World ~"},
		{"ascii spaces kept", "a   b  ", "a   b  "},
		{"tab newline cr", "a\tb\nc\rd", "a b c d"},
		{"line and paragraph separators", "a\u2028b\u2029c", "a b c"},
		{"c0 and esc", "a\x00b\x1b[2Jc\x07", "ab[2Jc"},
		{"del", "a\x7fb", "ab"},
		{"c1 csi", "a\u009b2Jb\u0085c", "a2Jbc"},
		{"osc 52", "x\x1b]52;c;SGVsbG8=\x07y", "x]52;c;SGVsbG8=y"},
		{"bidi overrides", "a\u202ab\u202bc\u202cd\u202de\u202ef", "abcdef"},
		{"bidi isolates", "a\u2066b\u2067c\u2068d\u2069e", "abcde"},
		{"arabic letter mark and lrm rlm", "a\u061cb\u200ec\u200fd", "abcd"},
		{"bom and interlinear", "\ufeffa\ufff9b\ufffac\ufffbd", "abcd"},
		{"soft hyphen", "co\u00adop", "coop"},
		{"zwj kept", "\U0001f468\u200d\U0001f469", "\U0001f468\u200d\U0001f469"},
		{"zwnj kept", "a\u200cb", "a\u200cb"},
		{"zero width space dropped", "a\u200bb", "ab"},
		{"tag characters dropped", "\U0001f3f4\U000e0067\U000e007f", "\U0001f3f4"},
		{"private use", "a\ue000b\U000f0000c", "abc"},
		{"kitty placeholder", "a\U0010eeee\u0305\u030db", "a\u0305\u030db"},
		{"noncharacters", "a\ufdd0b\ufdefc\ufffed\uffffe\U0001fffef", "abcdef"},
		{"variation selectors kept", "❤\ufe0f 葛\U000e0100", "❤\ufe0f 葛\U000e0100"},
		{"three marks kept", "e\u0301\u0302\u0303", "e\u0301\u0302\u0303"},
		{"fourth mark dropped", "e\u0301\u0302\u0303\u0304\u0305f\u0301", "e\u0301\u0302\u0303f\u0301"},
		{"enclosing mark counts", "1\ufe0f\u20e3", "1\ufe0f\u20e3"},
		{"joiner does not reset marks", "e\u0301\u0302\u0303\u200d\u0304", "e\u0301\u0302\u0303\u200d"},
		{"invalid utf8", "a\xffb\xc3", "a\ufffdb\ufffd"},
		{"accents kept", "Beyoncé — Café", "Beyoncé — Café"},
		{"cjk kept", "坂本龍一", "坂本龍一"},
		{"nbsp kept", "a\u00a0b", "a\u00a0b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sanitize(tc.in); got != tc.want {
				t.Fatalf("Sanitize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestTERM03_SanitizeDropsFormatPrivateUseAndCapsMarks(t *testing.T) {
	in := "T\u00adi\u202et\U0010eeee\u0305\u0305\u0305\u0305\u0305l\ue000e\u2028x"
	got := Sanitize(in)
	want := "Tit\u0305\u0305\u0305le x"
	if got != want {
		t.Fatalf("Sanitize(%q) = %q, want %q", in, got, want)
	}
	assertSafe(t, got)
}

func TestSECFS16_SanitizeDropsBidiControlsAndKittyPlaceholder(t *testing.T) {
	controls := []rune{0x061c, 0x200e, 0x200f, 0x202a, 0x202b, 0x202c, 0x202d, 0x202e, 0x2066, 0x2067, 0x2068, 0x2069, 0xfeff, 0xfff9, 0xfffa, 0xfffb, 0x10eeee, 0x009b, 0x001b, 0x007f}
	for _, r := range controls {
		in := "ab" + string(r) + "cd"
		if got := Sanitize(in); got != "abcd" {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, "abcd")
		}
	}
	if got := Sanitize("a\xffb"); got != "a\ufffdb" {
		t.Errorf("invalid UTF-8 not replaced: %q", got)
	}
}

func TestCleanTable(t *testing.T) {
	cases := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"empty", "", 10, ""},
		{"zero max", "abc", 0, ""},
		{"negative max", "abc", -1, ""},
		{"trim", "  abc  ", 10, "abc"},
		{"collapse", "a   b \t\n c", 10, "a b c"},
		{"cut on rune boundary", "ñandú", 3, "ñan"},
		{"cut then trim", "ab cd", 3, "ab"},
		{"controls then collapse", "a \x1b b", 10, "a b"},
		{"only spaces", " \t\n ", 10, ""},
		{"cut keeps marks under cap", "e\u0301\u0302x", 2, "e\u0301"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Clean(tc.in, tc.max); got != tc.want {
				t.Fatalf("Clean(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
			}
			if got := CleanBytes([]byte(tc.in), tc.max); got != tc.want {
				t.Fatalf("CleanBytes(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
			}
		})
	}
}

func TestIsClean(t *testing.T) {
	cases := map[string]bool{
		"":              true,
		"abc":           true,
		"a b":           true,
		"a  b":          false,
		" a":            false,
		"a ":            false,
		"a\tb":          false,
		"Café — Bar":    true,
		"a\u202eb":      false,
		"e\u0301\u0302": true,
		"a\xffb":        false,
	}
	for in, want := range cases {
		if got := IsClean(in); got != want {
			t.Errorf("IsClean(%q) = %v, want %v", in, got, want)
		}
		if got := Clean(in, len(in)) == in; got != want {
			t.Errorf("Clean(%q, len) == input is %v, want %v", in, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"abc", 5, "abc"},
		{"abc", 2, "ab"},
		{"ñandú", 4, "ñand"},
		{"ñandú", 5, "ñandú"},
		{"abc", 0, ""},
	}
	for _, tc := range cases {
		if got := Truncate(tc.in, tc.max); got != tc.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
}

func TestSanitizeASCIIDoesNotAllocate(t *testing.T) {
	s := strings.Repeat("Some Track Title - Artist ", 8)
	if n := testing.AllocsPerRun(100, func() { _ = Sanitize(s) }); n != 0 {
		t.Fatalf("Sanitize allocated %v times on ASCII input", n)
	}
	u := "Beyoncé — Café 坂本龍一"
	if n := testing.AllocsPerRun(100, func() { _ = Sanitize(u) }); n != 0 {
		t.Fatalf("Sanitize allocated %v times on clean non-ASCII input", n)
	}
	if n := testing.AllocsPerRun(100, func() { _ = IsClean(s) }); n != 0 {
		t.Fatalf("IsClean allocated %v times on ASCII input", n)
	}
}

func BenchmarkSanitizeASCII(b *testing.B) {
	s := strings.Repeat("Some Track Title - Artist ", 8)
	b.ReportAllocs()
	for b.Loop() {
		_ = Sanitize(s)
	}
}

func BenchmarkSanitizeHostile(b *testing.B) {
	s := strings.Repeat("Ti\u202etle\x1b]52;\u0301\u0301\u0301\u0301 ", 8)
	b.ReportAllocs()
	for b.Loop() {
		_ = Sanitize(s)
	}
}

func assertSafe(t *testing.T, s string) {
	t.Helper()
	if !utf8.ValidString(s) {
		t.Fatalf("output %q is not valid UTF-8", s)
	}
	if r, bad := firstUnsafe(s); bad {
		t.Fatalf("output %q contains unsafe rune %U", s, r)
	}
}
