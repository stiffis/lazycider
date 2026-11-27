package httpx

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/secret"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func ok(r *http.Request) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}")), Request: r}
}

func withDefaultTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = old })
}

func TestINFO01_NewClientRequiresTimeout(t *testing.T) {
	for _, d := range []time.Duration{0, -time.Second} {
		if c, err := NewClient(Opts{Timeout: d}); !errors.Is(err, ErrNoTimeout) || c != nil {
			t.Fatalf("NewClient(%v) = %v, %v", d, c, err)
		}
	}
	c, err := NewClient(Opts{Timeout: time.Second})
	if err != nil || c.Timeout != time.Second {
		t.Fatalf("NewClient = %v, %v", c, err)
	}
}

func TestNewClientKeepsAGuardTransportUnchanged(t *testing.T) {
	calls := 0
	withDefaultTransport(t, roundTripFunc(func(r *http.Request) (*http.Response, error) { calls++; return ok(r), nil }))
	c, err := NewClient(Opts{Timeout: time.Second, NoProxy: true, DialTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if c.Transport != nil {
		t.Fatalf("a guard transport was replaced by %T", c.Transport)
	}
	resp, err := c.Get("http://cider.test/x")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if calls != 1 {
		t.Fatalf("guard saw %d requests", calls)
	}
}

func TestNewClientClonesAndTunesTheDefaultTransport(t *testing.T) {
	def := &http.Transport{Proxy: http.ProxyFromEnvironment}
	withDefaultTransport(t, def)
	pool := x509.NewCertPool()
	c, err := NewClient(Opts{Timeout: time.Second, NoProxy: true, DialTimeout: time.Second, RootCAs: pool})
	if err != nil {
		t.Fatal(err)
	}
	tr, isTransport := c.Transport.(*http.Transport)
	if !isTransport || tr == def {
		t.Fatalf("transport = %T (shared %v)", c.Transport, tr == def)
	}
	if tr.Proxy != nil || def.Proxy == nil || tr.DialContext == nil {
		t.Fatal("NoProxy or DialTimeout not applied to the clone only")
	}
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.RootCAs != pool || tr.TLSClientConfig.MinVersion != tls.VersionTLS12 || tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("TLS config = %#v", tr.TLSClientConfig)
	}
}

func TestNewClientUsesAnExplicitTransport(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return ok(r), nil })
	c, err := NewClient(Opts{Timeout: time.Second, Transport: rt})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Get("http://cider.test/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestHTTPSOnlyRefusesPlainHTTP(t *testing.T) {
	calls := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path == "/redirect" {
			resp := ok(r)
			resp.StatusCode = http.StatusFound
			resp.Header.Set("Location", "http://h.example/plain")
			return resp, nil
		}
		return ok(r), nil
	})
	c, err := NewClient(Opts{Timeout: time.Second, Transport: rt, HTTPSOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get("http://h.example/x"); err == nil || calls != 0 {
		t.Fatalf("plain http request went out: %v, calls=%d", err, calls)
	}
	if _, err := c.Get("https://h.example/redirect"); err == nil || calls != 1 {
		t.Fatalf("redirect to plain http followed: %v, calls=%d", err, calls)
	}
	resp, err := c.Get("https://h.example/x")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func request(t *testing.T, raw string) *http.Request {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Request{URL: u, Header: make(http.Header)}
}

func TestNET06_AuthorizeOnlyOnTheBoundOrigin(t *testing.T) {
	tok, err := secret.New("SENTINEL-7f3a9c")
	if err != nil {
		t.Fatal(err)
	}
	base, _ := ParseBase("http://localhost:10767")
	a := Auth{Header: "apptoken", Cred: secret.Bound{Origin: secret.Origin(base), Value: tok}}
	for raw, want := range map[string]bool{
		"http://localhost:10767/api/v1/x":   true,
		"http://LOCALHOST:10767/api":        true,
		"http://localhost:10768/api":        false,
		"https://localhost:10767/api":       false,
		"http://127.0.0.1:10767/api":        false,
		"http://evil.example/api":           false,
		"http://localhost:10767@evil.test/": false,
	} {
		req := request(t, raw)
		if got := Authorize(req, a); got != want || (req.Header.Get("apptoken") != "") != want {
			t.Errorf("Authorize(%q) = %v, header %q", raw, got, req.Header.Get("apptoken"))
		}
	}
	for _, bad := range []Auth{
		{Header: "", Cred: a.Cred},
		{Header: "apptoken", Cred: secret.Bound{Origin: a.Cred.Origin}},
		{Header: "apptoken", Cred: secret.Bound{Value: tok}},
	} {
		req := request(t, "http://localhost:10767/x")
		if Authorize(req, bad) || len(req.Header) != 0 {
			t.Errorf("Authorize(%+v) set a header", bad)
		}
	}
	if Authorize(nil, a) {
		t.Fatal("nil request authorized")
	}
}

func TestSameOriginRedirect(t *testing.T) {
	first := request(t, "https://cider.test/start")
	for raw, allowed := range map[string]bool{
		"https://cider.test/result":     true,
		"https://cider.test:443/result": true,
		"http://cider.test/result":      false,
		"https://other.test/result":     false,
		"https://cider.test:8443/x":     false,
	} {
		err := SameOriginRedirect(request(t, raw), []*http.Request{first})
		if (err == nil) != allowed {
			t.Errorf("redirect to %s: %v", raw, err)
		}
	}
	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = first
	}
	if SameOriginRedirect(request(t, "https://cider.test/x"), via) == nil {
		t.Fatal("unbounded redirects")
	}
}

func TestHostAllowlist(t *testing.T) {
	check := HostAllowlist([]string{"LRCLIB.net"}, 3)
	first := request(t, "https://lrclib.net/a")
	if err := check(request(t, "https://lrclib.net/b"), []*http.Request{first}); err != nil {
		t.Fatal(err)
	}
	if check(request(t, "https://evil.example/b"), []*http.Request{first}) == nil {
		t.Fatal("redirect left the allowlist")
	}
	if check(request(t, "https://lrclib.net/b"), []*http.Request{first, first, first}) == nil {
		t.Fatal("hop limit ignored")
	}
}

func TestINFO01_ReadCappedBounds(t *testing.T) {
	if _, err := ReadCapped(strings.NewReader(strings.Repeat("x", 11)), 10); err == nil {
		t.Fatal("oversized body accepted")
	}
	b, err := ReadCapped(strings.NewReader(strings.Repeat("x", 10)), 10)
	if err != nil || len(b) != 10 {
		t.Fatalf("exact-size body: %d, %v", len(b), err)
	}
	var v map[string]int
	if err := DecodeCapped(strings.NewReader(`{"a":1}`), 64, &v); err != nil || v["a"] != 1 {
		t.Fatalf("DecodeCapped = %v, %v", v, err)
	}
	if err := DecodeCapped(strings.NewReader(`{"a":1}`), 3, &v); err == nil {
		t.Fatal("DecodeCapped ignored the cap")
	}
}

func TestINFO01_DecodeCappedSurvivesDeepNesting(t *testing.T) {
	deep := strings.Repeat("[", 10000) + strings.Repeat("]", 10000)
	var v any
	_ = DecodeCapped(strings.NewReader(deep), 1<<20, &v)
	deeper := strings.Repeat(`{"a":`, 10001) + "1" + strings.Repeat("}", 10001)
	if err := DecodeCapped(strings.NewReader(deeper), 1<<20, &v); err == nil {
		t.Fatal("nesting beyond the decoder limit was accepted")
	}
}

func TestStatusError(t *testing.T) {
	if got := (&StatusError{Status: 401}).Error(); got != "http 401" {
		t.Fatal(got)
	}
	if got := (&StatusError{Status: 500, Snippet: "boom"}).Error(); got != "http 500: boom" {
		t.Fatal(got)
	}
}

func TestUserAgent(t *testing.T) {
	for in, want := range map[string]string{
		"v1.2.3":     "lazycider/v1.2.3 (+https://github.com/stiffis/lazycider)",
		"bad\r\nX:1": "lazycider/dev (+https://github.com/stiffis/lazycider)",
	} {
		if got := UserAgent(in); got != want {
			t.Errorf("UserAgent(%q) = %q", in, got)
		}
	}
	if got := UserAgent(""); !strings.HasPrefix(got, "lazycider/") || strings.ContainsAny(got, "\r\n") {
		t.Fatalf("UserAgent() = %q", got)
	}
}
