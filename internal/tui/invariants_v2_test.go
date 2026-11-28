package tui_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/comptest"
	"github.com/stiffis/lazycider/internal/tui/comp/lyrics"
	"github.com/stiffis/lazycider/internal/tui/comp/search"
	"github.com/stiffis/lazycider/internal/tui/comp/sidebar"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist"
	"github.com/stiffis/lazycider/internal/tui/comp/upnext"
	"github.com/stiffis/lazycider/internal/tui/pages"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

func registryPage(tb testing.TB, env *comp.Env, r intent.Route) comp.Component {
	tb.Helper()
	for _, sp := range pages.Registry() {
		if sp.ID == r.Page {
			return sp.New(pages.Deps{Env: env, Clock: env.Clock}, r)
		}
	}
	tb.Fatalf("page %d is not in the registry", r.Page)
	return nil
}

func invoke(env *comp.Env, c comp.Component, a keymap.Action, n int) comp.Outcome {
	return c.(comp.Actor).Act(env, keymap.Invocation{Action: a, Count: n})
}

func feed(env *comp.Env, c comp.Component, box comp.Box, evs ...event.Event) {
	if r, ok := c.(comp.Resizer); ok {
		r.Resize(env, box)
	}
	for _, ev := range evs {
		c.(comp.Subscriber).Handle(env, ev)
	}
}

func v2Tracks(n int) []music.Track {
	out := make([]music.Track, n)
	for i := range out {
		out[i] = music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "t" + strconv.Itoa(i)}, Title: "Track " + strconv.Itoa(i), Artist: "Artist", Duration: 200 * time.Second, Playable: true}
	}
	return out
}

var (
	v2Playlist = music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p.0001"}
	v2Album    = music.ItemRef{Kind: music.KindAlbum, Origin: music.OriginCatalog, ID: "1700001"}
	v2Artist   = music.ItemRef{Kind: music.KindArtist, Origin: music.OriginCatalog, ID: "300001"}
)

func containerPage(tb testing.TB, env *comp.Env, r intent.Route, box comp.Box) *tracklist.Model {
	tb.Helper()
	c := registryPage(tb, env, r)
	var ev event.Event
	switch r.Page {
	case intent.PagePlaylist:
		ev = event.ContainerLoaded{Ref: r.Ref, Title: "Favoritos ★", Page: music.TrackPage{Tracks: v2Tracks(12), Total: 12}}
	case intent.PageSongs:
		ev = event.SongsLoaded{Page: music.TrackPage{Tracks: v2Tracks(12)}}
	default:
		ev = event.DetailLoaded{Ref: r.Ref, Detail: music.Detail{Title: "教育", Subtitle: "東京事変", Tracks: v2Tracks(12)}}
	}
	feed(env, c, box, ev)
	return c.(*tracklist.Model)
}

type queueGrowth struct {
	fake  *fakeCider
	added atomic.Bool
}

func (q *queueGrowth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/v1/playback/queue" || !q.added.Load() {
		q.fake.ServeHTTP(w, r)
		return
	}
	rec := httptest.NewRecorder()
	q.fake.ServeHTTP(rec, r)
	var rows []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) < 4 {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "bad queue"})
		return
	}
	extra := q.fake.song("i.EXTRA", "song", "Inserted next", "Someone", "Somewhere", 200000, false)
	extra["_state"] = map[string]any{"current": 0}
	rows = append(rows[:4], append([]map[string]any{extra}, rows[4:]...)...)
	writeJSON(w, http.StatusOK, rows)
}

func selectedLine(view, title string) bool {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(ansi.Strip(l), title) {
			return strings.Contains(l, "\x1b[7m")
		}
	}
	return false
}

func TestInvariantV2_S15_UpNextCursorFollowsTheItemWhenTheQueueGrows(t *testing.T) {
	isolateEnvironment(t)
	fake := newFakeCider("https://" + inProcessHost)
	growth := &queueGrowth{fake: fake}
	rt := &routedTransport{inProcess: map[string]http.Handler{inProcessHost: growth}, real: &http.Transport{Proxy: nil}}
	installTransport(t, rt)
	be := &backend{fake: fake, transport: rt, client: cider.New(fake.base, fakeToken), host: inProcessHost}
	synctest.Test(t, func(t *testing.T) {
		s := newVariantSession(t, be, v2)
		s.inline = true
		s.boot(120, 40)
		s.do("focus-right")
		s.do("down")
		s.do("down")
		if !selectedLine(s.view(), "La flor de la canela") {
			t.Fatalf("j j in Up Next did not select the third item:\n%s", ansi.Strip(s.view()))
		}
		growth.added.Store(true)
		before := fake.snapshot()["GET /api/v1/playback/queue"]
		results := make(chan tea.Msg)
		pending := 0
		deadline := time.Now().Add(30 * time.Second)
		for fake.snapshot()["GET /api/v1/playback/queue"] == before && time.Now().Before(deadline) {
			for _, c := range s.takeTimers() {
				pending++
				go func(c tea.Cmd) { results <- c() }(c)
			}
			if pending == 0 {
				break
			}
			msg := <-results
			pending--
			s.send(msg)
		}
		s.timers = nil
		for ; pending > 0; pending-- {
			<-results
		}
		view := s.view()
		if !strings.Contains(ansi.Strip(view), "Inserted next") {
			t.Fatalf("the queue poll never delivered the grown queue:\n%s", ansi.Strip(view))
		}
		if !selectedLine(view, "La flor de la canela") || selectedLine(view, "Inserted next") {
			t.Fatalf("the cursor did not stay on its item after an insert above it:\n%s", ansi.Strip(view))
		}
	})
}

func TestInvariantV2_R5_UpNextRowsPerItemUseOneConstantForMathsAndDrawing(t *testing.T) {
	be := startInProcessCider(t)
	s := newVariantSession(t, be, v2)
	s.boot(120, 40)
	lines := strings.Split(ansi.Strip(s.view()), "\n")
	for i, l := range lines {
		if strings.Contains(l, "Ride on Time") {
			if i+1 >= len(lines) || !strings.Contains(lines[i+1], "Tomoko Aran") {
				t.Fatalf("at 120x40 an Up Next item takes two rows:\n%s", strings.Join(lines, "\n"))
			}
			break
		}
	}
	env := comptest.Env()
	for _, c := range []struct{ w, h int }{{26, 13}, {25, 13}, {26, 12}} {
		m := upnext.New(env)
		box := comp.Box{W: c.w, H: c.h}
		items := v2Tracks(40)
		feed(env, m, box, event.QueueChanged{Queue: music.Queue{Items: items, Current: 0}.ResolveCurrent(""), Rev: 1})
		drawn := strings.Count(ansi.Strip(strings.Join(m.View(env, box), "\n")), "Track ")
		if want := (c.h - 1) / upnext.RowsPerItem(c.w, c.h); drawn != want {
			t.Errorf("%dx%d: %d items drawn, want %d", c.w, c.h, drawn, want)
		}
	}
}

func TestInvariantV2_K7_KFromRowZeroSelectsPlayAndLPlaysTheContainer(t *testing.T) {
	env := comptest.Env()
	m := containerPage(t, env, intent.Route{Page: intent.PagePlaylist, Ref: v2Playlist}, comp.Box{W: 90, H: 30, Focused: true})
	invoke(env, m, keymap.ActDown, 1)
	invoke(env, m, keymap.ActUp, 1)
	if _, hero := m.Cursor(); !hero || m.Context() != keymap.CtxHero {
		t.Fatal("k at row 0 must select PLAY")
	}
	p, ok := invoke(env, m, keymap.ActRight, 0).Intent.(intent.Play)
	if !ok || p.Req.Container != v2Playlist {
		t.Fatalf("l on PLAY must play the container, got %#v", p)
	}
}

func TestInvariantV2_K8_GGSelectsTheHeroAndGClearsIt(t *testing.T) {
	env := comptest.Env()
	m := containerPage(t, env, intent.Route{Page: intent.PageAlbum, Ref: v2Album}, comp.Box{W: 90, H: 30, Focused: true})
	invoke(env, m, keymap.ActLast, 0)
	if c, hero := m.Cursor(); hero || c != 11 {
		t.Fatalf("G gave row %d hero %v", c, hero)
	}
	invoke(env, m, keymap.ActFirst, 0)
	if _, hero := m.Cursor(); !hero {
		t.Fatal("gg must select PLAY when the hero is visible")
	}
}

func TestInvariantV2_K9_HeroOnlyOnContainerPagesAndAResizeMovesTheCursor(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 90, H: 30, Focused: true}
	for _, r := range []intent.Route{{Page: intent.PagePlaylist, Ref: v2Playlist}, {Page: intent.PageAlbum, Ref: v2Album}, {Page: intent.PageArtist, Ref: v2Artist}} {
		m := containerPage(t, env, r, box)
		if _, hero := m.Cursor(); !hero {
			t.Errorf("page %d opened without PLAY selected", r.Page)
		}
		m.Resize(env, comp.Box{W: 90, H: 10, Focused: true})
		if c, hero := m.Cursor(); hero || c != 0 {
			t.Errorf("page %d: a resize that hides the hero left the cursor at %d hero %v", r.Page, c, hero)
		}
	}
	songs := containerPage(t, env, intent.Route{Page: intent.PageSongs}, box)
	if _, hero := songs.Cursor(); hero || strings.Contains(ansi.Strip(strings.Join(songs.View(env, box), "\n")), "▶ Play") {
		t.Error("the Songs page must never show a hero")
	}
	sr := registryPage(t, env, intent.Route{Page: intent.PageSearch, Query: "tokyo"})
	feed(env, sr, box, searchLoaded())
	if strings.Contains(ansi.Strip(strings.Join(sr.View(env, box), "\n")), "▶ Play") {
		t.Error("the search page must never show a hero")
	}
}

func searchLoaded() event.SearchLoaded {
	return event.SearchLoaded{Query: "tokyo", Results: music.SearchResults{
		Songs:   v2Tracks(3),
		Artists: []music.Item{{Ref: v2Artist, Title: "東京事変", Subtitle: "Artist"}},
		Albums:  []music.Item{{Ref: v2Album, Title: "教育", Subtitle: "東京事変"}},
	}}
}

func TestInvariantV2_K12_SearchFoldsKeepTheCursorOnTheHeader(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 90, H: 30, Focused: true}
	c := registryPage(t, env, intent.Route{Page: intent.PageSearch, Query: "tokyo"})
	feed(env, c, box, event.SearchStarted{Query: "tokyo"}, searchLoaded())
	m := c.(*search.Model)
	invoke(env, m, keymap.ActSectionNext, 1)
	at := m.Cursor()
	invoke(env, m, keymap.ActOpen, 0)
	if !m.Folded(search.SecArtists) || m.Cursor() != at {
		t.Fatalf("<CR> on the Artists header: folded=%v cursor=%d, want folded at %d", m.Folded(search.SecArtists), m.Cursor(), at)
	}
	invoke(env, m, keymap.ActFoldToggle, 0)
	if m.Folded(search.SecArtists) || m.Cursor() != at {
		t.Fatal("za must reopen the section in place")
	}
}

func TestInvariantV2_K15_CancelledPromptRestoresFocusAndKeepsTheSearch(t *testing.T) {
	be := startInProcessCider(t)
	s := newVariantSession(t, be, v2)
	s.boot(120, 40)
	s.do("catalog-search")
	s.do("type:tokyo")
	s.do("submit")
	searching := s.view()
	if !strings.Contains(ansi.Strip(searching), "tokyo") {
		t.Fatalf("g/ tokyo did not open the search page:\n%s", ansi.Strip(searching))
	}
	s.do("catalog-search")
	s.do("type:other")
	s.press(tea.KeyMsg{Type: tea.KeyEsc})
	if got := s.view(); got != searching {
		t.Fatalf("Esc in the prompt must restore the frame and keep the search context:\n%s", ansi.Strip(got))
	}
	if strings.Contains(ansi.Strip(s.view()), "other") {
		t.Fatal("the cancelled prompt text leaked into the frame")
	}
}

func TestInvariantV2_K23_FirstRunOpensHomeAndPlacesTheSidebarOnTheFirstPlaylist(t *testing.T) {
	be := startInProcessCider(t)
	s := newVariantSession(t, be, v2)
	s.boot(120, 40)
	plain := ansi.Strip(s.view())
	if !strings.Contains(plain, "Pinned Items") || !strings.Contains(plain, "▎  Home") {
		t.Fatalf("without a saved context the first page must be Home, marked in the sidebar:\n%s", plain)
	}
	env := comptest.Env()
	m := sidebar.New(env)
	box := comp.Box{W: 26, H: 30}
	lists := []music.Playlist{{Ref: v2Playlist, Name: "Favoritos ★"}, {Ref: music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: "p.0002"}, Name: "深夜の散歩"}}
	feed(env, m, box, event.PlaylistsLoaded{Playlists: lists})
	if row := markedRow(m.View(env, box)); !strings.Contains(row, "Favoritos") {
		t.Fatalf("the first load must put the sidebar cursor on the first playlist, got %q", row)
	}
	invoke(env, m, keymap.ActFirst, 0)
	placed := markedRow(m.View(env, box))
	feed(env, m, box, event.PlaylistsLoaded{Playlists: lists})
	if got := markedRow(m.View(env, box)); got != placed || strings.Contains(got, "Favoritos") {
		t.Fatalf("a later load moved a cursor the user had placed: %q, was %q", got, placed)
	}
}

func markedRow(lines []string) string {
	for _, l := range lines {
		if p := ansi.Strip(l); strings.HasPrefix(p, "▌") {
			return p
		}
	}
	return ""
}

func TestInvariantV2_K24_ContainersOpenOnPlayAndSearchKeepsItsQuery(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 90, H: 30, Focused: true}
	for _, r := range []intent.Route{{Page: intent.PagePlaylist, Ref: v2Playlist}, {Page: intent.PageAlbum, Ref: v2Album}, {Page: intent.PageArtist, Ref: v2Artist}} {
		m := containerPage(t, env, r, box)
		if c, hero := m.Cursor(); !hero || c != 0 {
			t.Errorf("page %d opened at row %d hero %v, want the PLAY hero", r.Page, c, hero)
		}
		if m.Route() != r {
			t.Errorf("page %d reports route %+v", r.Page, m.Route())
		}
	}
	sr := registryPage(t, env, intent.Route{Page: intent.PageSearch, Query: "tokyo"})
	feed(env, sr, box, event.SearchStarted{Query: "tokyo"})
	if got := sr.(*search.Model).Route(); got.Page != intent.PageSearch || got.Query != "tokyo" {
		t.Fatalf("the search page route is %+v, want its query kept for history", got)
	}
}

func TestInvariantV2_R7_HeroSizeFollowsTheContentBodyHeight(t *testing.T) {
	env := comptest.Env()
	for _, c := range []struct {
		h    int
		play bool
	}{{40, true}, {24, true}, {12, true}, {11, false}} {
		box := comp.Box{W: 90, H: c.h, Focused: true}
		m := containerPage(t, env, intent.Route{Page: intent.PagePlaylist, Ref: v2Playlist}, box)
		got := strings.Contains(ansi.Strip(strings.Join(m.View(env, box), "\n")), "▶ Play")
		if got != c.play {
			t.Errorf("body %d: PLAY shown %v, want %v", c.h, got, c.play)
		}
		size, rows, _ := tracklist.HeroFor(true, c.h)
		if (size > 0) != c.play || (rows > 0) != c.play {
			t.Errorf("body %d: HeroFor = %d %d disagrees with the drawing", c.h, size, rows)
		}
	}
}

func TestInvariantV2_R8_KaraokeKeepsTheActiveCueAtAThirdOfTheBody(t *testing.T) {
	env := comptest.Env()
	box := comp.Box{W: 40, H: 22}
	tr := v2Tracks(1)[0]
	tr.Duration = 4 * time.Minute
	doc := music.Lyrics{Source: "Cider"}
	for i := 0; i < 30; i++ {
		txt := "Cue " + strconv.Itoa(i)
		if i == 2 {
			txt = ""
		}
		doc.Lines = append(doc.Lines, music.LyricLine{StartMS: int64(i) * 4000, Text: txt})
	}
	m := lyrics.New(env)
	feed(env, m, box,
		event.PlaybackChanged{Changed: music.FieldTrack | music.FieldPosition | music.FieldState, Status: music.Status{HasTrack: true, Track: tr, State: music.StatePlaying, Position: 41 * time.Second, ObservedAt: env.Clock.Now(), Duration: tr.Duration}},
		event.LyricsReady{Track: tr.Ref, Doc: doc, Tried: []string{"Cider"}})
	lines := m.View(env, box)
	at := 1 + (box.H-1)/3
	if got := strings.TrimRight(ansi.Strip(lines[at]), " "); !strings.HasPrefix(got, " › Cue 10") {
		t.Fatalf("row %d = %q, want the active cue 10 with the marker", at, got)
	}
	if !strings.Contains(ansi.Strip(strings.Join(lines, "\n")), "Cue 9") {
		t.Fatal("the previous cues must stay above the active one")
	}
}

func TestSidebarPagesMatchTheRegistry(t *testing.T) {
	var want []sidebar.Page
	for _, sp := range pages.Registry() {
		if sp.Sec == pages.SecAppleMusic || sp.Sec == pages.SecLibrary {
			want = append(want, sidebar.Page{ID: sp.ID, Sec: sidebar.Section(sp.Sec), Title: sp.Title, Needs: sp.Needs})
		}
	}
	got := sidebar.Pages()
	if len(got) != len(want) {
		t.Fatalf("sidebar lists %d pages, the registry %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sidebar page %d = %+v, registry says %+v", i, got[i], want[i])
		}
	}
	for s := pages.SecAppleMusic; s < pages.SecNone; s++ {
		if sidebar.SectionName(sidebar.Section(s)) == "" {
			t.Errorf("section %d has no sidebar name", s)
		}
	}
}
