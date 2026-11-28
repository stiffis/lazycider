package ttyin

import (
	"bytes"
	"io"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestFilterStripsRepliesOnlyWhileArmed(t *testing.T) {
	reply := "\x1b]11;rgb:2828/2828/2828\x1b\\\x1b[?2031;2$y\x1b[?62;22c"
	c := &clock{t: time.Unix(100, 0)}
	f := New(bytes.NewReader([]byte("j"+reply+"k")), c.now)
	f.Arm(150 * time.Millisecond)
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	if got := string(buf[:n]); got != "jk" {
		t.Fatalf("armed read = %q", got)
	}
	if r := f.Captured(); !r.HasBG || !r.SchemeNotify {
		t.Fatalf("captured reply not parsed: %+v", r)
	}
	c.t = c.t.Add(time.Second)
	f.src = bytes.NewReader([]byte(reply))
	n, _ = f.Read(buf)
	if got := string(buf[:n]); got != reply {
		t.Fatalf("unarmed read changed the input: %q", got)
	}
}

func TestFilterKeepsKeysAndPartialSequences(t *testing.T) {
	for _, in := range []string{
		"\x1b[A\x1b[1;5C\x1bOP",
		"\x1b]11;rgb:28/28/28",
		"\x1b[?62;22",
		"\x1b]52;c;SGVsbG8=\x07",
		"\x1b[200~paste\x1b[201~",
		"\x1b",
		"\x1b]11;\x1b[A",
	} {
		if got := string(Strip([]byte(in), true, nil, nil)); got != in {
			t.Errorf("Strip(%q) = %q", in, got)
		}
	}
}

func TestFilterReportsSchemeChangesAndStripsThem(t *testing.T) {
	var got []bool
	out := Strip([]byte("a\x1b[?997;1nb\x1b[?997;2n"), false, nil, func(d bool) { got = append(got, d) })
	if string(out) != "ab" || len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("out %q, notifications %v", out, got)
	}
}

func TestFilterNeverHoldsBytesAcrossReads(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	r, w := io.Pipe()
	f := New(r, c.now)
	f.Arm(time.Minute)
	go func() {
		w.Write([]byte("\x1b]11;rgb:28"))
		w.Write([]byte("/28/28\x07x"))
		w.Close()
	}()
	var all []byte
	buf := make([]byte, 64)
	for {
		n, err := f.Read(buf)
		all = append(all, buf[:n]...)
		if err != nil {
			break
		}
	}
	if string(all) != "\x1b]11;rgb:28/28/28\x07x" {
		t.Fatalf("split reply = %q", all)
	}
}

func TestFilterIsATermFileForBubbleTea(t *testing.T) {
	f := New(bytes.NewReader(nil), nil)
	if f.Fd() != ^uintptr(0) || f.Name() != "ttyin" {
		t.Fatal("non-file source must not look like a terminal")
	}
}

func FuzzTTYInFilter(f *testing.F) {
	for _, s := range []string{
		"\x1b]11;rgb:2828/2828/2828\x1b\\",
		"j\x1b[?62;22ck",
		"\x1b[?2031;1$y\x1b[?997;1n",
		"\x1b]4;1;rgb:aa/bb/cc\x07\x1b[A",
		"\x1b]11;\x1b]11;\x07",
	} {
		f.Add([]byte(s), true)
	}
	f.Fuzz(func(t *testing.T, b []byte, armed bool) {
		in := append([]byte(nil), b...)
		var capture []byte
		out := Strip(b, armed, &capture, func(bool) {})
		if len(out) > len(in) || len(capture) > maxCapture {
			t.Fatal("filter grew the input")
		}
		if !bytes.Contains(in, []byte{0x1b}) && !bytes.Equal(out, in) {
			t.Fatal("input without ESC was changed")
		}
		if !armed && len(capture) != 0 {
			t.Fatal("captured while unarmed")
		}
		j := 0
		for _, c := range out {
			for j < len(in) && in[j] != c {
				j++
			}
			if j == len(in) {
				t.Fatal("output is not a subsequence of the input")
			}
			j++
		}
	})
}
