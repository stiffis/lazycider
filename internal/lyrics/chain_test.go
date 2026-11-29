package lyrics_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/lyrics/lyricstest"
	"github.com/stiffis/lazycider/internal/music"
)

func TestInvariantB20_PrecedenceMatchesV1ForAll18Combinations(t *testing.T) {
	if n := len(lyricstest.Cases()); n != 18 {
		t.Fatalf("%d cases, want 18", n)
	}
	lyricstest.Run(t, func(ds []lyrics.Descriptor) *lyrics.Chain {
		return lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{})
	})
}

func fakes() (*lyricstest.Fake, *lyricstest.Fake, *lyricstest.Fake, []lyrics.Descriptor) {
	b, l, o := lyricstest.NewFake("backend", true), lyricstest.NewFake("lrclib", true), lyricstest.NewFake("ovh", false)
	return b, l, o, []lyrics.Descriptor{b.Descriptor(), l.Descriptor(), o.Descriptor()}
}

func TestApplicabilitySkipsProvidersWithoutTheirInputs(t *testing.T) {
	b, l, o, ds := fakes()
	b.Set(lyricstest.Synced)
	l.Set(lyricstest.Synced)
	o.Set(lyricstest.Plain)
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{})
	q := lyricstest.Query()
	q.Track.Ref.ID = ""
	doc, tried, err := c.Lyrics(context.Background(), q)
	if err != nil || doc.Source != "lrclib" || strings.Join(tried, ",") != "lrclib" || b.Calls() != 0 {
		t.Fatalf("no track id: %q %v %v, backend calls %d", doc.Source, tried, err, b.Calls())
	}
	q = lyricstest.Query()
	q.Track.Artist = "  "
	doc, tried, err = c.Lyrics(context.Background(), q)
	if err != nil || doc.Source != "backend" || strings.Join(tried, ",") != "backend" {
		t.Fatalf("no artist: %q %v %v", doc.Source, tried, err)
	}
	b.Set(lyricstest.Miss)
	if _, tried, err := c.Lyrics(context.Background(), q); !errors.Is(err, music.ErrNoLyrics) || strings.Join(tried, ",") != "backend" || l.Calls() != 1 || o.Calls() != 0 {
		t.Fatalf("backend miss without artist: %v %v lrclib %d ovh %d", tried, err, l.Calls(), o.Calls())
	}
}

func TestNET08_DisabledProviderMakesNoCalls(t *testing.T) {
	b, l, o, ds := fakes()
	l.Set(lyricstest.Synced)
	o.Set(lyricstest.Plain)
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{Disabled: map[string]bool{"lrclib": true}})
	doc, tried, err := c.Lyrics(context.Background(), lyricstest.Query())
	if err != nil || doc.Source != "ovh" || l.Calls() != 0 || strings.Join(tried, ",") != "backend,ovh" || b.Calls() != 1 {
		t.Fatalf("%q %v %v lrclib calls %d", doc.Source, tried, err, l.Calls())
	}
	for _, h := range c.Health() {
		if h.ID == "lrclib" && h.Enabled {
			t.Error("a disabled provider reports enabled")
		}
	}
}

func TestOrderIsHonoured(t *testing.T) {
	b, l, _, ds := fakes()
	b.Set(lyricstest.Synced)
	l.Set(lyricstest.Synced)
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{Order: []string{"lrclib", "backend", "lrclib", "nope"}})
	doc, tried, err := c.Lyrics(context.Background(), lyricstest.Query())
	if err != nil || doc.Source != "lrclib" || strings.Join(tried, ",") != "lrclib" {
		t.Fatalf("%q %v %v", doc.Source, tried, err)
	}
	if h := c.Health(); len(h) != 2 || h[0].ID != "lrclib" || h[1].ID != "backend" {
		t.Fatalf("health order %+v", h)
	}
}

func TestCacheServesRepeatsWithoutCalls(t *testing.T) {
	b, l, _, ds := fakes()
	b.Set(lyricstest.Plain)
	l.Set(lyricstest.Miss)
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{CacheEntries: 2})
	for i := 0; i < 3; i++ {
		doc, _, err := c.Lyrics(context.Background(), lyricstest.Query())
		if err != nil || doc.Source != "backend" {
			t.Fatalf("round %d: %q %v", i, doc.Source, err)
		}
	}
	if b.Calls() != 1 || l.Calls() != 1 {
		t.Fatalf("cached document refetched: backend %d lrclib %d", b.Calls(), l.Calls())
	}
	for _, id := range []string{"a", "b", "c"} {
		q := lyricstest.Query()
		q.Track.Ref.ID = id
		_, _, _ = c.Lyrics(context.Background(), q)
	}
	if _, _, _ = c.Lyrics(context.Background(), lyricstest.Query()); b.Calls() != 5 {
		t.Fatalf("an evicted entry was not refetched: backend calls %d", b.Calls())
	}
}

func TestNegativeCacheExpires(t *testing.T) {
	b, l, o, ds := fakes()
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	c := lyrics.NewChain(ds, lyrics.Env{Clock: clk}, lyrics.ChainConfig{CacheEntries: 8, MissTTL: 10 * time.Minute})
	for i := 0; i < 2; i++ {
		if _, _, err := c.Lyrics(context.Background(), lyricstest.Query()); !errors.Is(err, music.ErrNoLyrics) {
			t.Fatalf("round %d: %v", i, err)
		}
	}
	if b.Calls() != 1 || l.Calls() != 1 || o.Calls() != 1 {
		t.Fatalf("a cached miss was retried: %d %d %d", b.Calls(), l.Calls(), o.Calls())
	}
	clk.Advance(10 * time.Minute)
	b.Set(lyricstest.Synced)
	if doc, _, err := c.Lyrics(context.Background(), lyricstest.Query()); err != nil || doc.Source != "backend" {
		t.Fatalf("after the TTL: %q %v", doc.Source, err)
	}
}

func TestBreakerOpensAndHalfOpens(t *testing.T) {
	b, l, _, ds := fakes()
	l.Set(lyricstest.Synced)
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	c := lyrics.NewChain(ds, lyrics.Env{Clock: clk}, lyrics.ChainConfig{BreakAfter: map[string]int{"backend": 1}, HalfOpen: 30 * time.Minute})
	for i := 0; i < 3; i++ {
		if doc, _, err := c.Lyrics(context.Background(), lyricstest.Query()); err != nil || doc.Source != "lrclib" {
			t.Fatalf("round %d: %q %v", i, doc.Source, err)
		}
	}
	if b.Calls() != 1 {
		t.Fatalf("an open breaker still called the backend %d times", b.Calls())
	}
	if h := c.Health(); !h[0].Open || h[0].Misses != 1 {
		t.Fatalf("health %+v", h[0])
	}
	clk.Advance(30 * time.Minute)
	if _, _, _ = c.Lyrics(context.Background(), lyricstest.Query()); b.Calls() != 2 {
		t.Fatalf("half-open did not retry: %d", b.Calls())
	}
	if _, _, _ = c.Lyrics(context.Background(), lyricstest.Query()); b.Calls() != 2 {
		t.Fatalf("a failed half-open probe did not reopen: %d", b.Calls())
	}
	clk.Advance(30 * time.Minute)
	b.Set(lyricstest.Synced)
	if doc, _, _ := c.Lyrics(context.Background(), lyricstest.Query()); doc.Source != "backend" || c.Health()[0].Open || c.Health()[0].Misses != 0 {
		t.Fatalf("a successful probe did not close the breaker: %q %+v", doc.Source, c.Health()[0])
	}
}

func TestReconfigureAndSetBackendResetState(t *testing.T) {
	b, l, _, ds := fakes()
	b.Set(lyricstest.Synced)
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{CacheEntries: 4})
	_, _, _ = c.Lyrics(context.Background(), lyricstest.Query())
	c.Reconfigure(lyrics.ChainConfig{CacheEntries: 4, Disabled: map[string]bool{"backend": true}})
	l.Set(lyricstest.Plain)
	if doc, _, err := c.Lyrics(context.Background(), lyricstest.Query()); err != nil || doc.Source != "lrclib" {
		t.Fatalf("after Reconfigure: %q %v", doc.Source, err)
	}
	c.SetBackend(nil, "None")
	if doc, _, _ := c.Lyrics(context.Background(), lyricstest.Query()); doc.Source != "lrclib" || l.Calls() != 2 {
		t.Fatalf("SetBackend did not clear the cache: %q, lrclib %d", doc.Source, l.Calls())
	}
}

func TestCancelledContextStopsTheWalk(t *testing.T) {
	b, l, _, ds := fakes()
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{BreakAfter: map[string]int{"backend": 1, "lrclib": 1}, HalfOpen: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := c.Lyrics(ctx, lyricstest.Query()); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if b.Calls() != 0 || l.Calls() != 0 {
		t.Fatalf("a cancelled lookup called providers: %d %d", b.Calls(), l.Calls())
	}
	for _, h := range c.Health() {
		if h.Open || h.Misses != 0 {
			t.Fatalf("a cancellation counted as a miss: %+v", h)
		}
	}
}

type slowProvider struct{ *lyricstest.Fake }

func (s slowProvider) Lyrics(ctx context.Context, q lyrics.Query) (music.Lyrics, error) {
	<-ctx.Done()
	return music.Lyrics{}, ctx.Err()
}

func TestTimeoutBoundsEachProvider(t *testing.T) {
	slow := slowProvider{lyricstest.NewFake("backend", true)}
	l := lyricstest.NewFake("lrclib", true)
	l.Set(lyricstest.Synced)
	ds := []lyrics.Descriptor{
		{ID: "backend", Synced: true, New: func(lyrics.Env) lyrics.Provider { return slow }},
		l.Descriptor(),
	}
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{Timeout: 20 * time.Millisecond})
	start := time.Now()
	doc, tried, err := c.Lyrics(context.Background(), lyricstest.Query())
	if err != nil || doc.Source != "lrclib" || strings.Join(tried, ",") != "backend,lrclib" {
		t.Fatalf("%q %v %v", doc.Source, tried, err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("the timeout was not applied: %v", time.Since(start))
	}
}

func TestChainIsSafeForConcurrentUse(t *testing.T) {
	b, l, _, ds := fakes()
	b.Set(lyricstest.Plain)
	l.Set(lyricstest.Synced)
	c := lyrics.NewChain(ds, lyrics.Env{}, lyrics.ChainConfig{CacheEntries: 4, MissTTL: time.Minute, BreakAfter: map[string]int{"backend": 2}, HalfOpen: time.Minute})
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := lyricstest.Query()
			q.Track.Ref.ID = string(rune('a' + i%5))
			_, _, _ = c.Lyrics(context.Background(), q)
			_ = c.Health()
			if i%7 == 0 {
				c.Reconfigure(lyrics.ChainConfig{CacheEntries: 2})
			}
		}()
	}
	wg.Wait()
}

func TestDocumentCleansEveryLine(t *testing.T) {
	f := lyricstest.NewFake("backend", true)
	f.SetText("[00:01.00]one \x1b]52;c;SGVsbG8=\x07‮\n\n[00:02.00]two\x00")
	c := lyrics.NewChain([]lyrics.Descriptor{f.Descriptor()}, lyrics.Env{}, lyrics.ChainConfig{})
	doc, _, err := c.Lyrics(context.Background(), lyricstest.Query())
	if err != nil || len(doc.Lines) != 2 {
		t.Fatalf("%+v %v", doc, err)
	}
	lyricstest.RequireClean(t, doc)
}

func TestStripTimestampsKeepsTheV1Shape(t *testing.T) {
	if got := lyrics.StripTimestamps("  [00:01.00]a\n[1:02.5] b \n\n[00:03]c  "); got != "a\nb\n\nc" {
		t.Fatalf("got %q", got)
	}
}
