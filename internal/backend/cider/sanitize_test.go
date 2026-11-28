package cider

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/backend/backendtest"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const hostileField = "  HX\x1b]52;c;SGVsbG8=\x07\u009b2J\u202e\u2066\U0010eeee  name\x00\t "

func hostileCider(t *testing.T) *Client {
	t.Helper()
	t.Setenv("CIDER_STOREFRONT", "us")
	h := func() map[string]any {
		return map[string]any{"name": hostileField, "artistName": hostileField, "albumName": hostileField, "curatorName": hostileField,
			"genreNames": []string{hostileField}, "artwork": map[string]any{"url": "http://cider.test/{w}x{h}.jpg"}}
	}
	row := func(id, typ string) map[string]any { return map[string]any{"id": id, "type": typ, "attributes": h()} }
	resource := func(rows ...map[string]any) any { return map[string]any{"data": map[string]any{"data": rows}} }
	c := New("http://cider.test", "tok")
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		var body any
		switch {
		case r.URL.Path == "/api/v1/playback/now-playing":
			body = map[string]any{"info": h()}
		case r.URL.Path == "/api/v1/playback/queue":
			body = []any{row("q1", "songs")}
		case strings.HasPrefix(r.URL.Path, "/api/v1/lyrics/"):
			body = map[string]any{"lyrics": "[00:01.00]first " + hostileField + "\r\n\n[00:02.00]second\u202e  line"}
		case r.URL.Path == "/api/v1/amapi/run-v3":
			p := runV3RequestedPath(t, r)
			switch {
			case strings.Contains(p, "/search"):
				results := map[string]any{}
				for _, k := range []string{"library-songs", "songs", "artists", "albums", "playlists"} {
					results[k] = map[string]any{"data": []any{row("s-"+k, k)}}
				}
				body = map[string]any{"data": map[string]any{"results": results}}
			default:
				body = resource(row("p1", "library-playlists"))
			}
		default:
			return reply(404, `{}`), nil
		}
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return reply(200, string(b)), nil
	})
	return c
}

func requireCleanName(t *testing.T, field, s string) {
	t.Helper()
	if !text.IsClean(s) || s != "HX]52;c;SGVsbG8=2J name" {
		t.Errorf("%s = %q, want the cleaned name", field, s)
	}
}

func TestTERM01_DecodersCleanDisplayFields(t *testing.T) {
	c := hostileCider(t)
	np, err := c.NowPlaying(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	requireCleanName(t, "NowPlaying.Track", np.Track)
	requireCleanName(t, "NowPlaying.Artist", np.Artist)
	requireCleanName(t, "NowPlaying.Album", np.Album)
	head, err := c.QueueHeadWithArtwork(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	requireCleanName(t, "QueueHead.Track", head.Track)
	requireCleanName(t, "QueueHead.Artist", head.Artist)
	requireCleanName(t, "QueueHead.Album", head.Album)
	queue, _, err := c.QueueTracks(context.Background())
	if err != nil || len(queue) != 1 {
		t.Fatalf("QueueTracks = %v, %v", queue, err)
	}
	requireCleanName(t, "Queue.Title", queue[0].Title)
	requireCleanName(t, "Queue.Artist", queue[0].Artist)
	requireCleanName(t, "Queue.Album", queue[0].Album)
	lists, err := c.ListLibraryPlaylists(context.Background())
	if err != nil || len(lists) != 1 {
		t.Fatalf("ListLibraryPlaylists = %v, %v", lists, err)
	}
	requireCleanName(t, "Playlist.Name", lists[0].Name)
	tracks, err := c.ListPlaylistTracks(context.Background(), "p1")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("ListPlaylistTracks = %v, %v", tracks, err)
	}
	requireCleanName(t, "Track.Title", tracks[0].Title)
	requireCleanName(t, "Track.Artist", tracks[0].Artist)
	requireCleanName(t, "Track.Album", tracks[0].Album)
	all, err := c.SearchAll(context.Background(), "x", 5)
	if err != nil {
		t.Fatal(err)
	}
	for k, rows := range all {
		for _, r := range rows {
			requireCleanName(t, k+".Title", r.Title)
			requireCleanName(t, k+".Artist", r.Artist)
			requireCleanName(t, k+".Album", r.Album)
		}
	}
	for _, kind := range []string{"albums", "playlists", "artists"} {
		d, err := c.SearchDetail(context.Background(), kind, "id1")
		if err != nil {
			t.Fatalf("SearchDetail(%s): %v", kind, err)
		}
		requireCleanName(t, kind+".Title", d.Title)
		requireCleanName(t, kind+".Subtitle", d.Subtitle)
	}
}

func TestNET16_LyricsAreCleanedPerLine(t *testing.T) {
	c := hostileCider(t)
	doc, err := c.LyricsDocument(context.Background(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(doc.Text, "\n")
	if len(lines) != 3 {
		t.Fatalf("lyrics lost their line structure: %q", doc.Text)
	}
	for _, l := range lines {
		if !text.IsClean(l) {
			t.Errorf("lyrics line %q is not clean", l)
		}
	}
	if len(doc.Lines) != 2 || doc.Lines[0].Text != "first HX]52;c;SGVsbG8=2J name" || doc.Lines[1].Text != "second line" {
		t.Fatalf("parsed lyric lines = %#v", doc.Lines)
	}
}

func TestNET16_LyricsDocumentIsCapped(t *testing.T) {
	long := strings.Repeat(strings.Repeat("a", text.MaxLyricLine+10)+"\n", 80)
	got := cleanLyricsText(long)
	if n := len([]rune(got)); n > text.MaxLyricsDoc {
		t.Fatalf("lyrics document has %d runes, cap is %d", n, text.MaxLyricsDoc)
	}
	for _, l := range strings.Split(got, "\n") {
		if len([]rune(l)) > text.MaxLyricLine {
			t.Fatalf("lyrics line has %d runes, cap is %d", len([]rune(l)), text.MaxLyricLine)
		}
	}
}

func TestTERM09_CiderTextClean(t *testing.T) {
	backendtest.RunSuites(t, func(t *testing.T) backendtest.Harness {
		h, _, _ := openHarness(t)
		return h
	}, "TextClean", "TextBounds")
	h, d, _ := openHarness(t)
	d.SetHostile(true)
	tr := music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "1"}, Title: "a", Duration: time.Minute}
	d.SetPlaying(tr, time.Second, true)
	doc, err := h.Backend.Facets().Lyrics.Lyrics(context.Background(), tr)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Source != displayName || len(doc.Lines) != 3 {
		t.Fatalf("source %q, %d lines", doc.Source, len(doc.Lines))
	}
	for _, l := range doc.Lines {
		if !text.IsClean(l.Text) || utf8.RuneCountInString(l.Text) > text.MaxLyricLine || strings.Contains(l.Text, "\x1b") {
			t.Errorf("lyric line %q is not clean and capped", l.Text)
		}
	}
}
