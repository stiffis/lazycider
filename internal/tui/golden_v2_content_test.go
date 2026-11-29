package tui_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

type contentFixture struct {
	noLyrics   bool
	emptyQueue bool
	emoji      bool
}

type contentScenario struct {
	scenario
	fixture contentFixture
}

var emojiTitles = [][2]string{
	{"Plastic Love", "Plastic Love ❤️"},
	{"Ride on Time", "🇵🇪 Ride on Time"},
	{"Mr. Blue Sky", "👨‍👩‍👧‍👦 Mr. Blue Sky"},
	{"September", "Sept‮ember⁦ ok"},
	{"Bésame mucho", "Bésame​ mucho\u0007"},
	{"Favoritos ★", "Favoritos ❤️ 🇵🇪"},
}

var contentScenarios = []contentScenario{
	{scenario: scenario{"content_home", []step{
		{label: "home shelves", frame: true},
		{label: "j k", actions: []string{"down", "up"}, frame: true},
	}}},
	{scenario: scenario{"content_artist_detail", []step{
		{actions: []string{"catalog-search", "type:tokyo", "submit"}},
		{label: "search results", frame: true},
		{label: "artist 東京事変 opened", actions: []string{"down", "down", "down", "down", "down", "open"}, frame: true},
	}}},
	{scenario: scenario{"content_lyrics_none", []step{
		{label: "no lyrics found", actions: []string{"lyrics"}, frame: true},
		{label: "lyrics focused", actions: []string{"focus-right", "focus-right"}, frame: true},
	}}, fixture: contentFixture{noLyrics: true}},
	{scenario: scenario{"content_upnext_history", []step{
		{label: "history tab", actions: []string{"focus-right", "tab-next"}, frame: true},
	}}},
	{scenario: scenario{"content_upnext_empty", []step{
		{label: "empty queue", frame: true},
		{label: "queue focused", actions: []string{"focus-right"}, frame: true},
	}}, fixture: contentFixture{emptyQueue: true}},
	{scenario: scenario{"content_drawer", []step{
		{label: "sidebar drawer", actions: []string{"pane-left"}, frame: true},
	}}},
	{scenario: scenario{"content_emoji_titles", []step{
		{label: "sidebar and home", frame: true},
		{label: "playlist with emoji titles", actions: []string{"open"}, frame: true},
		{label: "lyrics", actions: []string{"lyrics"}, frame: true},
	}}, fixture: contentFixture{emoji: true}},
}

var allowedBlockedHosts = map[string]bool{"lrclib.net": true, "api.lyrics.ovh": true}

type fixtureHandler struct {
	fake *fakeCider
	fx   contentFixture
}

func (h fixtureHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case h.fx.noLyrics && strings.HasPrefix(r.URL.Path, "/api/v1/lyrics/"):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "lyrics not found"})
		return
	case h.fx.emptyQueue && r.URL.Path == "/api/v1/playback/queue":
		writeJSON(w, http.StatusOK, []map[string]any{})
		return
	case !h.fx.emoji:
		h.fake.ServeHTTP(w, r)
		return
	}
	rec := httptest.NewRecorder()
	h.fake.ServeHTTP(rec, r)
	body := rec.Body.Bytes()
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		for _, p := range emojiTitles {
			body = bytes.ReplaceAll(body, []byte(`"`+p[0]+`"`), []byte(`"`+p[1]+`"`))
		}
	}
	for k, v := range rec.Header() {
		if k != "Content-Length" {
			w.Header()[k] = v
		}
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(body)
}

func startContentCider(tb testing.TB, fx contentFixture) *backend {
	tb.Helper()
	isolateEnvironment(tb)
	fake := newFakeCider("https://" + inProcessHost)
	rt := &routedTransport{inProcess: map[string]http.Handler{inProcessHost: fixtureHandler{fake: fake, fx: fx}}, real: &http.Transport{Proxy: nil}}
	installTransport(tb, rt)
	be := &backend{fake: fake, transport: rt, client: cider.New(fake.base, fakeToken), host: inProcessHost}
	home := realHomeMarks()
	tb.Cleanup(func() {
		if changed := changedHomeMarks(home); len(changed) > 0 {
			tb.Errorf("test changed files under the real HOME: %v", changed)
		}
		for _, host := range rt.blockedHosts() {
			if !allowedBlockedHosts[strings.Split(host, ":")[0]] {
				tb.Errorf("tried to reach an external host: %s", host)
			}
		}
		if miss := fake.unknownRequests(); len(miss) > 0 {
			tb.Errorf("fake Cider received requests it does not emulate: %v", miss)
		}
	})
	return be
}

func playContent(tb testing.TB, cs contentScenario, w, h int, frame func(label, view string)) (*backend, *session) {
	tb.Helper()
	be := startContentCider(tb, cs.fixture)
	s := newVariantSession(tb, be, v2)
	s.boot(w, h)
	for _, st := range cs.steps {
		for _, a := range st.actions {
			s.do(a)
		}
		if st.frame && frame != nil {
			frame(st.label, s.view())
		}
	}
	if s.quit {
		tb.Fatalf("scenario %s quit the program", cs.name)
	}
	return be, s
}

func TestGoldenV2Content(t *testing.T) {
	for _, cs := range contentScenarios {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			name := goldenName(cs.name, w, h)
			t.Run(name, func(t *testing.T) {
				var out strings.Builder
				n := 0
				playContent(t, cs, w, h, func(label, view string) {
					n++
					if err := frameExact(view, w, h); err != nil {
						t.Errorf("frame %q: %v", label, err)
					}
					for _, err := range contentFrameProblems(cs, view) {
						t.Errorf("frame %q: %v", label, err)
					}
					fmt.Fprintf(&out, "=== frame %d: %s ===\n%s\n", n, label, view)
				})
				compareGolden(t, v2, name, out.String())
			})
		}
	}
}

func TestGoldenV2ContentFilesMatchScenarios(t *testing.T) {
	expected := map[string]bool{}
	for _, cs := range contentScenarios {
		for _, size := range goldenSizes {
			base := goldenName(cs.name, size[0], size[1])
			expected[base+".golden"], expected[base+".txt"] = true, true
		}
	}
	entries, err := os.ReadDir(v2.goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "content_") {
			paths = append(paths, e.Name())
		}
	}
	for _, p := range paths {
		if !expected[p] {
			t.Errorf("content golden %s has no scenario; delete it by hand", p)
		}
	}
	for p := range expected {
		found := false
		for _, q := range paths {
			found = found || q == p
		}
		if !found && !*update {
			t.Errorf("missing content golden %s", p)
		}
	}
}

var forbiddenInFrames = []string{"Durati…", "focus ", "Center Content", "Detail · Detail", "", sentinelToken}

var durationRE = regexp.MustCompile(`\d+:\d\d`)

func contentFrameProblems(cs contentScenario, view string) []error {
	var errs []error
	plain := ansi.Strip(view)
	for _, f := range forbiddenInFrames {
		if strings.Contains(plain, f) {
			errs = append(errs, fmt.Errorf("frame contains %q", f))
		}
	}
	for _, r := range plain {
		if isSpoofRune(r) {
			errs = append(errs, fmt.Errorf("frame contains the control or bidi rune %U", r))
			break
		}
	}
	errs = append(errs, hintProblems(plain)...)
	if cs.fixture.emoji {
		errs = append(errs, timeColumnProblems(plain)...)
	}
	return errs
}

func isSpoofRune(r rune) bool {
	switch {
	case r == '\n':
		return false
	case r < 0x20, r >= 0x7f && r < 0xa0:
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0x200e, r == 0x200f, r == 0x061c:
		return true
	}
	return false
}

func timeColumnProblems(plain string) []error {
	cols := map[int]int{}
	for _, line := range strings.Split(plain, "\n") {
		parts := strings.Split(line, "│")
		if len(parts) < 3 {
			continue
		}
		page := parts[1]
		locs := durationRE.FindAllStringIndex(page, -1)
		if len(locs) == 0 || strings.TrimSpace(page[locs[len(locs)-1][1]:]) != "" {
			continue
		}
		end := locs[len(locs)-1][1]
		cols[ansi.StringWidth(page[:end])]++
	}
	if len(cols) > 1 {
		return []error{fmt.Errorf("the Time column is not aligned: end columns %v", cols)}
	}
	return nil
}

func hintProblems(plain string) []error {
	bound := map[string]bool{}
	table := keymap.DefaultVim()
	for c := keymap.Context(0); c < keymap.ContextCount; c++ {
		for _, b := range keymap.Bindings(table, c, ^caps.Set(0)) {
			bound[keymap.SeqString(b.Seq)] = true
		}
	}
	text := i18n.Load("en")
	var errs []error
	for _, k := range []i18n.Key{i18n.ContentHintPlayNext, i18n.ContentHintPlayLater, i18n.ContentHintRetry, i18n.ContentHintSearchList, i18n.ContentHintSearchCatalog, i18n.ContentHintSettings, i18n.ContentHintHistory} {
		label := text.T(k)
		re := regexp.MustCompile(`(\S+) ` + regexp.QuoteMeta(label) + `\b`)
		for _, m := range re.FindAllStringSubmatch(plain, -1) {
			if key := strings.TrimLeft(m[1], "·›‹(▐"); key != "" && !bound[key] {
				errs = append(errs, fmt.Errorf("hint %q names a key that no binding has", m[0]))
			}
		}
	}
	return errs
}
