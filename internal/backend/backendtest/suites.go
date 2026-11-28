package backendtest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	callTimeout   = 2 * time.Second
	cancelBudget  = 100 * time.Millisecond
	maxPages      = 100
	maxListLen    = 10000
	maxTextBytes  = 4 << 10
	walkPlaylists = 5
	hostileText   = "\x1b]52;c;SGVsbG8=\x07\x1b[2J\u009b31m‮⁦\U0010eeee̅̅̅̅\x1bP+q\x1b\\\x1b_Ga=T\x1b\\\r\n\t"
)

func RunSuites(t *testing.T, open func(t *testing.T) Harness, names ...string) {
	t.Helper()
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	ran := 0
	for _, s := range suites() {
		if !want[s.name] {
			continue
		}
		ran++
		t.Run(s.name, func(t *testing.T) {
			h := open(t)
			t.Cleanup(func() {
				if err := h.Backend.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			})
			s.run(t, h)
		})
	}
	if ran != len(want) {
		t.Fatalf("ran %d of the suites %q", ran, names)
	}
}

func callCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	t.Cleanup(cancel)
	return ctx
}

func sampleTracks(n int, decorate string) []music.Track {
	out := make([]music.Track, n)
	for i := range out {
		out[i] = music.Track{
			Ref:      music.ItemRef{Kind: music.KindSong, Origin: music.OriginCatalog, ID: fmt.Sprintf("kit.%d", i+1)},
			Title:    fmt.Sprintf("Kit song %d%s", i+1, decorate),
			Artist:   "Kit artist" + decorate,
			Album:    "Kit album" + decorate,
			Duration: time.Duration(150+i) * time.Second,
			Playable: true,
		}
	}
	return out
}

func status(t *testing.T, f backend.Facets, want music.FieldMask) (music.Status, error) {
	t.Helper()
	return f.Player.Status(callCtx(t), backend.StatusRequest{Want: want})
}

func suiteCaps(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	if extra := f.Caps().Missing(h.Backend.Caps()); extra != 0 {
		t.Errorf("Backend.Caps() has %v, which no facet provides", extra)
	}
	if strings.TrimSpace(h.Backend.Info().Kind) == "" {
		t.Error("Info().Kind is empty")
	}
}

func suiteStatusKnownBits(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	tr := sampleTracks(1, "")[0]
	h.Driver.SetPlaying(tr, 10*time.Second, true)
	h.Driver.SetVolume(40)
	st, err := status(t, f, music.FieldsAll)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !knows(st, music.FieldTrack|music.FieldPosition|music.FieldState) {
		t.Fatalf("Known = %b, the primary read must set track, position and state", st.Known)
	}
	if !st.HasTrack || st.State != music.StatePlaying || st.ObservedAt.IsZero() {
		t.Fatalf("status = %+v", st)
	}
	if st.Inferred&^st.Known != 0 {
		t.Errorf("Inferred %b has bits that are not Known %b", st.Inferred, st.Known)
	}
	volume := h.Backend.Caps().Has(caps.Volume)
	if volume && (!knows(st, music.FieldVolume) || st.Volume != 40) {
		t.Errorf("volume known=%v value=%d, want 40", knows(st, music.FieldVolume), st.Volume)
	}
	fast, err := status(t, f, music.FieldsFast)
	if err != nil {
		t.Fatalf("Status(FieldsFast): %v", err)
	}
	if fast.Known&music.FieldsSlow != 0 {
		t.Errorf("unwanted slow fields are Known: %b", fast.Known&music.FieldsSlow)
	}
	if volume {
		h.Driver.FailNext(EndpointVolume, backend.KindUnreachable)
		slow, err := status(t, f, music.FieldsAll)
		if err != nil {
			t.Fatalf("a failed slow read failed the whole status: %v", err)
		}
		if knows(slow, music.FieldVolume) {
			t.Error("a failed volume read kept its Known bit")
		}
	}
	h.Driver.FailNext(EndpointStatus, backend.KindUnreachable)
	if _, err := status(t, f, music.FieldsAll); err == nil {
		t.Error("a failed primary read returned no error")
	}
	h.Driver.SetStopped()
	stopped, err := status(t, f, music.FieldsFast)
	if err != nil {
		t.Fatalf("Status while stopped: %v", err)
	}
	if stopped.HasTrack || stopped.State != music.StateStopped {
		t.Errorf("stopped status = %+v", stopped)
	}
}

func knows(st music.Status, m music.FieldMask) bool { return st.Known&m == m }

func suiteNoInventedQueue(t *testing.T, h Harness) {
	q := h.Backend.Facets().Queue
	if q == nil {
		t.Skip("no Queue facet")
	}
	items := sampleTracks(5, "")
	h.Driver.SetStopped()
	h.Driver.SetQueue(items, -1)
	got, err := q.Queue(callCtx(t))
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if got.Current != -1 || got.Upcoming() != nil || got.History() != nil {
		t.Fatalf("unknown current invented a queue: current=%d upcoming=%d", got.Current, len(got.Upcoming()))
	}
	h.Driver.SetQueue(items, 1)
	got, err = q.Queue(callCtx(t))
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if got.Current != 1 || len(got.Upcoming()) != 3 || len(got.History()) != 1 {
		t.Fatalf("current=%d upcoming=%d history=%d", got.Current, len(got.Upcoming()), len(got.History()))
	}
	again, err := q.Queue(callCtx(t))
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if again.Hash == 0 || again.Hash != got.Hash {
		t.Errorf("hash %x then %x for the same queue", got.Hash, again.Hash)
	}
	h.Driver.SetQueue(items, 2)
	moved, err := q.Queue(callCtx(t))
	if err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if moved.Hash == got.Hash {
		t.Error("moving the current item kept the hash")
	}
}

func suiteVolumeAtomicClamp(t *testing.T, h Harness) {
	v := h.Backend.Facets().Volume
	if v == nil {
		t.Skip("no Volume facet")
	}
	h.Driver.SetVolume(95)
	for _, step := range []struct {
		delta, want int
	}{{10, 100}, {-250, 0}, {7, 7}} {
		got, err := v.AdjustVolume(callCtx(t), step.delta)
		if err != nil || got != step.want {
			t.Fatalf("AdjustVolume(%d) = %d, %v; want %d", step.delta, got, err, step.want)
		}
	}
	for _, step := range []struct {
		set, want int
	}{{150, 100}, {-3, 0}, {42, 42}} {
		got, err := v.SetVolume(callCtx(t), step.set)
		if err != nil || got != step.want {
			t.Fatalf("SetVolume(%d) = %d, %v; want %d", step.set, got, err, step.want)
		}
	}
	h.Driver.SetVolume(50)
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			defer cancel()
			if _, err := v.AdjustVolume(ctx, 1); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent AdjustVolume: %v", err)
	}
	if got, err := v.AdjustVolume(callCtx(t), 0); err != nil || got != 60 {
		t.Fatalf("after 10 concurrent +1 from 50, volume = %d, %v; a read-modify-write is not atomic", got, err)
	}
}

func suiteMutationsNotRetried(t *testing.T, h Harness) {
	p := h.Backend.Facets().Player
	for name, call := range map[string]func(context.Context) error{
		"PlayPause": p.PlayPause,
		"Next":      p.Next,
		"Previous":  p.Previous,
	} {
		before := h.Driver.Calls()[EndpointControl]
		h.Driver.FailNext(EndpointControl, backend.KindUnreachable)
		if err := call(callCtx(t)); err == nil {
			t.Errorf("%s: injected failure returned no error", name)
		}
		if n := h.Driver.Calls()[EndpointControl] - before; n != 1 {
			t.Errorf("%s: a failed mutation was sent %d times", name, n)
		}
	}
}

func suiteCancelPromptly(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	calls := map[string]func(context.Context) error{
		EndpointStatus: func(ctx context.Context) error {
			_, err := f.Player.Status(ctx, backend.StatusRequest{Want: music.FieldsFast})
			return err
		},
	}
	if f.Queue != nil {
		calls[EndpointQueue] = func(ctx context.Context) error {
			_, err := f.Queue.Queue(ctx)
			return err
		}
	}
	if f.Library != nil {
		calls[EndpointLibrary] = func(ctx context.Context) error {
			_, err := f.Library.Playlists(ctx)
			return err
		}
	}
	for endpoint, call := range calls {
		dead, cancel := context.WithCancel(context.Background())
		cancel()
		if err := call(dead); err == nil {
			t.Errorf("%s: a cancelled context returned no error", endpoint)
		}
		h.Driver.Hang(endpoint)
		ctx, cancel := context.WithCancel(context.Background())
		var cancelledAt time.Time
		var mu sync.Mutex
		timer := time.AfterFunc(20*time.Millisecond, func() {
			mu.Lock()
			cancelledAt = time.Now()
			mu.Unlock()
			cancel()
		})
		done := make(chan error, 1)
		go func() { done <- call(ctx) }()
		select {
		case err := <-done:
			mu.Lock()
			at := cancelledAt
			mu.Unlock()
			switch {
			case at.IsZero():
				t.Errorf("%s: returned before the cancel (%v), so Hang was not honoured", endpoint, err)
			case err == nil:
				t.Errorf("%s: a hung call returned no error after cancel", endpoint)
			case time.Since(at) > cancelBudget:
				t.Errorf("%s: returned %v after cancel, budget %v", endpoint, time.Since(at), cancelBudget)
			}
		case <-time.After(callTimeout):
			t.Errorf("%s: a hung call ignored cancellation", endpoint)
		}
		timer.Stop()
		cancel()
	}
}

func collectRefs(t *testing.T, h Harness) []music.ItemRef {
	f := h.Backend.Facets()
	var refs []music.ItemRef
	if f.Queue != nil {
		h.Driver.SetQueue(sampleTracks(3, ""), 0)
		if q, err := f.Queue.Queue(callCtx(t)); err == nil {
			for _, it := range q.Items {
				refs = append(refs, it.Ref)
			}
		}
	}
	if f.Library != nil {
		if pls, err := f.Library.Playlists(callCtx(t)); err == nil && len(pls) > 0 {
			refs = append(refs, pls[0].Ref)
			if page, err := f.Library.Tracks(callCtx(t), pls[0].Ref, ""); err == nil && len(page.Tracks) > 0 {
				refs = append(refs, page.Tracks[0].Ref)
				if f.Catalog != nil {
					res, err := f.Catalog.Search(callCtx(t), music.SearchQuery{Text: page.Tracks[0].Title, Limit: 5})
					if err == nil && len(res.Songs) > 0 {
						refs = append(refs, res.Songs[0].Ref)
					}
				}
			}
		}
	}
	return refs
}

func suiteRefRoundTrip(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	if f.Starter == nil {
		t.Skip("no Starter facet")
	}
	refs := collectRefs(t, h)
	if len(refs) == 0 {
		t.Skip("the backend returned no refs to round-trip")
	}
	for _, ref := range refs {
		if !f.Starter.CanPlay(ref) {
			t.Errorf("CanPlay(%+v) is false for a ref the backend returned", ref)
			continue
		}
		if err := f.Starter.Play(callCtx(t), music.PlayRequest{Item: ref}); err != nil {
			t.Errorf("Play(%+v): %v", ref, err)
		}
		if f.Enqueuer != nil && ref.Kind == music.KindSong {
			if err := f.Enqueuer.PlayLater(callCtx(t), []music.ItemRef{ref}); err != nil {
				t.Errorf("PlayLater(%+v): %v", ref, err)
			}
		}
	}
}

func suiteForeignRefRejected(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	if f.Starter == nil {
		t.Skip("no Starter facet")
	}
	for _, foreign := range []music.ItemRef{
		{},
		{Kind: music.KindSong, Origin: music.OriginLocal, ID: "../../foreign\x00ref"},
		{Kind: music.KindUnknown, Origin: music.OriginCatalog, ID: "kit.1"},
	} {
		if f.Starter.CanPlay(foreign) {
			t.Errorf("CanPlay(%+v) accepted a foreign ref", foreign)
		}
		before := h.Driver.Calls()[EndpointControl]
		if err := f.Starter.Play(callCtx(t), music.PlayRequest{Item: foreign}); err == nil {
			t.Errorf("Play(%+v) accepted a foreign ref", foreign)
		}
		if f.Enqueuer != nil {
			if err := f.Enqueuer.PlayLater(callCtx(t), []music.ItemRef{foreign}); err == nil {
				t.Errorf("PlayLater(%+v) accepted a foreign ref", foreign)
			}
		}
		if n := h.Driver.Calls()[EndpointControl] - before; n != 0 {
			t.Errorf("a foreign ref %+v reached the backend %d times", foreign, n)
		}
	}
}

func walkTrackPages(t *testing.T, what string, next func(music.PageToken) (music.TrackPage, error)) {
	seen := map[music.PageToken]bool{}
	var tok music.PageToken
	total := 0
	for pages := 0; ; pages++ {
		if pages == maxPages {
			t.Errorf("%s: more than %d pages", what, maxPages)
			return
		}
		page, err := next(tok)
		if errors.Is(err, backend.ErrUnsupported) {
			return
		}
		if err != nil {
			t.Errorf("%s page %d: %v", what, pages, err)
			return
		}
		total += len(page.Tracks)
		if total > maxListLen {
			t.Errorf("%s: more than %d tracks", what, maxListLen)
			return
		}
		if page.Next == "" {
			return
		}
		if seen[page.Next] || page.Next == tok {
			t.Errorf("%s: page token %q repeats", what, page.Next)
			return
		}
		seen[page.Next] = true
		tok = page.Next
	}
}

func walkItemPages(t *testing.T, what string, next func(music.PageToken) (music.ItemPage, error)) {
	seen := map[music.PageToken]bool{}
	var tok music.PageToken
	for pages := 0; ; pages++ {
		if pages == maxPages {
			t.Errorf("%s: more than %d pages", what, maxPages)
			return
		}
		page, err := next(tok)
		if errors.Is(err, backend.ErrUnsupported) {
			return
		}
		if err != nil {
			t.Errorf("%s page %d: %v", what, pages, err)
			return
		}
		if page.Next == "" {
			return
		}
		if seen[page.Next] || page.Next == tok {
			t.Errorf("%s: page token %q repeats", what, page.Next)
			return
		}
		seen[page.Next] = true
		tok = page.Next
	}
}

func suitePaginationTerminates(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	if f.Library == nil && f.Sections == nil {
		t.Skip("no paged facet")
	}
	if f.Library != nil {
		pls, err := f.Library.Playlists(callCtx(t))
		if err != nil {
			t.Fatalf("Playlists: %v", err)
		}
		for i, pl := range pls {
			if i == walkPlaylists {
				break
			}
			walkTrackPages(t, "Tracks("+pl.Ref.ID+")", func(tok music.PageToken) (music.TrackPage, error) {
				return f.Library.Tracks(callCtx(t), pl.Ref, tok)
			})
		}
	}
	if f.Sections != nil {
		walkTrackPages(t, "Songs", func(tok music.PageToken) (music.TrackPage, error) {
			return f.Sections.Songs(callCtx(t), tok)
		})
		for _, s := range []music.Section{music.SectionRecentlyAdded, music.SectionAlbums, music.SectionArtists} {
			walkItemPages(t, fmt.Sprintf("Section(%d)", s), func(tok music.PageToken) (music.ItemPage, error) {
				return f.Sections.Section(callCtx(t), s, tok)
			})
		}
	}
}

func suiteSerializedTransport(t *testing.T, h Harness) {
	if !h.Serialized {
		t.Skip("the harness does not declare a serialized transport")
	}
	f := h.Backend.Facets()
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			defer cancel()
			switch {
			case i%3 == 1 && f.Queue != nil:
				_, _ = f.Queue.Queue(ctx)
			case i%3 == 2 && f.Library != nil:
				_, _ = f.Library.Playlists(ctx)
			default:
				_, _ = f.Player.Status(ctx, backend.StatusRequest{Want: music.FieldsAll})
			}
		}()
	}
	wg.Wait()
	if n := h.Driver.MaxConcurrent(); n != 1 {
		t.Fatalf("%d requests overlapped on a serialized transport", n)
	}
}

type textSink struct {
	check  func(where, s string)
	lists  func(where string, n int)
	lyrics func(where string, d music.Lyrics)
}

func lyricLines(d music.Lyrics) []string {
	out := strings.Split(d.Text, "\n")
	for _, l := range d.Lines {
		out = append(out, strings.Split(l.Text, "\n")...)
	}
	return out
}

func (k textSink) track(where string, tr music.Track) {
	k.check(where+".Title", tr.Title)
	k.check(where+".Artist", tr.Artist)
	k.check(where+".Album", tr.Album)
	k.check(where+".Genre", tr.Genre)
}

func (k textSink) tracks(where string, ts []music.Track) {
	k.lists(where, len(ts))
	for i, tr := range ts {
		k.track(fmt.Sprintf("%s[%d]", where, i), tr)
	}
}

func (k textSink) item(where string, it music.Item) {
	k.check(where+".Title", it.Title)
	k.check(where+".Subtitle", it.Subtitle)
}

func (k textSink) items(where string, its []music.Item) {
	k.lists(where, len(its))
	for i, it := range its {
		k.item(fmt.Sprintf("%s[%d]", where, i), it)
	}
}

func (k textSink) quality(where string, q music.Quality) {
	k.check(where+".Label", q.Label)
	k.check(where+".Codec", q.Codec)
}

func (k textSink) shelves(where string, ss []music.Shelf) {
	for i, s := range ss {
		w := fmt.Sprintf("%s[%d]", where, i)
		k.check(w+".Title", s.Title)
		k.items(w+".Items", s.Items)
	}
}

func walkText(t *testing.T, h Harness, k textSink) {
	f := h.Backend.Facets()
	if st, err := status(t, f, music.FieldsAll); err == nil {
		k.track("Status.Track", st.Track)
		k.quality("Status.Quality", st.Quality)
		if f.Lyrics != nil && st.HasTrack && k.lyrics != nil {
			d, err := f.Lyrics.Lyrics(callCtx(t), st.Track)
			switch {
			case err == nil:
				k.lyrics("Lyrics", d)
			case !errors.Is(err, music.ErrNoLyrics):
				t.Errorf("Lyrics: %v", err)
			}
		}
	} else {
		t.Errorf("Status: %v", err)
	}
	if f.Queue != nil {
		if q, err := f.Queue.Queue(callCtx(t)); err == nil {
			k.tracks("Queue", q.Items)
		} else {
			t.Errorf("Queue: %v", err)
		}
	}
	var probe string
	if f.Library != nil {
		pls, err := f.Library.Playlists(callCtx(t))
		if err != nil {
			t.Errorf("Playlists: %v", err)
		}
		k.lists("Playlists", len(pls))
		for i, pl := range pls {
			k.check(fmt.Sprintf("Playlists[%d].Name", i), pl.Name)
			k.check(fmt.Sprintf("Playlists[%d].Curator", i), pl.Curator)
			if i >= walkPlaylists {
				continue
			}
			page, err := f.Library.Tracks(callCtx(t), pl.Ref, "")
			if err != nil {
				t.Errorf("Tracks(%s): %v", pl.Ref.ID, err)
				continue
			}
			k.tracks(fmt.Sprintf("Tracks(%d)", i), page.Tracks)
			if probe == "" && len(page.Tracks) > 0 {
				probe = page.Tracks[0].Title
			}
		}
	}
	if f.Catalog != nil {
		if probe == "" {
			probe = "a"
		}
		res, err := f.Catalog.Search(callCtx(t), music.SearchQuery{Text: probe, Limit: 5})
		if err != nil {
			t.Errorf("Search: %v", err)
		}
		k.tracks("Search.Songs", res.Songs)
		k.items("Search.Artists", res.Artists)
		k.items("Search.Albums", res.Albums)
		k.items("Search.Playlists", res.Playlists)
		var refs []music.ItemRef
		for _, group := range [][]music.Item{res.Albums, res.Artists, res.Playlists} {
			if len(group) > 0 {
				refs = append(refs, group[0].Ref)
			}
		}
		for _, ref := range refs {
			d, err := f.Catalog.Detail(callCtx(t), ref)
			if err != nil {
				continue
			}
			k.check("Detail.Title", d.Title)
			k.check("Detail.Subtitle", d.Subtitle)
			k.quality("Detail.Quality", d.Quality)
			k.tracks("Detail.Tracks", d.Tracks)
			k.shelves("Detail.Shelves", d.Shelves)
		}
	}
	if f.Browse != nil {
		for _, p := range f.Browse.Pages() {
			page, err := f.Browse.Browse(callCtx(t), p)
			if err != nil {
				t.Errorf("Browse(%d): %v", p, err)
				continue
			}
			k.shelves(fmt.Sprintf("Browse(%d)", p), page.Shelves)
		}
	}
	if f.History != nil {
		items, err := f.History.RecentlyPlayed(callCtx(t), 20)
		if err != nil {
			t.Errorf("RecentlyPlayed: %v", err)
		}
		k.items("RecentlyPlayed", items)
	}
}

func seedHostile(h Harness, decorate string) {
	items := sampleTracks(4, decorate)
	h.Driver.SetQueue(items, 1)
	h.Driver.SetPlaying(items[1], 5*time.Second, true)
}

func suiteTextBounds(t *testing.T, h Harness) {
	seedHostile(h, "")
	walkText(t, h, textSink{
		check: func(where, s string) {
			if len(s) > maxTextBytes {
				t.Errorf("%s is %d bytes, cap %d", where, len(s), maxTextBytes)
			}
			if !utf8.ValidString(s) {
				t.Errorf("%s is not valid UTF-8", where)
			}
		},
		lists: func(where string, n int) {
			if n > maxListLen {
				t.Errorf("%s has %d entries, cap %d", where, n, maxListLen)
			}
		},
		lyrics: func(where string, d music.Lyrics) {
			if len(d.Text) > 4*text.MaxLyricsDoc || !utf8.ValidString(d.Text) {
				t.Errorf("%s text is %d bytes or not UTF-8", where, len(d.Text))
			}
			if len(d.Lines) > maxListLen {
				t.Errorf("%s has %d lines, cap %d", where, len(d.Lines), maxListLen)
			}
		},
	})
}

func suiteTextClean(t *testing.T, h Harness) {
	h.Driver.SetHostile(true)
	seedHostile(h, hostileText+strings.Repeat("長", 2*text.MaxName))
	checked := 0
	walkText(t, h, textSink{
		check: func(where, s string) {
			checked++
			if !text.IsClean(s) {
				t.Errorf("%s is not clean: %q", where, s)
			}
			if n := utf8.RuneCountInString(s); n > text.MaxName {
				t.Errorf("%s is %d runes, cap %d", where, n, text.MaxName)
			}
		},
		lists: func(string, int) {},
		lyrics: func(where string, d music.Lyrics) {
			checked++
			if !text.IsClean(d.Source) || utf8.RuneCountInString(d.Source) > text.MaxLabel {
				t.Errorf("%s.Source is not a clean label: %q", where, d.Source)
			}
			if n := utf8.RuneCountInString(d.Text); n > text.MaxLyricsDoc {
				t.Errorf("%s.Text is %d runes, cap %d", where, n, text.MaxLyricsDoc)
			}
			for i, l := range lyricLines(d) {
				if !text.IsClean(l) {
					t.Errorf("%s line %d is not clean: %q", where, i, l)
				}
				if n := utf8.RuneCountInString(l); n > text.MaxLyricLine {
					t.Errorf("%s line %d is %d runes, cap %d", where, i, n, text.MaxLyricLine)
				}
			}
		},
	})
	if checked == 0 {
		t.Fatal("no string was checked")
	}
}

func suiteErrorsTyped(t *testing.T, h Harness) {
	f := h.Backend.Facets()
	calls := map[string]func(context.Context) error{
		EndpointStatus: func(ctx context.Context) error {
			_, err := f.Player.Status(ctx, backend.StatusRequest{Want: music.FieldsFast})
			return err
		},
		EndpointControl: f.Player.PlayPause,
	}
	if f.Queue != nil {
		calls[EndpointQueue] = func(ctx context.Context) error {
			_, err := f.Queue.Queue(ctx)
			return err
		}
	}
	if f.Library != nil {
		calls[EndpointLibrary] = func(ctx context.Context) error {
			_, err := f.Library.Playlists(ctx)
			return err
		}
	}
	if f.Catalog != nil {
		calls[EndpointCatalog] = func(ctx context.Context) error {
			_, err := f.Catalog.Search(ctx, music.SearchQuery{Text: "a", Limit: 5})
			return err
		}
	}
	kinds := []backend.ErrKind{backend.KindAuth, backend.KindUnreachable, backend.KindTimeout, backend.KindProtocol, backend.KindNotFound, backend.KindRateLimited, backend.KindBusy}
	for endpoint, call := range calls {
		for _, kind := range kinds {
			h.Driver.FailNext(endpoint, kind)
			err := call(callCtx(t))
			if err == nil {
				t.Errorf("%s/%d: injected failure returned no error", endpoint, kind)
				continue
			}
			var be *backend.Error
			if !errors.As(err, &be) {
				t.Errorf("%s/%d: %T is not a *backend.Error", endpoint, kind, err)
				continue
			}
			if be.Kind != kind {
				t.Errorf("%s: injected kind %d, got %d", endpoint, kind, be.Kind)
			}
			msg := err.Error() + fmt.Sprintf(" %v %+v", err, err)
			if strings.Contains(msg, Sentinel) {
				t.Errorf("%s/%d: the error carries the sentinel secret: %q", endpoint, kind, msg)
			}
			if !text.IsClean(be.Reason) || len(be.Reason) > text.MaxReason {
				t.Errorf("%s/%d: reason is not bounded and clean: %q", endpoint, kind, be.Reason)
			}
			if kind == backend.KindAuth && (!errors.Is(err, backend.ErrUnauthorized) || be.Reason != "") {
				t.Errorf("%s: an auth failure is not ErrUnauthorized with an empty reason: %q", endpoint, be.Reason)
			}
		}
	}
}
