package tui_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/godbus/dbus/v5"

	"github.com/stiffis/lazycider/internal/artwork"
	bk "github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/mpd"
	"github.com/stiffis/lazycider/internal/backend/mpris"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/lyrics"
	lyricsall "github.com/stiffis/lazycider/internal/lyrics/all"
	"github.com/stiffis/lazycider/internal/lyrics/lrclib"
	"github.com/stiffis/lazycider/internal/lyrics/ovh"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui"
	"github.com/stiffis/lazycider/internal/tui/app"
	"github.com/stiffis/lazycider/internal/ui/image"
)

type unwatched struct{ bk.Backend }

func (u unwatched) Facets() bk.Facets {
	f := u.Backend.Facets()
	f.Watch = nil
	return f
}

func (u unwatched) Caps() caps.Set { return u.Backend.Caps() &^ caps.Watch }

func lineSafe(key string) string {
	return strings.NewReplacer("\n", " ", "\r", " ").Replace(hostileString(key, ""))
}

func pathSafe(key string) string {
	return strings.ReplaceAll(lineSafe(key), "\\", "")
}

func guardNetwork(tb testing.TB, handlers map[string]http.Handler) {
	tb.Helper()
	isolateEnvironment(tb)
	rt := &routedTransport{inProcess: handlers, real: &http.Transport{Proxy: nil}}
	installTransport(tb, rt)
	home := realHomeMarks()
	tb.Cleanup(func() {
		if changed := changedHomeMarks(home); len(changed) > 0 {
			tb.Errorf("test changed files under the real HOME: %v", changed)
		}
		if hosts := rt.blockedHosts(); len(hosts) > 0 {
			tb.Errorf("tried to reach external hosts: %v", hosts)
		}
	})
}

func backendSession(tb testing.TB, b bk.Backend, remoteLyrics bool) *session {
	tb.Helper()
	b = unwatched{b}
	tb.Cleanup(func() { _ = b.Close() })
	clk := clock.Real{}
	info := b.Info()
	cfg := config.Defaults()
	cfg.Backend.Kind = info.Kind
	if remoteLyrics {
		for i := range cfg.Lyrics {
			cfg.Lyrics[i].On = true
		}
		cfg.Origin[config.PathLyricsProviders] = config.SourceFile
	}
	state, stateErr := persist.Open()
	store, err := artwork.NewStore(artwork.StoreOptions{Clock: clk})
	if err != nil {
		tb.Fatal(err)
	}
	model := tui.New(app.Deps{
		Backend:        b,
		Backends:       []bk.Descriptor{mpd.Descriptor(), mpris.Descriptor()},
		Config:         cfg,
		Lyrics:         lyrics.NewChain(lyricsall.Providers(), lyrics.Env{Backend: b.Facets().Lyrics, Name: info.Name, Clock: clk}, app.LyricsConfig(cfg)),
		Artwork:        store,
		Image:          image.NewRenderer(image.ModeBlocks, image.Caps{}),
		Profile:        lipgloss.ColorProfile(),
		State:          state,
		StateOpenError: stateErr,
		Clock:          clk,
		Rand:           func() float64 { return 0.5 },
		Strict:         true,
	})
	return &session{tb: tb, variant: v2, model: model}
}

type hostileMPD struct {
	mu       sync.Mutex
	commands map[string]int
}

func (f *hostileMPD) song(pos int) string {
	return fmt.Sprintf("file: hx/song%d.flac\nTitle: %s\nArtist: %s\nAlbum: %s\nAlbumArtist: %s\nGenre: %s\nduration: 263.000\nTime: 263\nPos: %d\nId: %d\n",
		pos, lineSafe(fmt.Sprintf("mpd-title-%d", pos)), lineSafe("mpd-artist"), lineSafe("mpd-album"), lineSafe("mpd-albumartist"), lineSafe("mpd-genre"), pos, pos+1)
}

func (f *hostileMPD) reply(name, args string) (string, bool) {
	f.mu.Lock()
	f.commands[name]++
	f.mu.Unlock()
	switch name {
	case "status":
		return "volume: 65\nrepeat: 0\nrandom: 0\nsingle: 0\nconsume: 0\nplaylistlength: 2\nstate: play\nsong: 0\nsongid: 1\nelapsed: 42.000\nduration: 263.000\n", true
	case "currentsong":
		return f.song(0), true
	case "playlistinfo", "find", "search", "listplaylistinfo", "plchanges":
		return f.song(0) + f.song(1), true
	case "listplaylists":
		return "playlist: " + pathSafe("mpd-playlist") + "\nLast-Modified: 2026-01-01T00:00:00Z\nplaylist: " + lineSafe("mpd-rejected") + "\nLast-Modified: 2026-01-01T00:00:00Z\n", true
	case "list":
		tag, _, _ := strings.Cut(args, " ")
		tag = strings.Trim(tag, `"`)
		if tag == "" {
			tag = "album"
		}
		return strings.ToUpper(tag[:1]) + tag[1:] + ": " + lineSafe("mpd-list-"+tag) + "\n", true
	case "readpicture", "albumart":
		return "ACK [50@0] {" + name + "} No file exists\n", false
	}
	return "", true
}

func (f *hostileMPD) serve(conn net.Conn) {
	defer conn.Close()
	_, _ = io.WriteString(conn, "OK MPD 0.24.0\n")
	s := bufio.NewScanner(conn)
	batch := false
	var out strings.Builder
	for s.Scan() {
		name, args, _ := strings.Cut(s.Text(), " ")
		switch name {
		case "command_list_ok_begin", "command_list_begin":
			batch = true
			out.Reset()
			continue
		case "command_list_end":
			batch = false
			out.WriteString("OK\n")
			_, _ = io.WriteString(conn, out.String())
			continue
		case "idle":
			continue
		case "noidle", "close":
			_, _ = io.WriteString(conn, "OK\n")
			if name == "close" {
				return
			}
			continue
		}
		body, ok := f.reply(name, args)
		if !ok {
			if batch {
				out.WriteString(body)
				_, _ = io.WriteString(conn, out.String())
				batch = false
				continue
			}
			_, _ = io.WriteString(conn, body)
			continue
		}
		if batch {
			out.WriteString(body + "list_OK\n")
			continue
		}
		_, _ = io.WriteString(conn, body+"OK\n")
	}
}

func startHostileMPD(tb testing.TB) (*hostileMPD, string) {
	tb.Helper()
	sock := filepath.Join(tb.TempDir(), "mpd.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		tb.Fatal(err)
	}
	f := &hostileMPD{commands: map[string]int{}}
	var conns sync.WaitGroup
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.SetDeadline(time.Now().Add(30 * time.Second))
			conns.Add(1)
			go func() {
				defer conns.Done()
				f.serve(c)
			}()
		}
	}()
	tb.Cleanup(func() {
		_ = l.Close()
		<-done
		conns.Wait()
	})
	return f, sock
}

func openMPD(tb testing.TB, sock, musicDir string) bk.Backend {
	tb.Helper()
	opts := map[string]string{"address": sock}
	if musicDir != "" {
		opts["musicDir"] = musicDir
	}
	b, err := mpd.Descriptor().Open(tb.Context(), opts, bk.Env{})
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func hostileMusicDir(tb testing.TB) string {
	tb.Helper()
	dir := tb.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "hx"), 0o700); err != nil {
		tb.Fatal(err)
	}
	var lrc strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&lrc, "[00:%02d.00]verse %d HX-mpd-LYRIC%s\n", 36+i*2, i, strings.ReplaceAll(hostileFixture, "\n", " "))
	}
	if err := os.WriteFile(filepath.Join(dir, "hx", "song0.lrc"), []byte(lrc.String()), 0o600); err != nil {
		tb.Fatal(err)
	}
	return dir
}

func lyricsProvider(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	})
}

func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == 0x2028 || r == 0x2029:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func remoteLyricsDoc(marker string, synced bool) string {
	var b strings.Builder
	for i := 0; i < 8; i++ {
		if synced {
			fmt.Fprintf(&b, "[00:%02d.00]", 36+i*2)
		}
		fmt.Fprintf(&b, "line %d %s%s\n", i, marker, hostileFixture)
	}
	return b.String()
}

var backendSteps = []step{
	{label: "boot", frame: true},
	{label: "lyrics panel", actions: []string{"lyrics"}, frame: true},
	{label: "up next", actions: []string{"upnext"}, frame: true},
	{label: "sidebar opened", actions: []string{"pane-left", "down", "open"}, frame: true},
	{label: "search results", actions: []string{"search", "type:hx", "submit"}, frame: true},
	{label: "result opened", actions: []string{"down", "open"}, frame: true},
}

func playBackendScenario(tb testing.TB, s *session, w, h int, frame func(label, view string)) {
	tb.Helper()
	s.boot(w, h)
	for _, st := range backendSteps {
		for _, a := range st.actions {
			s.do(a)
		}
		if st.frame {
			frame(st.label, s.view())
		}
	}
	if len(s.stalled) > 0 {
		tb.Fatalf("commands blocked longer than %s: %v", cmdWatchdog, s.stalled)
	}
	if s.quit {
		tb.Fatal("scenario quit the program")
	}
}

func scanFrames(t *testing.T, name string, newSession func(t *testing.T) *session, markers, absent []string) {
	t.Helper()
	for _, size := range goldenSizes {
		w, h := size[0], size[1]
		t.Run(goldenName(name, w, h), func(t *testing.T) {
			seen := map[string]bool{}
			s := newSession(t)
			playBackendScenario(t, s, w, h, func(label, view string) {
				if got := lipgloss.Width(view); got > w {
					t.Errorf("frame %q is %d columns wide, terminal has %d", label, got, w)
				}
				if got := lipgloss.Height(view); got > h {
					t.Errorf("frame %q is %d rows tall, terminal has %d", label, got, h)
				}
				for _, is := range ansiwalk(view) {
					t.Errorf("frame %q byte %d: %s", label, is.at, is.what)
					return
				}
				plain := ansi.Strip(view)
				for _, m := range markers {
					if strings.Contains(plain, m) {
						seen[m] = true
					}
				}
				for _, m := range absent {
					if strings.Contains(plain, m) {
						t.Errorf("frame %q shows %q, which the backend must reject", label, m)
					}
				}
			})
			if w < 200 {
				return
			}
			for _, m := range markers {
				if !seen[m] {
					t.Errorf("no frame shows %q, so that hostile field never reached the screen", m)
				}
			}
		})
	}
}

func TestHostileTERM02_MPDFramesNeverReachTheTerminal(t *testing.T) {
	scanFrames(t, "mpd", func(t *testing.T) *session {
		guardNetwork(t, nil)
		_, sock := startHostileMPD(t)
		return backendSession(t, openMPD(t, sock, hostileMusicDir(t)), false)
	}, []string{"HX-mpd-title-0", "HX-mpd-artist", "HX-mpd-album", "HX-mpd-playlist", "HX-mpd-LYRIC"}, []string{"HX-mpd-rejected"})
}

func TestHostileTERM02_RemoteLyricsFramesNeverReachTheTerminal(t *testing.T) {
	t.Run("lrclib", func(t *testing.T) {
		scanFrames(t, "lrclib", func(t *testing.T) *session {
			guardNetwork(t, map[string]http.Handler{
				lrclib.Host: lyricsProvider(`{"syncedLyrics":` + jsonString(remoteLyricsDoc("HX-lrclib-LYRIC", true)) + `}`),
				ovh.Host:    lyricsProvider(""),
			})
			_, sock := startHostileMPD(t)
			return backendSession(t, openMPD(t, sock, ""), true)
		}, []string{"HX-lrclib-LYRIC"}, nil)
	})
	t.Run("ovh", func(t *testing.T) {
		scanFrames(t, "ovh", func(t *testing.T) *session {
			guardNetwork(t, map[string]http.Handler{
				lrclib.Host: lyricsProvider(""),
				ovh.Host:    lyricsProvider(`{"lyrics":` + jsonString(remoteLyricsDoc("HX-ovh-LYRIC", false)) + `}`),
			})
			_, sock := startHostileMPD(t)
			return backendSession(t, openMPD(t, sock, ""), true)
		}, []string{"HX-ovh-LYRIC"}, nil)
	})
}

type hostileBusPlayer struct{}

func (hostileBusPlayer) metadata() map[string]dbus.Variant {
	var asText strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&asText, "[00:%02d.00]line %d HX-mpris-LYRIC%s\n", 36+i*2, i, hostileFixture)
	}
	return map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/lazycider/hx/track0")),
		"xesam:title":   dbus.MakeVariant(hostileString("mpris-title", "")),
		"xesam:artist":  dbus.MakeVariant([]string{hostileString("mpris-artist", ""), hostileString("mpris-feat", "")}),
		"xesam:album":   dbus.MakeVariant(hostileString("mpris-album", "")),
		"xesam:asText":  dbus.MakeVariant(asText.String()),
		"mpris:length":  dbus.MakeVariant(int64(263 * time.Second / time.Microsecond)),
	}
}

func (p hostileBusPlayer) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	return map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant("Playing"),
		"Position":       dbus.MakeVariant(int64(42 * time.Second / time.Microsecond)),
		"Rate":           dbus.MakeVariant(1.0),
		"Volume":         dbus.MakeVariant(0.65),
		"CanControl":     dbus.MakeVariant(true),
		"CanSeek":        dbus.MakeVariant(true),
		"Metadata":       dbus.MakeVariant(p.metadata()),
	}, nil
}

func (hostileBusPlayer) PlayPause() *dbus.Error { return nil }

func privateBus(t *testing.T) *dbus.Conn {
	t.Helper()
	if os.Getenv("LAZYCIDER_TEST_PRIVATE_BUS") != "1" {
		t.Skip("requires dbus-run-session")
	}
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		t.Fatal(err)
	}
	if err = conn.Auth(nil); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	if err = conn.Hello(); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	var names []string
	if err = conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if strings.HasPrefix(n, "org.mpris.MediaPlayer2.") {
			t.Fatalf("session bus already has %s; run inside a fresh dbus-run-session", n)
		}
	}
	return conn
}

func TestHostileTERM02_MPRISFramesNeverReachTheTerminal(t *testing.T) {
	bus := privateBus(t)
	const name = "org.mpris.MediaPlayer2.lazycider_hostile"
	reply, err := bus.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	p := hostileBusPlayer{}
	for _, iface := range []string{"org.freedesktop.DBus.Properties", "org.mpris.MediaPlayer2.Player"} {
		if err = bus.Export(p, "/org/mpris/MediaPlayer2", iface); err != nil {
			t.Fatal(err)
		}
	}
	scanFrames(t, "mpris", func(t *testing.T) *session {
		guardNetwork(t, nil)
		b, err := mpris.Descriptor().Open(t.Context(), map[string]string{"player": "lazycider_hostile"}, bk.Env{})
		if err != nil {
			t.Fatal(err)
		}
		return backendSession(t, b, false)
	}, []string{"HX-mpris-title", "HX-mpris-artist", "HX-mpris-LYRIC"}, nil)
}
