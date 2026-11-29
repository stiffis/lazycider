package mpd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

func TestNET14_QuoteRejectsNewline(t *testing.T) {
	for _, input := range []string{"file\nclear", "file\rplay", "file\x00stop"} {
		if _, err := Quote(input); !errors.Is(err, errArgument) {
			t.Errorf("the argument did not return a validation error")
		}
	}
	if got, err := Quote(`a "b"\c`); got != `"a \"b\"\\c"` || err != nil {
		t.Fatalf("Quote = %q, %v", got, err)
	}
}

func TestREQ02RES_BinaryChunkCaps(t *testing.T) {
	for _, raw := range []string{
		"size: 1\nbinary: 8388609\n", "binary: -1\n", "binary: 0\n\nbinary: 0\n\nOK\n",
		"file: " + strings.Repeat("x", maxLine) + "\nOK\n", strings.Repeat("file: x\n", maxItems+1) + "OK\n",
	} {
		if _, err := readReplies(bufio.NewReaderSize(strings.NewReader(raw), maxLine), 1, true); !errors.Is(err, errResponse) {
			t.Fatalf("invalid response returned %v", err)
		}
	}
	raw := "size: 3\nbinary: 3\nx\x00y\nOK\n"
	if rs, err := readReplies(bufio.NewReaderSize(strings.NewReader(raw), maxLine), 1, true); err != nil || string(rs[0].binary) != "x\x00y" {
		t.Fatalf("valid binary response: %+v, %v", rs, err)
	}
	if _, err := readReplies(bufio.NewReaderSize(strings.NewReader(raw), maxLine), 1, false); !errors.Is(err, errResponse) {
		t.Fatalf("binary outside artwork: %v", err)
	}
}

func FuzzMPDResponse(f *testing.F) {
	f.Add("OK\n")
	f.Add("file: song.flac\nArtist: artist\nOK\n")
	f.Add("ACK [50@0] {readpicture} missing\n")
	f.Add("size: 3\nbinary: 3\na\x00b\nOK\n")
	f.Fuzz(func(t *testing.T, raw string) {
		_, _ = readReplies(bufio.NewReaderSize(strings.NewReader(raw), maxLine), 1, true)
	})
}

func fakeMPD(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mpd.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = io.WriteString(conn, "OK MPD 0.24.0\n")
		serve(conn)
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})
	return path
}

func openTest(t *testing.T, opts map[string]string) backend.Backend {
	t.Helper()
	b, err := Descriptor().Open(t.Context(), opts, backend.Env{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func TestPlaybackAndLibraryOverUnixSocket(t *testing.T) {
	path := fakeMPD(t, func(conn net.Conn) {
		s := bufio.NewScanner(conn)
		batch := false
		volume := "65"
		for s.Scan() {
			name, args, _ := strings.Cut(s.Text(), " ")
			switch name {
			case "command_list_ok_begin":
				batch = true
				continue
			case "command_list_end":
				batch = false
				_, _ = io.WriteString(conn, "OK\n")
				continue
			case "status":
				_, _ = fmt.Fprintf(conn, "volume: %s\nstate: play\nplaylistlength: 1\nsong: 0\nelapsed: 12.250\n", volume)
			case "setvol":
				volume = strings.Trim(args, `"`)
			case "currentsong", "playlistinfo", "find", "search", "listplaylistinfo":
				_, _ = io.WriteString(conn, "file: an album/song.flac\nArtist: Artist\nTitle: Song\x1b\u202e\nAlbum: Album\nduration: 120.5\n")
			case "listplaylists":
				_, _ = io.WriteString(conn, "playlist: Favourites\n")
			default:
				_, _ = io.WriteString(conn, "ACK [5@0] {command} unsupported\n")
				continue
			}
			end := "OK\n"
			if batch {
				end = "list_OK\n"
			}
			_, _ = io.WriteString(conn, end)
		}
	})
	f := openTest(t, map[string]string{"address": path}).Facets()
	status, err := f.Player.Status(t.Context(), backend.StatusRequest{})
	if err != nil || !status.HasTrack || status.Track.Title != "Song" || !text.IsClean(status.Track.Ref.ID) || status.Position != 12250*time.Millisecond {
		t.Fatalf("status: %+v, %v", status, err)
	}
	if volume, err := f.Volume.AdjustVolume(t.Context(), 80); err != nil || volume != 100 {
		t.Fatalf("volume: %d, %v", volume, err)
	}
	if q, err := f.Queue.Queue(t.Context()); err != nil || q.Current != 0 || len(q.Items) != 1 || q.Hash == 0 {
		t.Fatalf("queue: %+v, %v", q, err)
	}
	pl, err := f.Library.Playlists(t.Context())
	if err != nil || len(pl) != 1 || pl[0].Name != "Favourites" {
		t.Fatalf("playlists: %+v, %v", pl, err)
	}
	if songs, err := f.Library.Tracks(t.Context(), pl[0].Ref, ""); err != nil || len(songs.Tracks) != 1 || songs.Next != "" {
		t.Fatalf("playlist tracks: %+v, %v", songs, err)
	}
	if result, err := f.Catalog.Search(t.Context(), music.SearchQuery{Text: "song"}); err != nil || len(result.Songs) != 1 || len(result.Albums) != 1 {
		t.Fatalf("search: %+v, %v", result, err)
	}
}

func TestSECFS07_PasswordNeverInError(t *testing.T) {
	const testSecret = "fixture-password"
	path := fakeMPD(t, func(conn net.Conn) {
		_, _ = bufio.NewReader(conn).ReadString('\n')
		_, _ = io.WriteString(conn, "ACK [3@0] {password} "+testSecret+"\n")
	})
	t.Setenv("MPD_HOST", testSecret+"@"+path)
	m := openTest(t, nil)
	_, err := m.Facets().Player.Status(t.Context(), backend.StatusRequest{})
	if !errors.Is(err, backend.ErrUnauthorized) || strings.Contains(err.Error(), testSecret) || strings.Contains(m.Info().Endpoint, testSecret) {
		t.Fatal("MPD did not return an auth error without credentials")
	}
}

func TestSECFS07_PeerCredMismatchNoSecret(t *testing.T) {
	first, second := net.Pipe()
	defer first.Close()
	defer second.Close()
	pass, _ := secret.NewPassword("fixture-password")
	m := &client{password: pass}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := m.authorize(ctx, newWire(first), endpoint{local: true}); !errors.Is(err, backend.ErrUnauthorized) {
		t.Fatalf("unverifiable peer: %v", err)
	}
	_ = second.SetReadDeadline(time.Now())
	if n, _ := second.Read(make([]byte, 1)); n != 0 {
		t.Fatal("secret was sent to an unverifiable peer")
	}
}

func TestSECFS09_SidecarConfined(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.lrc")
	for _, path := range []string{outside, filepath.Join(root, "song.lrc")} {
		if err := os.WriteFile(path, []byte("[00:01]Example\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked.lrc")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "fifo.lrc"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := openTest(t, map[string]string{"address": "127.0.0.1:6600", "musicDir": root}).Facets()
	for _, path := range []string{"linked.flac", "fifo.flac", "../outside.flac", "/outside.flac"} {
		if _, err := f.Lyrics.Lyrics(t.Context(), music.Track{Ref: makeRef(music.KindSong, path)}); !errors.Is(err, music.ErrNoLyrics) {
			t.Errorf("sidecar request for %q: %v", path, err)
		}
	}
	if doc, err := f.Lyrics.Lyrics(t.Context(), music.Track{Ref: makeRef(music.KindSong, "song.flac")}); err != nil || doc.Text != "Example" {
		t.Fatalf("valid lyrics: %+v, %v", doc, err)
	}
}

func TestWatchChangeAndCancellation(t *testing.T) {
	noidle := make(chan string, 1)
	waiting := make(chan struct{})
	path := fakeMPD(t, func(conn net.Conn) {
		s := bufio.NewScanner(conn)
		if s.Scan() && strings.HasPrefix(s.Text(), "idle ") {
			_, _ = io.WriteString(conn, "changed: player\nchanged: playlist\nOK\n")
		}
		if s.Scan() && strings.HasPrefix(s.Text(), "idle ") {
			close(waiting)
			if s.Scan() {
				noidle <- s.Text()
				_, _ = io.WriteString(conn, "OK\n")
			}
		}
	})
	b := openTest(t, map[string]string{"address": path})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	changes, err := b.Facets().Watch.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-changes:
		if !got.Queue || got.Fields&music.FieldTrack == 0 {
			t.Fatalf("change: %+v", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	if _, ok := <-changes; ok {
		t.Fatal("watch channel remained open")
	}
	select {
	case line := <-noidle:
		if line != "noidle" {
			t.Fatalf("expected noidle, got %q", line)
		}
	case <-time.After(time.Second):
		t.Fatal("noidle was not sent")
	}
}
