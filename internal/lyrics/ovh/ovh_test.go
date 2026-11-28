package ovh

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/lyrics/lyricstest"
	"github.com/stiffis/lazycider/internal/music"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func newProvider(rt roundTrip) lyrics.Provider { return Descriptor().New(lyrics.Env{HTTP: rt}) }

func query() lyrics.Query {
	return lyrics.Query{Track: music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "i.LIB1"}, Title: "Song/One", Artist: "Art ist", Album: "Album"}}
}

func TestRequestPathEscapesArtistAndTitle(t *testing.T) {
	var got *http.Request
	p := newProvider(func(r *http.Request) (*http.Response, error) {
		got = r
		return reply(200, `{"lyrics":"[00:01.00]one\r\ntwo"}`), nil
	})
	doc, err := p.Lyrics(context.Background(), query())
	if err != nil || doc.Source != "lyrics.ovh" || doc.Text != "one\ntwo" || len(doc.Lines) != 0 {
		t.Fatalf("%+v %v", doc, err)
	}
	if got.URL.String() != "https://api.lyrics.ovh/v1/Art%20ist/Song%2FOne" {
		t.Fatalf("url %s", got.URL)
	}
	if got.Header.Get("apptoken") != "" || got.Header.Get("Authorization") != "" || !strings.HasPrefix(got.Header.Get("User-Agent"), "lazycider/") {
		t.Fatalf("headers %v", got.Header)
	}
	if p.Synced() || !p.Applicable(query()) {
		t.Fatal("ovh must be a plain, applicable provider")
	}
	q := query()
	q.Track.Title = ""
	if p.Applicable(q) {
		t.Fatal("applicable without a title")
	}
}

func TestMissesAndHostileBodies(t *testing.T) {
	body := `{"lyrics":""}`
	p := newProvider(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
	for _, b := range []string{`{"lyrics":""}`, `{"error":"No lyrics found"}`, `nope`} {
		body = b
		if _, err := p.Lyrics(context.Background(), query()); !errors.Is(err, music.ErrNoLyrics) {
			t.Errorf("%s: err = %v", b, err)
		}
	}
	body = `{"lyrics":"a\u001b]0;x\u0007‮\nb\u0000\u009b2J"}`
	p = newProvider(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
	doc, err := p.Lyrics(context.Background(), query())
	if err != nil {
		t.Fatal(err)
	}
	lyricstest.RequireClean(t, doc)
	p = newProvider(func(*http.Request) (*http.Response, error) { return reply(500, `{"lyrics":"x"}`), nil })
	if _, err := p.Lyrics(context.Background(), query()); err == nil {
		t.Error("a 500 was accepted")
	}
}

func TestINFO01_DeepNestingIsRejected(t *testing.T) {
	deep := strings.Repeat(`{"lyrics":`, 10000) + `"x"` + strings.Repeat("}", 10000)
	if got := parse([]byte(deep)); got != "" {
		t.Fatalf("deep nesting parsed to %q", got)
	}
}

func FuzzOVH(f *testing.F) {
	for _, s := range []string{`{"lyrics":"a\nb"}`, `{}`, `{"lyrics":"[00:01.00]‮"}`, `[`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		raw := parse(b)
		if len(raw) > len(b)*3+16 {
			t.Fatalf("parse grew %d bytes to %d", len(b), len(raw))
		}
		lyricstest.RequireClean(t, lyrics.Document(raw, "lyrics.ovh"))
	})
}
