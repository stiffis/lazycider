package cider

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/text"
)

func captureRequest(t *testing.T, c *Client) *http.Request {
	t.Helper()
	var got *http.Request
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		got = r
		return reply(200, `{}`), nil
	})
	if _, _, err := c.doGET("/api/v1/playback/active"); err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("no request was sent")
	}
	return got
}

func TestSECFS02_RejectedBaseFallsBackAndDropsTheToken(t *testing.T) {
	for _, raw := range []string{
		"http://localhost:10767@evil.example",
		"http://user:hunter2@evil.example",
		"http://h/#x",
		"http://h/?a",
		"http://h/p",
		"http://0.0.0.0:10767",
		"ftp://localhost",
		"http://" + strings.Repeat("a", 260),
	} {
		c := New(raw, "fake-token")
		w := c.Warning()
		if !strings.HasPrefix(w, "CIDER_API_BASE rejected: ") || strings.Contains(w, "evil") || strings.Contains(w, "hunter2") || !text.IsClean(w) {
			t.Errorf("New(%q) warning = %q", raw, w)
		}
		r := captureRequest(t, c)
		if r.URL.Host != "localhost:10767" || r.Header.Get("apptoken") != "" {
			t.Errorf("New(%q) sent %s with token %q", raw, r.URL, r.Header.Get("apptoken"))
		}
	}
}

func TestNET04_TokenNotSentOverPlainHTTPToARemoteHost(t *testing.T) {
	for _, raw := range []string{"http://cider.example:10767", "http://127.0.0.1.nip.io:10767", "http://192.168.1.20:10767"} {
		c := New(raw, "fake-token")
		host := strings.TrimPrefix(raw, "http://")
		if w := c.Warning(); w != "token not sent over plain http to "+host {
			t.Errorf("New(%q) warning = %q", raw, w)
		}
		if r := captureRequest(t, c); r.Header.Get("apptoken") != "" || r.URL.Host != host {
			t.Errorf("New(%q) sent the token to %s", raw, r.URL)
		}
	}
}

func TestNET04_TokenSentToLoopbackOrHTTPS(t *testing.T) {
	for _, raw := range []string{"", "http://localhost:10767/", "http://127.0.0.1:10767", "http://[::1]:10767", "https://cider.example"} {
		c := New(raw, " fake-token\n")
		if w := c.Warning(); w != "" {
			t.Errorf("New(%q) warning = %q", raw, w)
		}
		if r := captureRequest(t, c); r.Header.Get("apptoken") != "fake-token" {
			t.Errorf("New(%q) lost the token", raw)
		}
	}
}

func TestNET06_TokenOutsideVisibleASCIIIsRejected(t *testing.T) {
	for _, tok := range []string{"fake token", "fake\r\nX-Evil: 1", "tök", "a\x00b"} {
		c := New("http://localhost:10767", tok)
		if w := c.Warning(); !strings.HasPrefix(w, "CIDER_API_TOKEN rejected") || strings.Contains(w, tok) {
			t.Errorf("token %q: warning %q", tok, w)
		}
		r := captureRequest(t, c)
		if len(r.Header.Values("apptoken")) != 0 || r.Header.Get("X-Evil") != "" {
			t.Errorf("token %q reached the request headers", tok)
		}
	}
}

func TestNET04_RequestPathsAreJoinedToTheBase(t *testing.T) {
	c := New("http://localhost:10767", "")
	var paths []string
	c.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Host+" "+r.URL.RequestURI())
		return reply(200, `{"lyrics":""}`), nil
	})
	_, _ = c.LyricsDocument(context.Background(), "a/b?c#d")
	if len(paths) == 0 || paths[0] != "localhost:10767 /api/v1/lyrics/a%2Fb%3Fc%23d" {
		t.Fatalf("lyrics request = %v", paths)
	}
}
