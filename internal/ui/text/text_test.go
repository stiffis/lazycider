package text

import (
	"strings"
	"testing"
	"time"
)

func TestFitIsExactAndSanitized(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 4, "abc…"},
		{"ＶａｐｏｒｗａｖｅＸ", 8, "Ｖａｐ… "},
		{"\x1b[2Jhi", 4, "[2J…"},
		{"a‮b", 3, "ab "},
		{"x", 0, ""},
	}
	for _, c := range cases {
		got := Fit(c.in, c.w)
		if got != c.want || Width(got) != max(c.w, 0) {
			t.Errorf("Fit(%q,%d) = %q (width %d), want %q", c.in, c.w, got, Width(got), c.want)
		}
		if strings.ContainsRune(got, 0x1b) {
			t.Errorf("Fit(%q) kept ESC", c.in)
		}
	}
}

func TestTruncateNeverWidens(t *testing.T) {
	if got := Truncate("ab", 5); got != "ab" {
		t.Fatalf("Truncate = %q", got)
	}
	if got := Truncate("abcdef", 3); got != "ab…" {
		t.Fatalf("Truncate = %q", got)
	}
	if got := Pad("ab", 4); got != "ab  " {
		t.Fatalf("Pad = %q", got)
	}
}

func TestWidthSanitizesFirst(t *testing.T) {
	if got := Width("\x1b]52;c;SGVsbG8=\x07ok"); got != Width("]52;c;SGVsbG8=ok") {
		t.Fatalf("Width = %d", got)
	}
	if Width("教育") != 4 {
		t.Fatal("wide runes count 2")
	}
}

func TestFitIsLinearInWidthNotInput(t *testing.T) {
	huge := strings.Repeat("教", 4<<20)
	start := time.Now()
	for i := 0; i < 100; i++ {
		if got := Fit(huge, 6); got != "教教… " {
			t.Fatalf("Fit = %q", got)
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Fit on a 12 MB input took %v", d)
	}
}

func TestAppendFitASCIIDoesNotAllocate(t *testing.T) {
	buf := make([]byte, 0, 64)
	if n := testing.AllocsPerRun(100, func() { buf = AppendFit(buf[:0], "Tokyo", 12) }); n != 0 {
		t.Fatalf("AppendFit allocates %v", n)
	}
	if string(AppendFit(nil, "Tokyo Jihen", 6)) != "Tokyo…" {
		t.Fatal("AppendFit slow path")
	}
}
