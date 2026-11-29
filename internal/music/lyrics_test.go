package music

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestParseLyricsAndFollowPosition(t *testing.T) {
	doc := ParseLyrics("[offset:+50]\n[00:01.20]First\n[00:03.005][00:04.00]Again\n[00:05.00]", "LRCLIB")
	if doc.Text != "First\nAgain" {
		t.Fatalf("plain lyrics = %q", doc.Text)
	}
	if len(doc.Lines) != 4 || doc.Lines[0].StartMS != 1250 || doc.Lines[1].StartMS != 3055 || doc.Lines[3].Text != "" {
		t.Fatalf("parsed cues = %+v", doc.Lines)
	}
	for _, test := range []struct {
		position int64
		want     int
	}{{0, -1}, {1250, 0}, {3999, 1}, {4050, 2}, {8000, 3}, {1500, 0}} {
		if got := doc.ActiveLine(test.position); got != test.want {
			t.Fatalf("ActiveLine(%d)=%d, want %d", test.position, got, test.want)
		}
	}
}

func TestParseLyricsMergesSimultaneousVocals(t *testing.T) {
	doc := ParseLyrics("[00:01.00]Lead\n[00:01.00]Backing", "test")
	if len(doc.Lines) != 1 || doc.Lines[0].Text != "Lead\nBacking" {
		t.Fatalf("simultaneous lines = %+v", doc.Lines)
	}
}

func TestRES01_ParseLinear(t *testing.T) {
	raw := strings.Repeat("[00:01.00]Lead\n", maxLyricCues) + "[00:02.00]discarded"
	doc := ParseLyrics(raw, "test")
	if len(doc.Lines) != 1 || len(doc.Lines[0].Text) > maxCueBytes || strings.Contains(doc.Text, "discarded") {
		t.Fatalf("got %d cues and %d bytes of lyrics", len(doc.Lines), len(doc.Text))
	}
	stamped := strings.Repeat("[00:01]", maxLineStamps) + "[00:02]first\n[00:03]discarded"
	if doc := ParseLyrics(stamped, "test"); len(doc.Lines) != 1 || doc.Lines[0].StartMS != 1000 || doc.Text != "first" {
		t.Fatalf("stamps beyond cap were interpreted: %+v", doc)
	}
}

func TestSECFS14_OffsetClamp(t *testing.T) {
	for _, tc := range []struct {
		offset string
		want   int64
	}{
		{"+99999999999999999999", 601200},
		{"-99999999999999999999", 0},
		{"-1000", 200},
	} {
		doc := ParseLyrics("[offset:"+tc.offset+"]\n[00:01.20]test", "test")
		if len(doc.Lines) != 1 || doc.Lines[0].StartMS != tc.want {
			t.Errorf("offset %s: got %+v, want %d", tc.offset, doc.Lines, tc.want)
		}
	}
}

func FuzzParseLyrics(f *testing.F) {
	f.Add("[offset:+50]\n[00:01.00][00:02]First\n[00:02]Second")
	f.Add(strings.Repeat("ñ", MaxLyricsBytes/2+1))
	f.Fuzz(func(t *testing.T, raw string) {
		doc := ParseLyrics(raw, "test")
		if !utf8.ValidString(doc.Text) || len(doc.Lines) > maxLyricCues {
			t.Fatal("invalid or unbounded lyrics")
		}
		last := int64(-1)
		for _, cue := range doc.Lines {
			if cue.StartMS <= last || len(cue.Text) > maxCueBytes || !utf8.ValidString(cue.Text) {
				t.Fatalf("invalid cue: %+v", cue)
			}
			last = cue.StartMS
		}
	})
}

func BenchmarkParseLyricsWorstCase(b *testing.B) {
	raw := strings.Repeat("[00:01.00]Backing vocal\n", maxLyricCues)
	b.ReportAllocs()
	for b.Loop() {
		ParseLyrics(raw, "test")
	}
}

func TestInvariantB22_NextChangeFollowsActiveLine(t *testing.T) {
	doc := ParseLyrics("[00:01.00]a\n[00:03.50]b\n[00:03.50]c\n[00:07.00]d", "test")
	for _, tc := range []struct {
		pos  time.Duration
		want time.Duration
		ok   bool
	}{
		{0, time.Second, true},
		{-time.Second, 2 * time.Second, true},
		{999 * time.Millisecond, time.Millisecond, true},
		{time.Second, 2500 * time.Millisecond, true},
		{3500 * time.Millisecond, 3500 * time.Millisecond, true},
		{7 * time.Second, 0, false},
		{time.Hour, 0, false},
	} {
		got, ok := doc.NextChange(tc.pos)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NextChange(%v) = %v, %v; want %v, %v", tc.pos, got, ok, tc.want, tc.ok)
		}
		if ok {
			at := tc.pos + got
			if doc.ActiveLine(at.Milliseconds()) == doc.ActiveLine(tc.pos.Milliseconds()) {
				t.Errorf("ActiveLine does not change at %v", at)
			}
		}
	}
	if _, ok := (Lyrics{Text: "plain"}).NextChange(0); ok {
		t.Error("unsynced lyrics have a next change")
	}
}
