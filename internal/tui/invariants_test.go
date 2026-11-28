package tui_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stiffis/lazycider/internal/backend/cider"
)

type interceptor struct {
	fake    *fakeCider
	mu      sync.Mutex
	plays   []string
	failRun string
	rewrite func(path string, body []byte) []byte
}

func (in *interceptor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	if r.Method == http.MethodPost && r.URL.Path == "/api/v1/playback/play-item" {
		in.mu.Lock()
		in.plays = append(in.plays, string(body))
		in.mu.Unlock()
	}
	if in.failRun != "" && r.URL.Path == "/api/v1/amapi/run-v3" && bytes.Contains(body, []byte(in.failRun)) {
		in.fake.count("run-v3 (failed)")
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	rec := httptest.NewRecorder()
	in.fake.ServeHTTP(rec, r)
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	out := rec.Body.Bytes()
	if in.rewrite != nil {
		out = in.rewrite(r.URL.Path, out)
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(out)
}

func (in *interceptor) lastPlay(t *testing.T) map[string]string {
	t.Helper()
	in.mu.Lock()
	defer in.mu.Unlock()
	if len(in.plays) == 0 {
		t.Fatal("nothing was played")
	}
	var p map[string]string
	if err := json.Unmarshal([]byte(in.plays[len(in.plays)-1]), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func startIntercepted(tb testing.TB, setup func(*interceptor)) (*backend, *interceptor) {
	tb.Helper()
	isolateEnvironment(tb)
	fake := newFakeCider("https://" + inProcessHost)
	in := &interceptor{fake: fake}
	if setup != nil {
		setup(in)
	}
	rt := &routedTransport{inProcess: map[string]http.Handler{inProcessHost: in}, real: &http.Transport{Proxy: nil}}
	installTransport(tb, rt)
	be := &backend{fake: fake, transport: rt, client: cider.New(fake.base, fakeToken), host: inProcessHost}
	checkHermetic(tb, be)
	return be, in
}

func statePath(tb testing.TB) string {
	tb.Helper()
	return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "lazycider", "state.json")
}

func writeState(tb testing.TB, doc string) []byte {
	tb.Helper()
	p := statePath(tb)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(doc), 0o600); err != nil {
		tb.Fatal(err)
	}
	return []byte(doc)
}

func requireStateUnchanged(t *testing.T, want []byte) {
	t.Helper()
	got, err := os.ReadFile(statePath(t))
	if err != nil {
		t.Fatalf("state file is gone: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("state file was rewritten:\n%s", got)
	}
}

func plain(view string) string { return ansi.Strip(view) }

func quitBy(t *testing.T, s *session, keys ...tea.KeyMsg) {
	t.Helper()
	s.press(keys...)
	if !s.quit {
		t.Fatal("the program did not quit")
	}
}

var (
	ctrlC     = tea.KeyMsg{Type: tea.KeyCtrlC}
	enterKey  = tea.KeyMsg{Type: tea.KeyEnter}
	escKey    = tea.KeyMsg{Type: tea.KeyEsc}
	backspace = tea.KeyMsg{Type: tea.KeyBackspace}
	ctrlA     = tea.KeyMsg{Type: tea.KeyCtrlA}
	ctrlS     = tea.KeyMsg{Type: tea.KeyCtrlS}
	ctrlL     = tea.KeyMsg{Type: tea.KeyCtrlL}
)

func TestInvariantK2_QuitAfterAFailedStateLoadKeepsTheFile(t *testing.T) {
	for name, quit := range map[string][]tea.KeyMsg{"colon-q": {runes(":"), runes("q"), enterKey}, "ctrl-c": {ctrlC}} {
		t.Run(name, func(t *testing.T) {
			be, _ := startIntercepted(t, nil)
			want := writeState(t, `{"schemaVersion":2,"activePlaylistId":"p.0003","centerSelected":4}`)
			s := newSession(t, be)
			s.boot(120, 40)
			if !strings.Contains(plain(s.view()), "Could not load state") {
				t.Fatalf("a schema 2 state was not refused:\n%s", plain(s.view()))
			}
			s.do("open")
			quitBy(t, s, quit...)
			requireStateUnchanged(t, want)
		})
	}
}

func TestInvariantK2_QuitWhileThePlaylistIsLoadingKeepsTheFile(t *testing.T) {
	for name, quit := range map[string][]tea.KeyMsg{"colon-q": {runes(":"), runes("q"), enterKey}, "ctrl-c": {ctrlC}} {
		t.Run(name, func(t *testing.T) {
			be, _ := startIntercepted(t, func(in *interceptor) { in.failRun = "/v1/me/library/playlists/p.0002/tracks" })
			want := writeState(t, `{"schemaVersion":1,"activePlaylistId":"p.0002","activePlaylistName":"深夜の散歩","centerSelected":3,"contextTrackIds":["i.P02T001","i.P02T002"]}`)
			s := newSession(t, be)
			s.boot(120, 40)
			if be.fake.snapshot()["run-v3 (failed)"] == 0 {
				t.Fatal("the restored playlist was never requested")
			}
			quitBy(t, s, quit...)
			requireStateUnchanged(t, want)
		})
	}
}

func TestInvariantK5_KeysAreIgnoredUntilStateLoads(t *testing.T) {
	be, _ := startIntercepted(t, nil)
	s := newSession(t, be)
	s.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	before := s.view()
	s.press(runes("j"), runes(":"), runes("q"), enterKey, ctrlS, runes("y"), runes(" "), runes("n"), runes("r"), ctrlL)
	if s.view() != before {
		t.Fatal("a key changed the screen before the state loaded")
	}
	if n := be.fake.servedCount(); n != 0 {
		t.Fatalf("keys before the state loaded sent %d requests", n)
	}
	quitBy(t, s, ctrlC)
	if _, err := os.Stat(statePath(t)); !os.IsNotExist(err) {
		t.Fatalf("quitting before the state loaded wrote it: %v", err)
	}
}

func TestInvariantK6_AnotherKeyCancelsAPendingG(t *testing.T) {
	be, _ := startIntercepted(t, nil)
	s := newSession(t, be)
	s.boot(120, 40)
	s.do("open")
	s.do("bottom")
	atBottom := s.view()
	s.press(runes("g"), runes("x"), runes("g"))
	if s.view() != atBottom {
		t.Fatal("g x g moved the selection like gg")
	}
	s.press(runes("g"))
	if s.view() == atBottom {
		t.Fatal("the last g did not complete gg")
	}
}

func TestInvariantK8_GGSelectsTheHeroAndGClearsIt(t *testing.T) {
	be, in := startIntercepted(t, nil)
	s := newSession(t, be)
	s.boot(120, 40)
	s.do("open")
	s.do("bottom")
	s.do("submit")
	if p := in.lastPlay(t); p["type"] != "library-songs" || p["id"] != trackID(1, playlistTrackCount(1)) {
		t.Fatalf("enter after G played %v, want the last track", p)
	}
	s.do("top")
	s.do("submit")
	if p := in.lastPlay(t); p["type"] != "library-playlists" || p["id"] != playlistID(1) {
		t.Fatalf("enter after gg played %v, want the playlist from its hero", p)
	}
}

func focusCenter(t *testing.T, s *session) {
	t.Helper()
	for range 4 {
		if strings.Contains(plain(s.view()), "focus center") {
			return
		}
		s.press(tea.KeyMsg{Type: tea.KeyCtrlH})
	}
	t.Fatalf("could not focus the center panel:\n%s", plain(s.view()))
}

func TestInvariantK12_EnterOnASearchHeaderTogglesItInPlace(t *testing.T) {
	be, _ := startIntercepted(t, nil)
	s := newSession(t, be)
	s.boot(200, 60)
	s.do("search")
	s.do("type:tokyo")
	s.do("submit")
	focusCenter(t, s)
	s.do("top")
	open := s.view()
	if !strings.Contains(plain(open), "Tokyo Drift") {
		t.Fatalf("songs section is not expanded:\n%s", plain(open))
	}
	s.do("submit")
	folded := s.view()
	if folded == open || strings.Contains(plain(folded), "Tokyo Drift") || !strings.Contains(plain(folded), "Songs (5)") {
		t.Fatalf("enter on the header did not fold the songs section:\n%s", plain(folded))
	}
	s.do("submit")
	if s.view() != open {
		t.Fatal("the second enter did not unfold the same header")
	}
}

func TestInvariantK15_EscInTheSearchPromptRestoresFocusAndResults(t *testing.T) {
	be, _ := startIntercepted(t, nil)
	s := newSession(t, be)
	s.boot(200, 60)
	s.do("search")
	s.do("type:tokyo")
	s.do("submit")
	focusCenter(t, s)
	before := s.view()
	s.press(ctrlS)
	s.do("type:abc")
	s.press(escKey)
	if s.view() != before {
		t.Fatalf("esc did not restore the screen:\n%s", plain(s.view()))
	}
}

func TestInvariantK22_PromptsEditRunesAndRejectMultiRuneKeys(t *testing.T) {
	for name, open := range map[string]tea.KeyMsg{"command": runes(":"), "search": ctrlS} {
		t.Run(name, func(t *testing.T) {
			be, _ := startIntercepted(t, nil)
			ref := newSession(t, be)
			ref.boot(120, 40)
			ref.press(open, runes("教"))
			want := ref.view()

			s := newSession(t, be)
			s.boot(120, 40)
			s.press(open, runes("教"), runes("育"), backspace)
			if s.view() != want {
				t.Fatalf("backspace did not delete exactly one rune:\n%s", plain(s.view()))
			}
			s.press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ab")}, ctrlA, tea.KeyMsg{Type: tea.KeyF1})
			if s.view() != want {
				t.Fatalf("a multi-rune key reached the prompt:\n%s", plain(s.view()))
			}
		})
	}
}

func TestInvariantS23_RestoredCursorIsClampedAfterTracksLoad(t *testing.T) {
	for _, tc := range []struct {
		selected string
		want     int
	}{{"5", 6}, {"999", playlistTrackCount(1)}, {"-4", 1}} {
		t.Run(tc.selected, func(t *testing.T) {
			be, in := startIntercepted(t, nil)
			writeState(t, `{"schemaVersion":1,"activePlaylistId":"p.0001","activePlaylistName":"Favoritos ★","centerSelected":`+tc.selected+`}`)
			s := newSession(t, be)
			s.boot(120, 40)
			s.do("submit")
			if p := in.lastPlay(t); p["id"] != trackID(1, tc.want) {
				t.Fatalf("restored cursor played %v, want track %d", p, tc.want)
			}
		})
	}
}

func TestInvariantR12_ProgressOutOfRangeNeverBreaksTheFrame(t *testing.T) {
	for _, tc := range []struct {
		name     string
		pos, dur float64
	}{{"past-end", 1e9, nowPlayingDurMS}, {"negative", -30, nowPlayingDurMS}, {"zero-duration", 42, 0}, {"negative-duration", 42, -5000}} {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			t.Run(goldenName(tc.name, w, h), func(t *testing.T) {
				be, _ := startIntercepted(t, func(in *interceptor) {
					in.rewrite = func(path string, body []byte) []byte {
						if path != "/api/v1/playback/now-playing" {
							return body
						}
						var doc map[string]any
						if json.Unmarshal(body, &doc) != nil {
							return body
						}
						info, ok := doc["info"].(map[string]any)
						if !ok {
							return body
						}
						info["currentPlaybackTime"] = tc.pos
						info["durationInMillis"] = tc.dur
						out, _ := json.Marshal(doc)
						return out
					}
				})
				s := newSession(t, be)
				s.boot(w, h)
				for _, a := range []string{"open", "lyrics", "lyrics"} {
					s.do(a)
					view := s.view()
					if lipgloss.Width(view) > w || lipgloss.Height(view) > h {
						t.Fatalf("frame after %s is %dx%d on a %dx%d terminal", a, lipgloss.Width(view), lipgloss.Height(view), w, h)
					}
				}
			})
		}
	}
}
