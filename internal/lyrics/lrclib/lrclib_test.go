package lrclib

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/lyrics"
	"github.com/stiffis/lazycider/internal/lyrics/lyricstest"
	"github.com/stiffis/lazycider/internal/music"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func newProvider(t *testing.T, rt roundTrip) lyrics.Provider {
	t.Helper()
	return Descriptor().New(lyrics.Env{HTTP: rt, UserAgent: "lazycider/test (+https://github.com/stiffis/lazycider)"})
}

func query() lyrics.Query {
	return lyrics.Query{Track: music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "1440857781"}, Title: "Song & Name", Artist: "Artist/One", Album: "Album"}}
}

func TestRequestCarriesOnlyTheLookupFields(t *testing.T) {
	var got *http.Request
	p := newProvider(t, func(r *http.Request) (*http.Response, error) {
		got = r
		return reply(200, `{"syncedLyrics":"[00:01.00]one\n[00:02.00]two","plainLyrics":"one\ntwo"}`), nil
	})
	doc, err := p.Lyrics(context.Background(), query())
	if err != nil || doc.Source != "LRCLIB" || len(doc.Lines) != 2 {
		t.Fatalf("%+v %v", doc, err)
	}
	if got.URL.Scheme != "https" || got.URL.Host != Host || got.URL.Path != "/api/get" {
		t.Fatalf("url %s", got.URL)
	}
	q := got.URL.Query()
	if q.Get("track_name") != "Song & Name" || q.Get("artist_name") != "Artist/One" || q.Get("album_name") != "Album" || q.Has("duration") || len(q) != 3 {
		t.Fatalf("query %v", q)
	}
	if strings.Contains(got.URL.String(), "1440857781") {
		t.Fatal("the backend track id was sent to LRCLIB")
	}
	for _, h := range []string{"apptoken", "apitoken", "Authorization", "Cookie"} {
		if got.Header.Get(h) != "" {
			t.Errorf("header %s was sent", h)
		}
	}
	if got.Header.Get("User-Agent") != "lazycider/test (+https://github.com/stiffis/lazycider)" {
		t.Errorf("user agent %q", got.Header.Get("User-Agent"))
	}
}

func TestDurationIsSentRoundedWhenKnown(t *testing.T) {
	q := query()
	q.Track.Album = ""
	q.Duration = 213500 * time.Millisecond
	u := requestURL(q)
	if !strings.Contains(u, "duration=214") || strings.Contains(u, "album_name") {
		t.Fatalf("url %s", u)
	}
}

func TestPlainLyricsLoseTheirStampsAndMissesAreErrors(t *testing.T) {
	body := `{"plainLyrics":"[00:01.00]one\ntwo"}`
	p := newProvider(t, func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
	doc, err := p.Lyrics(context.Background(), query())
	if err != nil || doc.Text != "one\ntwo" || len(doc.Lines) != 0 {
		t.Fatalf("%+v %v", doc, err)
	}
	for _, b := range []string{`{}`, `{"plainLyrics":"  "}`, `not json`, `[]`} {
		p = newProvider(t, func(*http.Request) (*http.Response, error) { return reply(200, b), nil })
		if _, err := p.Lyrics(context.Background(), query()); !errors.Is(err, music.ErrNoLyrics) {
			t.Errorf("%s: err = %v", b, err)
		}
	}
	p = newProvider(t, func(*http.Request) (*http.Response, error) { return reply(404, `{"syncedLyrics":"[00:01.00]x"}`), nil })
	if _, err := p.Lyrics(context.Background(), query()); err == nil {
		t.Error("a 404 was accepted")
	}
}

func TestHostileLyricsAreCleaned(t *testing.T) {
	body := `{"syncedLyrics":"[00:01.00]a \u001b]52;c;SGVsbG8=\u0007‮\n[00:02.00]\u001b[2Jb\u0000"}`
	p := newProvider(t, func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
	doc, err := p.Lyrics(context.Background(), query())
	if err != nil {
		t.Fatal(err)
	}
	lyricstest.RequireClean(t, doc)
}

func TestBodyIsCappedAndRedirectsStayOnTheHost(t *testing.T) {
	big := `{"plainLyrics":"` + strings.Repeat("a", lyrics.MaxBody) + `"}`
	p := newProvider(t, func(*http.Request) (*http.Response, error) { return reply(200, big), nil })
	if _, err := p.Lyrics(context.Background(), query()); err == nil || errors.Is(err, music.ErrNoLyrics) {
		t.Fatalf("an oversized body was read: %v", err)
	}
	hops := 0
	p = newProvider(t, func(r *http.Request) (*http.Response, error) {
		hops++
		if r.URL.Host != Host {
			t.Errorf("followed a redirect to %s", r.URL.Host)
		}
		resp := reply(302, "")
		resp.Header.Set("Location", "https://evil.example/api/get")
		return resp, nil
	})
	if _, err := p.Lyrics(context.Background(), query()); err == nil || hops != 1 {
		t.Fatalf("redirect: hops %d err %v", hops, err)
	}
}

func TestINFO01_DeepNestingIsRejected(t *testing.T) {
	deep := strings.Repeat(`{"plainLyrics":`, 10000) + `"x"` + strings.Repeat("}", 10000)
	if got := parse([]byte(deep)); got != "" {
		t.Fatalf("deep nesting parsed to %q", got)
	}
	deep = `{"x":` + strings.Repeat("[", 10000) + strings.Repeat("]", 10000) + `}`
	if got := parse([]byte(deep)); got != "" {
		t.Fatalf("deep array parsed to %q", got)
	}
}

func FuzzLRCLIB(f *testing.F) {
	for _, s := range []string{`{"syncedLyrics":"[00:01.00]a"}`, `{"plainLyrics":"a\nb"}`, `{}`, `[`, `{"plainLyrics":"[99:99.999]‮"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		raw := parse(b)
		if len(raw) > len(b)*3+16 {
			t.Fatalf("parse grew %d bytes to %d", len(b), len(raw))
		}
		lyricstest.RequireClean(t, lyrics.Document(raw, "LRCLIB"))
	})
}
