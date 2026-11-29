package tui_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/stiffis/lazycider/internal/backend/cider"
)

const hostilePayload = "\x1b]52;c;SGVsbG8=\x07\x1b[2J\u009b31m\u202e\u2066\U0010eeee\u0305\u0305\u0305\u0305\x1bP+q\x1b\\\x1b_Ga=T\x1b\\"

type hostileCider struct {
	fake         *fakeCider
	replace      *strings.Replacer
	failPlaylist bool
}

func hostileJSON(marker string) string {
	b, err := json.Marshal(marker + hostilePayload + " end")
	if err != nil {
		panic(err)
	}
	return string(b[1 : len(b)-1])
}

func (h *hostileCider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.failPlaylist && r.Method == http.MethodPost && r.URL.Path == "/api/v1/amapi/run-v3" {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("HX-ERROR" + hostilePayload))
		return
	}
	rec := httptest.NewRecorder()
	h.fake.ServeHTTP(rec, r)
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	body := rec.Body.String()
	if !strings.HasPrefix(r.URL.Path, "/artwork/") {
		body = h.replace.Replace(body)
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write([]byte(body))
}

func startHostileCider(tb testing.TB, failPlaylist bool) *backend {
	tb.Helper()
	isolateEnvironment(tb)
	fake := newFakeCider("https://" + inProcessHost)
	h := &hostileCider{fake: fake, failPlaylist: failPlaylist, replace: strings.NewReplacer(
		playlistNames[0], hostileJSON("HX-PLAYLIST"),
		catalogAlbums[0].name, hostileJSON("HX-ALBUM"),
		catalogAlbums[0].artist, hostileJSON("HX-SUBTITLE"),
		catalogPlaylists[0].curator, hostileJSON("HX-CURATOR"),
		trackTitle(nowPlayingList, nowPlayingIndex), hostileJSON("HX-TRACK"),
		lyricPhrases[8], hostileJSON("HX-LYRIC"),
	)}
	rt := &routedTransport{inProcess: map[string]http.Handler{inProcessHost: h}, real: &http.Transport{Proxy: nil}}
	installTransport(tb, rt)
	be := &backend{fake: fake, transport: rt, client: cider.New(fake.base, fakeToken), host: inProcessHost}
	checkHermetic(tb, be)
	return be
}

func assertTerminalSafe(t *testing.T, label, frame string) {
	t.Helper()
	for i := 0; i < len(frame); i++ {
		if frame[i] != 0x1b {
			continue
		}
		j := i + 1
		if j >= len(frame) || frame[j] != '[' {
			t.Fatalf("%s: frame has a non-CSI escape at byte %d: %q", label, i, frame[i:min(len(frame), i+16)])
		}
		j++
		for j < len(frame) && (frame[j] >= '0' && frame[j] <= '9' || frame[j] == ';' || frame[j] == ':') {
			j++
		}
		if j >= len(frame) || frame[j] != 'm' {
			t.Fatalf("%s: frame has a non-SGR escape at byte %d: %q", label, i, frame[i:min(len(frame), j+1)])
		}
		i = j
	}
	for _, r := range frame {
		switch {
		case r == '\n' || r == 0x1b:
		case r == '\u200c' || r == '\u200d':
		case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Cf, r), r >= 0xf0000:
			t.Fatalf("%s: frame contains %U", label, r)
		}
	}
	if strings.Contains(frame, "\u0305\u0305\u0305\u0305") {
		t.Fatalf("%s: frame keeps more than three stacked combining marks", label)
	}
}

func requireMarker(t *testing.T, frames []string, marker string) {
	t.Helper()
	for _, f := range frames {
		if strings.Contains(f, marker) {
			return
		}
	}
	t.Fatalf("no frame shows %q, so the hostile field never reached the screen", marker)
}

func hostileFrames(t *testing.T, be *backend, w, h int, steps ...[]string) []string {
	t.Helper()
	s := newSession(t, be)
	s.boot(w, h)
	frames := []string{s.view()}
	for _, st := range steps {
		for _, a := range st {
			s.do(a)
		}
		frames = append(frames, s.view())
	}
	for i, f := range frames {
		assertTerminalSafe(t, t.Name()+"#"+string(rune('0'+i)), f)
	}
	return frames
}

func TestTERM01_HeroTitlesAreSanitized(t *testing.T) {
	be := startHostileCider(t, false)
	frames := hostileFrames(t, be, 120, 40, []string{"open"})
	requireMarker(t, frames, "HX-PLAYLIST")
	catalog := []string{"search", "type:tokyo", "submit"}
	for n := range 16 {
		open := append([]string(nil), catalog...)
		for range n {
			open = append(open, "down")
		}
		open = append(open, "open")
		frames = append(frames, hostileFrames(t, startHostileCider(t, false), 120, 40, open)...)
	}
	requireMarker(t, frames, "HX-ALBUM")
	requireMarker(t, frames, "HX-SUBTITLE")
	requireMarker(t, frames, "HX-CURATOR")
}

func TestSECFS01_RestoredPlaylistNameIsSanitized(t *testing.T) {
	be := startHostileCider(t, true)
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "lazycider", "state.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "activePlaylistId": playlistID(2), "activePlaylistName": "HX-STATE" + hostilePayload,
		"activePlaylistUrl": "https://music.apple.com/library/playlist/" + playlistID(2),
		"contextTrackIds":   []string{trackID(2, 1), trackID(2, 2)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, st, 0o600); err != nil {
		t.Fatal(err)
	}
	frames := hostileFrames(t, be, 120, 40)
	requireMarker(t, frames, "HX-STATE")
}

func TestNET16_BidiAndFormatCharactersNeverReachTheFrame(t *testing.T) {
	be := startHostileCider(t, false)
	frames := hostileFrames(t, be, 120, 40, []string{"open"}, []string{"lyrics"}, []string{"focus-right", "focus-right"})
	requireMarker(t, frames, "HX-TRACK")
	requireMarker(t, frames, "HX-LYRIC")
	failing := startHostileCider(t, true)
	for _, frame := range hostileFrames(t, failing, 120, 40) {
		if strings.Contains(frame, "HX-ERROR") {
			t.Fatal("raw server error in frame")
		}
	}
}
