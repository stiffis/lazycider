package httpx

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestSECFS02_ParseBaseTable(t *testing.T) {
	long := "http://h.example/" + strings.Repeat("a", 240)
	long = long[:257]
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"http://localhost:10767", "http://localhost:10767"},
		{"http://localhost:10767/", "http://localhost:10767"},
		{"https://cider.example", "https://cider.example"},
		{"http://127.0.0.1:10767", "http://127.0.0.1:10767"},
		{"http://[::1]:10767", "http://[::1]:10767"},
		{"http://127.0.0.1.nip.io", "http://127.0.0.1.nip.io"},
		{"http://localhost:10767@evil.example", ""},
		{"http://user:pw@localhost:10767", ""},
		{"http://h/#x", ""},
		{"http://h/#", ""},
		{"http://h/?a", ""},
		{"http://h/?", ""},
		{"http://h/p", ""},
		{"http://h//", ""},
		{"http://0.0.0.0", ""},
		{"http://0.0.0.0:10767", ""},
		{"http://[::]:10767", ""},
		{"ftp://h", ""},
		{"file:///etc/passwd", ""},
		{"localhost:10767", ""},
		{"http:opaque", ""},
		{"http://", ""},
		{"http://:10767", ""},
		{"http://h:", ""},
		{"http://h:0", ""},
		{"http://h:65536", ""},
		{"http://h:abc", ""},
		{"http://h /", ""},
		{"http://h\x7f", ""},
		{"http://h\x00", ""},
		{"", ""},
		{long, ""},
	} {
		u, err := ParseBase(tc.in)
		if tc.want == "" {
			var be *BaseError
			if err == nil || !errors.As(err, &be) || be.Reason == "" {
				t.Errorf("ParseBase(%q) = %v, %v; want a BaseError", tc.in, u, err)
				continue
			}
			if strings.Contains(err.Error(), "evil") || strings.Contains(err.Error(), "pw") {
				t.Errorf("ParseBase(%q) error leaks the input: %v", tc.in, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseBase(%q) failed: %v", tc.in, err)
			continue
		}
		if u.String() != tc.want || u.Path != "" || u.RawPath != "" {
			t.Errorf("ParseBase(%q) = %q (path %q), want %q", tc.in, u.String(), u.Path, tc.want)
		}
	}
}

func TestNET04_IsLoopbackHostDoesNoDNS(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost":        true,
		"LOCALHOST":        true,
		"127.0.0.1":        true,
		"127.1.2.3":        true,
		"::1":              true,
		"::ffff:127.0.0.1": true,
		"127.0.0.1.nip.io": false,
		"localhost.":       false,
		"localhost.evil":   false,
		"128.0.0.1":        false,
		"0.0.0.0":          false,
		"::":               false,
		"10.0.0.1":         false,
		"cider.test":       false,
		"":                 false,
	} {
		if got := IsLoopbackHost(host); got != want {
			t.Errorf("IsLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestNET04_JoinBuildsPathsWithoutConcatenation(t *testing.T) {
	base, err := ParseBase("http://localhost:10767")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ in, want, uri string }{
		{"/api/v1/playback/now-playing", "http://localhost:10767/api/v1/playback/now-playing", "/api/v1/playback/now-playing"},
		{"/api/v1/lyrics/" + url.PathEscape("a/b c"), "http://localhost:10767/api/v1/lyrics/a%2Fb%20c", "/api/v1/lyrics/a%2Fb%20c"},
		{"/x?a=1&b=2", "http://localhost:10767/x?a=1&b=2", "/x?a=1&b=2"},
		{"/x?a=%zz", "http://localhost:10767/x", "/x"},
		{"/../../etc", "http://localhost:10767/etc", "/etc"},
		{"", "http://localhost:10767/", "/"},
	} {
		u := Join(base, tc.in)
		if u.String() != tc.want || u.RequestURI() != tc.uri {
			t.Errorf("Join(%q) = %q (%q), want %q (%q)", tc.in, u.String(), u.RequestURI(), tc.want, tc.uri)
		}
		if u.Host != "localhost:10767" || u.User != nil {
			t.Errorf("Join(%q) changed the origin: %q", tc.in, u.String())
		}
	}
	if base.Path != "" {
		t.Fatal("Join mutated the base")
	}
}

func FuzzParseBase(f *testing.F) {
	for _, s := range []string{"http://localhost:10767", "https://h.example/", "http://u@h", "http://h/?a#b", "http://[::1]:1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		u, err := ParseBase(raw)
		if err != nil {
			return
		}
		if len(raw) > maxBaseLen || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.Path != "" {
			t.Fatalf("ParseBase(%q) accepted %#v", raw, u)
		}
		if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
			t.Fatalf("ParseBase(%q) accepted %q", raw, u.String())
		}
		if j := Join(u, "/api/v1/x"); j.Host != u.Host || j.Scheme != u.Scheme || j.User != nil {
			t.Fatalf("Join changed the origin of %q: %q", raw, j.String())
		}
	})
}
