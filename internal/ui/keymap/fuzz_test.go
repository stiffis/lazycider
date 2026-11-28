package keymap

import (
	"strings"
	"testing"
	"time"
)

func TestINFO01_DeepNotationParsesInLinearTime(t *testing.T) {
	for _, s := range []string{strings.Repeat("<", 10000), strings.Repeat("<C-w>", 10000), strings.Repeat("<<>>", 10000)} {
		start := time.Now()
		ParseSeq(s)
		if d := time.Since(start); d > time.Second {
			t.Fatalf("%.8q took %v", s, d)
		}
	}
}

func FuzzParseSeq(f *testing.F) {
	for _, s := range []string{"gg", "<C-w>l", "<lt><Space>", "]s", "<Nope>", "\x1b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		seq, err := ParseSeq(s)
		if err != nil {
			return
		}
		again, err := ParseSeq(SeqString(seq))
		if err != nil || SeqString(again) != SeqString(seq) {
			t.Fatalf("%q does not round-trip: %q %v", s, SeqString(seq), err)
		}
	})
}
