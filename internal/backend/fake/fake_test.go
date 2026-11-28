package fake_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/backendtest"
	"github.com/stiffis/lazycider/internal/backend/fake"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

var _ backendtest.Driver = (*fake.Control)(nil)

func harness(o fake.Options) func(t *testing.T) backendtest.Harness {
	return func(t *testing.T) backendtest.Harness {
		b := fake.New(o)
		return backendtest.Harness{Backend: b, Driver: b.Control(), Serialized: o.Serialize}
	}
}

func TestConformance(t *testing.T) {
	backendtest.Run(t, harness(fake.Options{}))
}

func TestConformanceSerialized(t *testing.T) {
	backendtest.Run(t, harness(fake.Options{Serialize: true, Latency: time.Millisecond}))
}

func TestConformancePlayerOnly(t *testing.T) {
	backendtest.Run(t, harness(fake.Options{Without: ^caps.Set(0)}))
}

func TestConformanceWithLatency(t *testing.T) {
	backendtest.Run(t, harness(fake.Options{Latency: 2 * time.Millisecond, PageSize: 3}))
}

func TestKitConstantsMatchTheFake(t *testing.T) {
	if fake.Token != backendtest.Sentinel {
		t.Fatalf("fake token %q differs from the kit sentinel", fake.Token)
	}
	for _, p := range [][2]string{
		{fake.EndpointStatus, backendtest.EndpointStatus},
		{fake.EndpointVolume, backendtest.EndpointVolume},
		{fake.EndpointAutoplay, backendtest.EndpointAutoplay},
		{fake.EndpointQueue, backendtest.EndpointQueue},
		{fake.EndpointControl, backendtest.EndpointControl},
		{fake.EndpointLibrary, backendtest.EndpointLibrary},
		{fake.EndpointCatalog, backendtest.EndpointCatalog},
	} {
		if p[0] != p[1] {
			t.Errorf("endpoint %q differs from the kit's %q", p[0], p[1])
		}
	}
}

func TestEachFacetCanBeRemoved(t *testing.T) {
	full := fake.New(fake.Options{}).Facets().Caps()
	for c := caps.Set(1); c != 0 && c <= caps.Rating; c <<= 1 {
		if !full.Has(c) {
			continue
		}
		b := fake.New(fake.Options{Without: c})
		if b.Facets().Player == nil {
			t.Fatalf("removing %v removed the Player", c)
		}
		if b.Caps().Has(c) {
			t.Errorf("removing %v kept the capability", c)
		}
	}
}

func TestNarrowRemovesCapsButKeepsFacets(t *testing.T) {
	b := fake.New(fake.Options{Narrow: caps.Seek | caps.QueueHistory})
	if b.Facets().Seeker == nil {
		t.Fatal("narrowing removed the facet")
	}
	if b.Caps().Has(caps.Seek) || b.Caps().Has(caps.QueueHistory) || !b.Caps().Has(caps.Queue) {
		t.Fatalf("caps = %v", b.Caps())
	}
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestStatusCallsFollowTheMask(t *testing.T) {
	b := fake.New(fake.Options{})
	c := b.Control()
	p := b.Facets().Player
	if _, err := p.Status(ctx(t), backend.StatusRequest{Want: music.FieldsFast}); err != nil {
		t.Fatal(err)
	}
	if got := c.Calls(); got[fake.EndpointStatus] != 1 || got[fake.EndpointVolume] != 0 || got[fake.EndpointAutoplay] != 0 {
		t.Fatalf("FieldsFast calls = %v", got)
	}
	st, err := p.Status(ctx(t), backend.StatusRequest{Want: music.FieldsAll})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Calls(); got[fake.EndpointStatus] != 2 || got[fake.EndpointVolume] != 1 || got[fake.EndpointAutoplay] != 1 {
		t.Fatalf("FieldsAll calls = %v", got)
	}
	if st.Known != music.FieldsAll {
		t.Fatalf("Known = %b", st.Known)
	}
	if _, err := b.Facets().Volume.AdjustVolume(ctx(t), 5); err != nil {
		t.Fatal(err)
	}
	if got := c.Calls(); got[fake.EndpointVolume] != 2 || got[fake.EndpointControl] != 1 {
		t.Fatalf("AdjustVolume calls = %v, want one read and one write", got)
	}
}

func TestStatusUsesTheInjectedClock(t *testing.T) {
	t0 := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	clk := clock.NewFake(t0)
	b := fake.New(fake.Options{Clock: clk})
	tr := music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "x"}, Title: "x", Duration: time.Minute}
	b.Control().SetPlaying(tr, 10*time.Second, true)
	clk.Advance(5 * time.Second)
	st, err := b.Facets().Player.Status(ctx(t), backend.StatusRequest{Want: music.FieldsFast})
	if err != nil {
		t.Fatal(err)
	}
	if !st.ObservedAt.Equal(t0.Add(5*time.Second)) || st.Position != 15*time.Second {
		t.Fatalf("status at %v pos %v", st.ObservedAt.Sub(t0), st.Position)
	}
	if err := b.Facets().Player.PlayPause(ctx(t)); err != nil {
		t.Fatal(err)
	}
	clk.Advance(time.Hour)
	st, _ = b.Facets().Player.Status(ctx(t), backend.StatusRequest{Want: music.FieldsFast})
	if st.State != music.StatePaused || st.Position != 15*time.Second {
		t.Fatalf("paused status = %v at %v", st.State, st.Position)
	}
}

func TestQueueEditing(t *testing.T) {
	b := fake.New(fake.Options{})
	f := b.Facets()
	pls, err := f.Library.Playlists(ctx(t))
	if err != nil || len(pls) == 0 {
		t.Fatalf("Playlists: %v", err)
	}
	page, err := f.Library.Tracks(ctx(t), pls[0].Ref, "")
	if err != nil || len(page.Tracks) < 4 {
		t.Fatalf("Tracks: %d, %v", len(page.Tracks), err)
	}
	if err := f.Starter.Play(ctx(t), music.PlayRequest{Item: page.Tracks[1].Ref, Container: pls[0].Ref, Index: 1}); err != nil {
		t.Fatal(err)
	}
	q, _ := f.Queue.Queue(ctx(t))
	if q.Current != 1 || q.Items[1].Ref != page.Tracks[1].Ref {
		t.Fatalf("after Play current = %d", q.Current)
	}
	extra := page.Tracks[3].Ref
	if err := f.Enqueuer.PlayNext(ctx(t), []music.ItemRef{extra}); err != nil {
		t.Fatal(err)
	}
	q, _ = f.Queue.Queue(ctx(t))
	if q.Items[2].Ref != extra {
		t.Fatalf("PlayNext put %v at 2", q.Items[2].Ref)
	}
	if err := f.QueueEd.Move(ctx(t), 2, 0); err != nil {
		t.Fatal(err)
	}
	q, _ = f.Queue.Queue(ctx(t))
	if q.Items[0].Ref != extra || q.Current != 2 {
		t.Fatalf("Move: first %v current %d", q.Items[0].Ref, q.Current)
	}
	if err := f.QueueEd.Remove(ctx(t), q.Current); err == nil {
		t.Fatal("removing the current item succeeded")
	}
	if err := f.QueueEd.Remove(ctx(t), 0); err != nil {
		t.Fatal(err)
	}
	q, _ = f.Queue.Queue(ctx(t))
	if q.Current != 1 {
		t.Fatalf("Remove before current left current at %d", q.Current)
	}
	if err := f.Enqueuer.Clear(ctx(t)); err != nil {
		t.Fatal(err)
	}
	q, _ = f.Queue.Queue(ctx(t))
	if len(q.Items) != 1 || q.Current != 0 || len(q.Upcoming()) != 0 {
		t.Fatalf("Clear left %d items, current %d", len(q.Items), q.Current)
	}
}

func TestForeignPageTokenIsRejected(t *testing.T) {
	b := fake.New(fake.Options{})
	pls, _ := b.Facets().Library.Playlists(ctx(t))
	for _, tok := range []music.PageToken{"o:-1", "o:99999", "x:3", "o:abc", "o:0"} {
		_, err := b.Facets().Library.Tracks(ctx(t), pls[0].Ref, tok)
		var be *backend.Error
		if !errors.As(err, &be) || be.Kind != backend.KindProtocol {
			t.Errorf("token %q: %v", tok, err)
		}
	}
}

func TestWatchDeliversChangesAndCloses(t *testing.T) {
	b := fake.New(fake.Options{})
	c, cancel := context.WithCancel(context.Background())
	ch, err := b.Facets().Watch.Watch(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Facets().Volume.SetVolume(ctx(t), 30); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ch:
		if got.Fields&music.FieldVolume == 0 {
			t.Fatalf("change = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no change delivered")
	}
	for range 50 {
		b.Control().Notify(music.Change{Queue: true})
	}
	cancel()
	deadline := time.After(time.Second)
	for open := true; open; {
		select {
		case _, open = <-ch:
		case <-deadline:
			t.Fatal("the watch channel stayed open after cancel")
		}
	}
	ch2, err := b.Facets().Watch.Watch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, open := <-ch2; open {
		t.Fatal("Close left a watch channel open")
	}
	if _, err := b.Facets().Player.Status(ctx(t), backend.StatusRequest{}); !errors.Is(err, backend.ErrDisconnected) {
		t.Fatalf("status after Close: %v", err)
	}
}

func TestHostileLyricsAndArtwork(t *testing.T) {
	b := fake.New(fake.Options{})
	b.Control().SetHostile(true)
	page, _ := b.Facets().Library.Tracks(ctx(t), music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p.1"}, "")
	doc, err := b.Facets().Lyrics.Lyrics(ctx(t), page.Tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 8 {
		t.Fatalf("lines = %d", len(doc.Lines))
	}
	for _, l := range doc.Lines {
		if !text.IsClean(l.Text) || len(l.Text) > text.MaxLyricLine*4 {
			t.Fatalf("lyric line is not clean: %q", l.Text)
		}
	}
	if _, err := b.Facets().Lyrics.Lyrics(ctx(t), music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "nope"}}); err == nil {
		t.Fatal("lyrics for an unknown track")
	}
	rc, err := b.Facets().Artwork.Artwork(ctx(t), page.Tracks[0].Art, 64)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !strings.HasPrefix(string(data), "\x89PNG") {
		t.Fatal("artwork is not a PNG")
	}
	if _, err := b.Facets().Artwork.Artwork(ctx(t), music.ArtworkRef{URL: "http://127.0.0.1/x"}, 64); err == nil {
		t.Fatal("artwork for a foreign ref")
	}
}

func TestSECFS12_InjectedFailuresAreBoundedBackendErrors(t *testing.T) {
	b := fake.New(fake.Options{})
	b.Control().FailNext(fake.EndpointStatus, backend.KindProtocol)
	_, err := b.Facets().Player.Status(ctx(t), backend.StatusRequest{})
	var be *backend.Error
	if !errors.As(err, &be) || be.Kind != backend.KindProtocol || be.Status != 502 {
		t.Fatalf("err = %#v", err)
	}
	if len(be.Reason) > text.MaxReason || !text.IsClean(be.Reason) {
		t.Fatalf("reason = %q", be.Reason)
	}
	b.Control().FailNext(fake.EndpointControl, backend.KindAuth)
	err = b.Facets().Player.Next(ctx(t))
	if !errors.As(err, &be) || be.Reason != "" || !errors.Is(err, backend.ErrUnauthorized) {
		t.Fatalf("auth err = %#v", err)
	}
}

func TestNET06_InjectedFailuresNeverCarryTheToken(t *testing.T) {
	b := fake.New(fake.Options{})
	for _, ep := range []string{fake.EndpointStatus, fake.EndpointQueue, fake.EndpointControl, fake.EndpointLibrary, fake.EndpointCatalog} {
		b.Control().FailNext(ep, backend.KindProtocol)
	}
	f := b.Facets()
	_, e1 := f.Player.Status(ctx(t), backend.StatusRequest{})
	_, e2 := f.Queue.Queue(ctx(t))
	e3 := f.Player.PlayPause(ctx(t))
	_, e4 := f.Library.Playlists(ctx(t))
	_, e5 := f.Catalog.Search(ctx(t), music.SearchQuery{Text: "a"})
	for i, err := range []error{e1, e2, e3, e4, e5} {
		if err == nil {
			t.Fatalf("call %d did not fail", i)
		}
		if strings.Contains(err.Error(), fake.Token) || !strings.Contains(err.Error(), "[redacted]") {
			t.Errorf("call %d: %q", i, err.Error())
		}
	}
}

func TestCancelledContextNeverTakesTheSlot(t *testing.T) {
	b := fake.New(fake.Options{Serialize: true})
	b.Control().Hang(fake.EndpointStatus)
	c, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := b.Facets().Player.Status(c, backend.StatusRequest{})
		done <- err
	}()
	time.Sleep(10 * time.Millisecond)
	waiter, wcancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer wcancel()
	start := time.Now()
	if _, err := b.Facets().Queue.Queue(waiter); err == nil {
		t.Fatal("a call behind a hung slot holder succeeded")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("a cancelled waiter did not give up the slot wait")
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("the hung call returned no error")
	}
	if _, err := b.Facets().Queue.Queue(ctx(t)); err != nil {
		t.Fatalf("the slot was not released: %v", err)
	}
}

func TestTERM09_FakeTextClean(t *testing.T) {
	backendtest.RunSuites(t, harness(fake.Options{}), "TextClean", "TextBounds")
	b := fake.New(fake.Options{})
	ctl := b.Control()
	ctl.SetHostile(true)
	f := b.Facets()
	pls, err := f.Library.Playlists(context.Background())
	if err != nil || len(pls) == 0 {
		t.Fatalf("playlists: %d, %v", len(pls), err)
	}
	page, err := f.Library.Tracks(context.Background(), pls[0].Ref, "")
	if err != nil || len(page.Tracks) == 0 {
		t.Fatalf("tracks: %v", err)
	}
	tr := page.Tracks[0]
	doc, err := f.Lyrics.Lyrics(context.Background(), tr)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Source != "fake" || len(doc.Lines) == 0 {
		t.Fatalf("source %q, %d lines", doc.Source, len(doc.Lines))
	}
	for _, l := range doc.Lines {
		if !text.IsClean(l.Text) || len([]rune(l.Text)) > text.MaxLyricLine {
			t.Errorf("lyric line %q is not clean and capped", l.Text)
		}
	}
}
