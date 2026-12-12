package all

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/lyrics/lyricstest"
	"github.com/stiffis/lazycider/internal/lyrics/ovh"
	"github.com/stiffis/lazycider/internal/music"
)

type source struct {
	doc   music.Lyrics
	err   error
	calls int
}

func (s *source) Lyrics(context.Context, music.Track) (music.Lyrics, error) {
	s.calls++
	return s.doc, s.err
}

func TestProvidersAreListedInTheDefaultOrder(t *testing.T) {
	var ids []string
	for _, d := range Providers() {
		ids = append(ids, d.ID)
		if d.New == nil {
			t.Errorf("%s has no constructor", d.ID)
		}
		if d.Remote && len(d.Hosts) == 0 {
			t.Errorf("%s is remote without hosts", d.ID)
		}
	}
	if strings.Join(ids, ",") != "backend,lrclib,lyricsovh" || strings.Join(Defaults("cider").Order, ",") != "backend,lrclib,lyricsovh" {
		t.Fatalf("order %v", ids)
	}
}

func TestRemoteProvidersAreOnOnlyForCider(t *testing.T) {
	if d := Defaults("cider"); d.Disabled["lrclib"] || d.Disabled[ovh.ID] || d.BreakAfter[BackendID] != 1 {
		t.Fatalf("cider defaults %+v", d)
	}
	for _, kind := range []string{"mpd", "mpris"} {
		if d := Defaults(kind); !d.Disabled["lrclib"] || !d.Disabled[ovh.ID] {
			t.Errorf("%s enables remote providers: %+v", kind, d.Disabled)
		}
	}
}

func TestBackendProviderUsesTheSourceAndCleans(t *testing.T) {
	src := &source{doc: music.ParseLyrics("[00:01.00]a‮\n[00:02.00]b", "Cider\x1b]0;x\x07")}
	chain := lyrics.NewChain([]lyrics.Descriptor{Backend()}, lyrics.Env{Backend: src}, lyrics.ChainConfig{})
	doc, tried, err := chain.Lyrics(context.Background(), lyricstest.Query())
	if err != nil || len(doc.Lines) != 2 || strings.Join(tried, ",") != "backend" || doc.Source != "Cider]0;x" {
		t.Fatalf("%+v %v %v", doc, tried, err)
	}
	lyricstest.RequireClean(t, doc)
	q := lyricstest.Query()
	q.Track.Ref.ID = " "
	if _, _, err := chain.Lyrics(context.Background(), q); !errors.Is(err, music.ErrNoLyrics) || src.calls != 1 {
		t.Fatalf("a track without id reached the backend: %v calls %d", err, src.calls)
	}
	chain.SetBackend(nil, "")
	if _, tried, _ := chain.Lyrics(context.Background(), lyricstest.Query()); len(tried) != 0 {
		t.Fatalf("a nil backend was tried: %v", tried)
	}
}
