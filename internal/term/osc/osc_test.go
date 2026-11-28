package osc

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func payload(t *testing.T, s string) string {
	t.Helper()
	const pre = "\x1b]52;c;"
	if !strings.HasPrefix(s, pre) || !strings.HasSuffix(s, st) {
		t.Fatalf("not an OSC 52 write: %q", s)
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(s, pre), st))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTERM11_OSC52Capped(t *testing.T) {
	got := payload(t, Clipboard(strings.Repeat("ñ", 10000)))
	if len(got) > MaxClipboard || !utf8.ValidString(got) {
		t.Fatalf("payload is %d bytes, valid %v", len(got), utf8.ValidString(got))
	}
	if got := payload(t, Clipboard("a\x1b]52;c;?\x07b‮c\u009b")); strings.ContainsAny(got, "\x1b\a‮\u009b") {
		t.Fatalf("payload not sanitized: %q", got)
	}
	for _, s := range []string{"?", "x", strings.Repeat("?", 50)} {
		out := Clipboard(s)
		if strings.HasPrefix(out, "\x1b]52;c;?") {
			t.Fatalf("%q produced a clipboard read query", s)
		}
	}
	if Clipboard("\x1b\x07") != "" {
		t.Fatal("an empty clean payload still wrote OSC 52")
	}
}

func TestTERM11_TitleClean(t *testing.T) {
	got := Title("Song\a\x1b]0;evil\x07 — Artist‮" + strings.Repeat("x", 500))
	body := strings.TrimSuffix(strings.TrimPrefix(got, "\x1b]2;"), st)
	if strings.ContainsAny(body, "\x1b\a‮") {
		t.Fatalf("title not clean: %q", body)
	}
	if n := utf8.RuneCountInString(body); n > MaxTitle {
		t.Fatalf("title has %d runes", n)
	}
}

func TestTERM11_HyperlinkHTTPSOnly(t *testing.T) {
	for _, raw := range []string{"http://music.apple.com/x", "file:///etc/passwd", "javascript:alert(1)", "https://user:pw@music.apple.com/"} {
		u, _ := url.Parse(raw)
		if got := Hyperlink(u, "a", "label"); got != "label" {
			t.Errorf("%s linked: %q", raw, got)
		}
	}
	u := &url.URL{Scheme: "https", Host: "music.apple.com", Path: "/al bum", RawQuery: "i=1\x1b]8;;x\x07"}
	got := Hyperlink(u, "id;1:\x1b\x07\u009bok", "Al\x1bbum")
	if strings.Count(got, "\x1b") != 4 || strings.Contains(got, "\a") {
		t.Fatalf("injected escapes: %q", got)
	}
	if !strings.HasPrefix(got, "\x1b]8;id=id1ok;https://music.apple.com/al%20bum?i=1%1B]8;;x%07"+st) {
		t.Fatalf("link = %q", got)
	}
	if !strings.Contains(got, st+"Album\x1b]8;;"+st) {
		t.Fatalf("label = %q", got)
	}
}
