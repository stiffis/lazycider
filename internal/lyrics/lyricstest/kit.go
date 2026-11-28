package lyricstest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

type Outcome uint8

const (
	Miss Outcome = iota
	Plain
	Synced
)

func (o Outcome) String() string {
	switch o {
	case Plain:
		return "plain"
	case Synced:
		return "synced"
	}
	return "miss"
}

type Fake struct {
	id     string
	synced bool
	mu     sync.Mutex
	result Outcome
	text   string
	calls  int
}

func NewFake(id string, synced bool) *Fake { return &Fake{id: id, synced: synced} }

func (f *Fake) Set(o Outcome) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.result, f.text = o, ""
}

func (f *Fake) SetText(raw string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = raw
}

func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *Fake) ID() string { return f.id }

func (f *Fake) Synced() bool { return f.synced }

func (f *Fake) Applicable(q lyrics.Query) bool {
	if f.id == "backend" {
		return strings.TrimSpace(q.Track.Ref.ID) != ""
	}
	return lyrics.HasTitleAndArtist(q)
}

func (f *Fake) Lyrics(ctx context.Context, q lyrics.Query) (music.Lyrics, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if err := ctx.Err(); err != nil {
		return music.Lyrics{}, err
	}
	if f.text != "" {
		return lyrics.Document(f.text, f.id), nil
	}
	switch f.result {
	case Synced:
		return music.ParseLyrics("[00:01.00]"+f.id+" synced", f.id), nil
	case Plain:
		return music.ParseLyrics(f.id+" plain", f.id), nil
	}
	return music.Lyrics{}, music.ErrNoLyrics
}

func (f *Fake) Descriptor() lyrics.Descriptor {
	return lyrics.Descriptor{ID: f.id, Name: f.id, Synced: f.synced, Remote: f.id != "backend", New: func(lyrics.Env) lyrics.Provider { return f }}
}

type Case struct {
	Backend, LRCLIB, OVH Outcome
	Source               string
	Synced               bool
	Tried                []string
}

func (c Case) Name() string {
	return fmt.Sprintf("backend=%s/lrclib=%s/ovh=%s", c.Backend, c.LRCLIB, c.OVH)
}

func v1(b, l, o Outcome) (string, bool, []string) {
	tried := []string{"backend"}
	if b == Synced {
		return "backend", true, tried
	}
	tried = append(tried, "lrclib")
	if l == Synced {
		return "lrclib", true, tried
	}
	if l == Plain && b != Plain {
		return "lrclib", false, tried
	}
	if b == Plain {
		return "backend", false, tried
	}
	tried = append(tried, "ovh")
	if o == Plain {
		return "ovh", false, tried
	}
	return "", false, tried
}

func Cases() []Case {
	var out []Case
	for _, b := range []Outcome{Synced, Plain, Miss} {
		for _, l := range []Outcome{Synced, Plain, Miss} {
			for _, o := range []Outcome{Plain, Miss} {
				src, synced, tried := v1(b, l, o)
				out = append(out, Case{Backend: b, LRCLIB: l, OVH: o, Source: src, Synced: synced, Tried: tried})
			}
		}
	}
	return out
}

func Query() lyrics.Query {
	return lyrics.Query{Track: music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "kit.1"}, Title: "Song", Artist: "Artist", Album: "Album"}}
}

func Run(t *testing.T, newChain func(ds []lyrics.Descriptor) *lyrics.Chain) {
	t.Helper()
	for _, c := range Cases() {
		t.Run(c.Name(), func(t *testing.T) {
			b, l, o := NewFake("backend", true), NewFake("lrclib", true), NewFake("ovh", false)
			b.Set(c.Backend)
			l.Set(c.LRCLIB)
			o.Set(c.OVH)
			chain := newChain([]lyrics.Descriptor{b.Descriptor(), l.Descriptor(), o.Descriptor()})
			doc, tried, err := chain.Lyrics(context.Background(), Query())
			if strings.Join(tried, ",") != strings.Join(c.Tried, ",") {
				t.Errorf("tried %v, want %v", tried, c.Tried)
			}
			for _, f := range []*Fake{b, l, o} {
				want := 0
				for _, id := range c.Tried {
					if id == f.ID() {
						want = 1
					}
				}
				if f.Calls() != want {
					t.Errorf("%s was called %d times, want %d", f.ID(), f.Calls(), want)
				}
			}
			if c.Source == "" {
				if err == nil {
					t.Fatalf("no provider had lyrics, got %+v", doc)
				}
				return
			}
			if err != nil {
				t.Fatalf("Lyrics: %v", err)
			}
			if doc.Source != c.Source || (len(doc.Lines) > 0) != c.Synced {
				t.Fatalf("got source %q synced %v, want %q synced %v", doc.Source, len(doc.Lines) > 0, c.Source, c.Synced)
			}
			RequireClean(t, doc)
		})
	}
}

func RequireClean(t *testing.T, doc music.Lyrics) {
	t.Helper()
	if !text.IsClean(doc.Source) {
		t.Errorf("source %q is not clean", doc.Source)
	}
	for _, line := range strings.Split(doc.Text, "\n") {
		if !text.IsClean(line) || len([]rune(line)) > text.MaxLyricLine {
			t.Errorf("lyrics line %q is not clean or too long", line)
		}
	}
	if n := len([]rune(doc.Text)); n > text.MaxLyricsDoc {
		t.Errorf("document has %d runes, cap %d", n, text.MaxLyricsDoc)
	}
	for _, l := range doc.Lines {
		for _, part := range strings.Split(l.Text, "\n") {
			if !text.IsClean(part) {
				t.Errorf("cue %q is not clean", part)
			}
		}
	}
}
