package cider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/backend/backendtest"
	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/text"
)

func echoing(status int, body func(r *http.Request) string) *Client {
	c := New("http://localhost:10767", backendtest.Sentinel)
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) { return reply(status, body(r)), nil })
	c.tr.settle, c.tr.retryGap = 0, 0
	return c
}

func headerDump(r *http.Request) string {
	var b strings.Builder
	_ = r.Header.Write(&b)
	return b.String()
}

func requireTyped(t *testing.T, err error, kind backend.ErrKind) *backend.Error {
	t.Helper()
	var be *backend.Error
	if !errors.As(err, &be) {
		t.Fatalf("%T %v is not a *backend.Error", err, err)
	}
	if be.Kind != kind {
		t.Fatalf("kind = %d, want %d (%v)", be.Kind, kind, err)
	}
	if !text.IsClean(be.Reason) || len(be.Reason) > text.MaxReason {
		t.Fatalf("reason is not bounded and clean: %q", be.Reason)
	}
	return be
}

func TestNET03_TokenEchoNeverShown(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   func(*http.Request) string
	}{
		{401, headerDump},
		{403, headerDump},
		{500, headerDump},
		{502, func(*http.Request) string { return "proxy saw apptoken=" + backendtest.Sentinel }},
		{500, func(*http.Request) string { return "SENTINEL\x01-kit\u200b-5d2e91" }},
		{500, func(*http.Request) string {
			return strings.Repeat("\x01", 64<<10-10) + backendtest.Sentinel + strings.Repeat("x", 300)
		}},
	} {
		c := echoing(tc.status, tc.body)
		calls := map[string]func() error{
			"get":    func() error { _, err := c.NowPlaying(context.Background()); return err },
			"post":   func() error { return c.PlayPause(context.Background()) },
			"run-v3": func() error { _, err := c.ListLibraryPlaylists(context.Background()); return err },
			"legacy": func() error { _, _, err := c.doGET("/api/v1/playback/active"); return err },
		}
		for name, call := range calls {
			err := call()
			if err == nil {
				t.Fatalf("%d %s: no error", tc.status, name)
			}
			if strings.Contains(err.Error(), backendtest.Sentinel) || strings.Contains(err.Error(), "kit-5d2e91") {
				t.Errorf("%d %s: the error shows the token: %q", tc.status, name, err.Error())
			}
			be := requireTyped(t, err, kindForStatus(tc.status))
			if (tc.status == 401 || tc.status == 403) && (be.Reason != "" || !errors.Is(err, backend.ErrUnauthorized)) {
				t.Errorf("%d %s: reason %q, unauthorized=%v", tc.status, name, be.Reason, errors.Is(err, backend.ErrUnauthorized))
			}
			var se *httpx.StatusError
			if !errors.As(err, &se) || len(se.Snippet) > httpx.MaxSnippet {
				t.Errorf("%d %s: status error %+v", tc.status, name, se)
			}
		}
	}
}

func TestTERM07_ErrorBodiesAreCappedAndCleanedOnce(t *testing.T) {
	huge := strings.Repeat("\x1b]52;c;SGVsbG8=\x07boom \n", 512<<10/24)
	c := echoing(500, func(*http.Request) string { return "HX-ERROR " + huge })
	_, err := c.ListLibraryPlaylists(context.Background())
	if err == nil {
		t.Fatal("a 500 returned no error")
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, "amapi/run-v3 status 500: HX-ERROR ]52;c;SGVsbG8=boom") || len(msg) > 64+httpx.MaxSnippet || !text.IsClean(msg) {
		t.Fatalf("message = %q (%d bytes)", msg, len(msg))
	}
	requireTyped(t, err, backend.KindUnknown)
	c = echoing(500, func(*http.Request) string { return huge })
	if err := c.PlayPause(context.Background()); err == nil || !strings.HasPrefix(err.Error(), "http 500: ]52;c;") || len(err.Error()) > 64+httpx.MaxSnippet {
		t.Fatalf("POST message = %v", err)
	}
}

func TestNET03_StatusCodesMapToKinds(t *testing.T) {
	for status, kind := range map[int]backend.ErrKind{
		401: backend.KindAuth, 403: backend.KindAuth, 404: backend.KindNotFound, 408: backend.KindTimeout,
		429: backend.KindRateLimited, 500: backend.KindUnknown, 503: backend.KindBusy, 504: backend.KindTimeout,
	} {
		c := echoing(status, func(*http.Request) string { return "{}" })
		_, _, err := c.QueueTracks(context.Background())
		requireTyped(t, err, kind)
	}
	c := New("http://localhost:10767", "")
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") })
	_, err := c.NowPlaying(context.Background())
	if be := requireTyped(t, err, backend.KindUnreachable); !strings.Contains(be.Reason, "connection refused") || !errors.Is(err, backend.ErrDisconnected) {
		t.Fatalf("unreachable error = %v", err)
	}
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	_, err = c.NowPlaying(context.Background())
	requireTyped(t, err, backend.KindTimeout)
	c = echoing(200, func(*http.Request) string { return "not json" })
	requireTyped(t, c.PlayPause(context.Background()), backend.KindProtocol)
	_, err = c.ListLibraryPlaylists(context.Background())
	requireTyped(t, err, backend.KindProtocol)
	_, err = c.IsPlaying(context.Background())
	requireTyped(t, err, backend.KindProtocol)
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.NowPlaying(dead)
	if requireTyped(t, err, backend.KindTimeout); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled call lost its cause: %v", err)
	}
}

func TestNET03_AdapterErrorsAreTyped(t *testing.T) {
	h, _, a := openHarness(t)
	f := h.Backend.Facets()
	if _, err := f.Library.Tracks(context.Background(), musicPlaylist("p.one"), "bogus"); err == nil {
		t.Fatal("a foreign page token was accepted")
	} else {
		requireTyped(t, err, backend.KindProtocol)
	}
	if _, err := a.c.ListPlaylistTracks(context.Background(), " "); err == nil {
		t.Fatal("an empty playlist id was accepted")
	} else {
		requireTyped(t, err, backend.KindUnsupported)
	}
}

func musicPlaylist(id string) music.ItemRef {
	return music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: id}
}
