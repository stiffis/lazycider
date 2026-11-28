package cider

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	parseNowPlaying byte = iota
	parseQueue
	parseRunV3Page
	parseSearch
	parseLyrics
	parserCount
)

func requireCleanField(t *testing.T, where, s string, maxRunes int) {
	t.Helper()
	if !text.IsClean(s) {
		t.Fatalf("%s is not clean: %q", where, s)
	}
	if n := utf8.RuneCountInString(s); n > maxRunes {
		t.Fatalf("%s is %d runes, cap %d", where, n, maxRunes)
	}
}

func requireCleanTracks(t *testing.T, ts []music.LegacyTrack) {
	t.Helper()
	for _, tr := range ts {
		for where, s := range map[string]string{"title": tr.Title, "artist": tr.Artist, "album": tr.Album} {
			requireCleanField(t, where, s, text.MaxName)
		}
		if tr.ID != "" && !validID(tr.ID) {
			t.Fatalf("id %q is not valid", tr.ID)
		}
		if tr.URL != "" && cleanURL(tr.URL) != tr.URL {
			t.Fatalf("url %q is not clean", tr.URL)
		}
	}
}

func runParser(t *testing.T, kind byte, body []byte) {
	switch kind % parserCount {
	case parseNowPlaying:
		var resp nowPlayingResponse
		if playbackDecoder("/api/v1/playback/now-playing", &resp)(body) != nil {
			return
		}
		np := nowPlayingFrom(&resp)
		for where, s := range map[string]string{"track": np.Track, "artist": np.Artist, "album": np.Album} {
			requireCleanField(t, where, s, text.MaxName)
		}
		if np.ArtworkURL != "" && cleanURL(np.ArtworkURL) != np.ArtworkURL {
			t.Fatalf("artwork %q is not clean", np.ArtworkURL)
		}
	case parseQueue:
		rows, err := decodeQueue(body)
		if err != nil {
			return
		}
		ts, current := queueTracksFrom(rows)
		if current < -1 || current >= max(len(ts), 1) {
			t.Fatalf("current %d out of range for %d rows", current, len(ts))
		}
		requireCleanTracks(t, ts)
	case parseRunV3Page:
		var p amPage
		if decodeRunV3(body, &p) != nil {
			return
		}
		requireCleanTracks(t, appendTracks(nil, p.rows, "songs"))
	case parseSearch:
		var s amSearch
		if decodeRunV3(body, &s) != nil {
			return
		}
		for _, key := range []string{"library-songs", "songs", "artists", "albums", "playlists"} {
			for _, r := range appendSearchBucket(nil, map[string]struct{}{}, s.bucket(key), key) {
				requireCleanField(t, key+".title", r.Title, text.MaxName)
				requireCleanField(t, key+".artist", r.Artist, text.MaxName)
				requireCleanField(t, key+".album", r.Album, text.MaxName)
			}
		}
	case parseLyrics:
		doc := cleanLyricsText(parseLyricsText(body))
		if n := utf8.RuneCountInString(doc); n > text.MaxLyricsDoc {
			t.Fatalf("lyrics are %d runes, cap %d", n, text.MaxLyricsDoc)
		}
		for _, line := range strings.Split(doc, "\n") {
			requireCleanField(t, "lyrics line", line, text.MaxLyricLine)
		}
	}
}

func FuzzCiderParsers(f *testing.F) {
	seeds := []struct {
		kind byte
		body string
	}{
		{parseNowPlaying, `{"status":"ok","info":{"name":"N\u001b[2J","artistName":"A","playParams":{"id":"i.1"},"artwork":{"url":"https://a.test/{w}x{h}.{f}"},"durationInMillis":1000}}`},
		{parseNowPlaying, `{"info":null}`},
		{parseQueue, `[{"id":"1","attributes":{"name":"T","durationInMillis":"12","playParams":{"id":"i.2"}},"_state":{"current":2}}]`},
		{parseQueue, `[{"_state":{"current":"current"},"attributes":{"name":"‮X"}},7,"x"]`},
		{parseRunV3Page, `{"data":{"data":[{"id":"i.1","type":"library-songs","attributes":{"name":"One","url":"https://m.test/x"}}],"next":"/v1/x"}}`},
		{parseRunV3Page, `{"data":[{"id":5,"attributes":{"name":["x"]}}]}`},
		{parseSearch, `{"data":{"results":{"songs":{"data":[{"id":"s","attributes":{"name":"S","artistName":"\u0000A"}}]},"albums":{"data":"x"}}}}`},
		{parseLyrics, `{"lyrics":"[00:01.00]one\n[00:02.00]two"}`},
		{parseLyrics, `[00:01.00]plain lrc`},
		{parseLyrics, `<tt xmlns="http://www.w3.org/ns/ttml"><body><p begin="1.5s">one <span>two</span></p></body></tt>`},
		{parseLyrics, `<html>error</html>`},
	}
	for _, s := range seeds {
		f.Add(s.kind, []byte(s.body))
	}
	f.Fuzz(func(t *testing.T, kind byte, body []byte) {
		if len(body) > maxPageBody {
			return
		}
		runParser(t, kind, body)
	})
}
