package probe

import (
	"bytes"
	"testing"
	"time"
)

func TestINFO01_DeeplyNestedRepliesParseInLinearTime(t *testing.T) {
	inputs := [][]byte{
		bytes.Repeat([]byte("\x1b]"), 10000),
		bytes.Repeat([]byte("\x1b["), 10000),
		append(bytes.Repeat([]byte("\x1b]4;"), 10000), '\a'),
		bytes.Repeat([]byte("\x1b]11;rgb:ffff/ffff/ffff\a"), 10000),
	}
	for i, in := range inputs {
		start := time.Now()
		Parse(in)
		if d := time.Since(start); d > time.Second {
			t.Fatalf("input %d took %v", i, d)
		}
	}
}

func FuzzProbeParse(f *testing.F) {
	for _, s := range []string{
		"\x1b]11;rgb:0000/0000/0000\a\x1b[?62;22c",
		"\x1b]10;rgb:ffff/ffff/ffff\x1b\\",
		"\x1b]4;1;rgb:aa/bb/cc;2;rgb:1/2/3\a",
		"\x1b[?2031;1$y",
		"\x1b]11;rgb:zz/0/0\a",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		r := Parse(b)
		if !r.Ran {
			t.Fatal("Ran not set")
		}
		if r.Source == SourceOSC11 && !r.HasBG {
			t.Fatal("OSC 11 source without a background")
		}
		for i := 0; i < 16; i++ {
			if !r.Has(i) && r.Palette[i] != (RGB{}) {
				t.Fatalf("palette slot %d filled without its mask bit", i)
			}
		}
	})
}
