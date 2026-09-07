package music

import "testing"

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
