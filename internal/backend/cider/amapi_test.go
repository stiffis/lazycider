package cider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/text"
)

func pagedClient(t *testing.T, serve func(n int, path string) string) (*Client, *atomic.Int32) {
	t.Helper()
	c := New("http://cider.test", "")
	var calls atomic.Int32
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		n := int(calls.Add(1))
		return reply(200, serve(n, runV3RequestedPath(t, r))), nil
	})
	return c, &calls
}

func requireProtocol(t *testing.T, err error, want string) {
	t.Helper()
	var be *backend.Error
	if !errors.As(err, &be) || be.Kind != backend.KindProtocol {
		t.Fatalf("err = %v, want a protocol *backend.Error", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to mention %q", err, want)
	}
}

func TestRES04_TypedDecodeCaps(t *testing.T) {
	t.Run("playback body capped at 64 KiB", func(t *testing.T) {
		c := New("http://cider.test", "")
		body := `{"status":"ok","is_playing":true,"pad":"` + strings.Repeat("x", maxPlaybackBody) + `"}`
		c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
		_, err := c.IsPlaying(context.Background())
		requireProtocol(t, err, "64 KiB")
	})
	t.Run("queue body capped at 2 MiB", func(t *testing.T) {
		c := New("http://cider.test", "")
		body := `[{"id":"1","attributes":{"name":"` + strings.Repeat("x", maxQueueBody) + `"}}]`
		c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
		_, _, err := c.QueueTracks(context.Background())
		requireProtocol(t, err, "2 MiB")
	})
	t.Run("queue under the cap decodes", func(t *testing.T) {
		c := New("http://cider.test", "")
		body := `[{"id":"1","attributes":{"name":"` + strings.Repeat("x", 1<<20) + `"}}]`
		c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
		q, _, err := c.QueueTracks(context.Background())
		if err != nil || len(q) != 1 || len([]rune(q[0].Title)) != text.MaxName {
			t.Fatalf("queue = %d rows, %v", len(q), err)
		}
	})
	t.Run("run-v3 page capped at 4 MiB", func(t *testing.T) {
		c, _ := pagedClient(t, func(int, string) string {
			return `{"data":{"data":[{"id":"p","attributes":{"name":"` + strings.Repeat("x", maxPageBody) + `"}}]}}`
		})
		_, err := c.ListLibraryPlaylists(context.Background())
		requireProtocol(t, err, "4 MiB")
	})
	t.Run("10000 rows across pages", func(t *testing.T) {
		row := `{"id":"i.1","type":"library-songs","attributes":{"name":"n"}}`
		rows := strings.TrimSuffix(strings.Repeat(row+",", 1000), ",")
		c, calls := pagedClient(t, func(n int, _ string) string {
			return fmt.Sprintf(`{"data":{"data":[%s],"next":"/v1/me/library/playlists/p/tracks?offset=%d"}}`, rows, n*1000)
		})
		_, err := c.ListPlaylistTracks(context.Background(), "p")
		requireProtocol(t, err, "more than 10000 rows")
		if got := calls.Load(); got != 11 {
			t.Fatalf("made %d requests, want the 11th page to trip the cap", got)
		}
	})
	t.Run("32 MiB across pages", func(t *testing.T) {
		pad := strings.Repeat("x", maxPageBody-200)
		c, calls := pagedClient(t, func(n int, _ string) string {
			return fmt.Sprintf(`{"data":{"data":[{"id":"i.%d","attributes":{"name":"%s"}}],"next":"/v1/me/library/playlists/p/tracks?offset=%d"}}`, n, pad, n)
		})
		_, err := c.ListPlaylistTracks(context.Background(), "p")
		requireProtocol(t, err, "32 MiB in total")
		if got := calls.Load(); got != 9 {
			t.Fatalf("made %d requests, want the 9th page to trip the 32 MiB cap", got)
		}
	})
	t.Run("only the attributes in use are kept", func(t *testing.T) {
		var p amPage
		err := decodeRunV3([]byte(`{"data":{"data":[{"id":"a","type":"songs","attributes":{"name":"N","isrc":"X","previews":[{"url":"https://p.test/a"}],"durationInMillis":"1200"}}],"next":"/v1/x"}}`), &p)
		if err != nil || len(p.rows) != 1 || p.nextPath() != "/v1/x" {
			t.Fatalf("page = %+v, %v", p, err)
		}
		if r := p.rows[0]; r.Attributes.Name != "N" || r.Attributes.Duration != 1200 {
			t.Fatalf("row = %+v", r)
		}
	})
}

func TestInvariantB11_PaginationStopsAt100Pages(t *testing.T) {
	c, calls := pagedClient(t, func(n int, _ string) string {
		return fmt.Sprintf(`{"data":{"data":[{"id":"i.%d","attributes":{"name":"n"}}],"next":"/v1/me/library/playlists/p/tracks?offset=%d"}}`, n, n)
	})
	_, err := c.ListPlaylistTracks(context.Background(), "p")
	requireProtocol(t, err, "more than 100 pages")
	if got := calls.Load(); got != maxPages {
		t.Fatalf("made %d requests, want exactly %d", got, maxPages)
	}
}

func TestInvariantB11_PaginationRejectsForeignNextPaths(t *testing.T) {
	for _, next := range []string{"https://evil.test/v1/x", "/api/v1/playback/next", "v1/relative"} {
		c, calls := pagedClient(t, func(int, string) string {
			return `{"data":{"data":[],"next":"` + next + `"}}`
		})
		_, err := c.ListLibraryPlaylists(context.Background())
		requireProtocol(t, err, "pagination path")
		if calls.Load() != 1 {
			t.Fatalf("%s: followed a foreign next path", next)
		}
	}
}

func TestInvariantB11_NextKeepsTheLimit(t *testing.T) {
	for _, tc := range []struct{ next, original, want string }{
		{"/v1/x?offset=100", "/v1/x?limit=100", "/v1/x?offset=100&limit=100"},
		{"/v1/x", "/v1/x?limit=25", "/v1/x?limit=25"},
		{"/v1/x?", "/v1/x?limit=25", "/v1/x?limit=25"},
		{"/v1/x?offset=5&limit=5", "/v1/x?limit=100", "/v1/x?offset=5&limit=5"},
		{"/v1/x?offset=5", "/v1/x", "/v1/x?offset=5"},
	} {
		if got := keepLimit(tc.next, tc.original); got != tc.want {
			t.Errorf("keepLimit(%q, %q) = %q, want %q", tc.next, tc.original, got, tc.want)
		}
	}
	var seen []string
	c, _ := pagedClient(t, func(n int, path string) string {
		seen = append(seen, path)
		if n == 1 {
			return `{"data":{"data":[],"next":"/v1/me/library/playlists?offset=100"}}`
		}
		return `{"data":{"data":[]}}`
	})
	if _, err := c.ListLibraryPlaylists(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[1] != "/v1/me/library/playlists?offset=100&limit=100" {
		t.Fatalf("paths = %q", seen)
	}
}

func TestInvariantB11_NextOnlyFromTheEnvelopeThatHeldTheRows(t *testing.T) {
	var p amPage
	if err := decodeRunV3([]byte(`{"data":{"data":[]},"next":"/v1/outer"}`), &p); err != nil || p.nextPath() != "" {
		t.Fatalf("nested envelope followed the outer next: %q, %v", p.nextPath(), err)
	}
	p = amPage{}
	if err := decodeRunV3([]byte(`{"data":[],"next":"/v1/outer"}`), &p); err != nil || p.nextPath() != "/v1/outer" {
		t.Fatalf("flat envelope lost its next: %q, %v", p.nextPath(), err)
	}
}

func TestFS08_PathSegmentsRejectDotsAndEscape(t *testing.T) {
	for _, bad := range []string{"", ".", "..", " .. ", "a\x00b", "a\nb", strings.Repeat("a", 257)} {
		if _, ok := segment(bad); ok {
			t.Errorf("segment(%q) accepted", bad)
		}
	}
	for in, want := range map[string]string{"p.1": "p.1", "a/b": "a%2Fb", "a?b#c": "a%3Fb%23c", "..a": "..a", "i.ÁB": "i.%C3%81B"} {
		if got, ok := segment(in); !ok || got != want {
			t.Errorf("segment(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	c := New("http://cider.test", "")
	calls := 0
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { calls++; return reply(200, `{}`), nil })
	if _, err := c.ListPlaylistTracks(context.Background(), ".."); err == nil {
		t.Error("a .. playlist id was accepted")
	}
	if _, err := c.SearchDetail(context.Background(), "albums", "."); err == nil {
		t.Error("a . album id was accepted")
	}
	if _, err := c.LyricsDocument(context.Background(), ".."); err == nil {
		t.Error("a .. track id was accepted")
	}
	if calls != 0 {
		t.Fatalf("rejected ids still made %d requests", calls)
	}
}

func TestNET12_PaginationStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, calls := pagedClient(t, func(n int, _ string) string {
		cancel()
		return fmt.Sprintf(`{"data":{"data":[],"next":"/v1/me/library/playlists?offset=%d"}}`, n)
	})
	_, err := c.ListLibraryPlaylists(ctx)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("calls = %d, err = %v; want a stop after the cancelled page", calls.Load(), err)
	}
}

func nested(depth int) string {
	return strings.Repeat(`{"a":[`, depth) + strings.Repeat(`]}`, depth)
}

func TestDeepNestingIsRejectedByEveryParser(t *testing.T) {
	const depth = 20000
	deep := nested(depth)
	for name, body := range map[string]string{
		"now-playing": `{"info":` + deep + `}`,
		"queue":       `[` + deep + `]`,
		"run-v3":      `{"data":{"data":[` + deep + `]}}`,
		"search":      `{"data":{"results":{"songs":` + deep + `}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := New("http://cider.test", "")
			c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
			var err error
			switch name {
			case "now-playing":
				_, err = c.NowPlaying(context.Background())
			case "queue":
				_, _, err = c.QueueTracks(context.Background())
			case "run-v3":
				_, err = c.ListLibraryPlaylists(context.Background())
			case "search":
				_, err = c.SearchAll(context.Background(), "q", 5)
			}
			if err == nil {
				t.Fatalf("a %d-deep body was accepted", depth)
			}
		})
	}
}
