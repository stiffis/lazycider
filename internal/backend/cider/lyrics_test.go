package cider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/music"
)

const ttmlBody = `<?xml version="1.0" encoding="UTF-8"?>
<tt xmlns="http://www.w3.org/ns/ttml"><body><div>
<p begin="1.5s" end="3s">First <span>line</span></p>
<p begin="00:01:02.250">Second<br/>part</p>
<p>untimed</p>
</div></body></tt>`

func lyricsAdapter(body string) *Adapter {
	c := New("http://cider.test", "")
	c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
	return NewAdapter(c, nil)
}

func TestNET07_CiderLyricsAcceptOnlyKnownForms(t *testing.T) {
	track := music.Track{Ref: music.ItemRef{Kind: music.KindSong, ID: "t1"}}
	for name, body := range map[string]string{
		"html":       "<html><body>502 Bad Gateway</body></html>",
		"plain":      "Not found, try again later",
		"xml-not-tt": `<?xml version="1.0"?><error>nope</error>`,
		"bracket":    "[not lyrics] at all",
		"ttx":        "<ttx>no</ttx>",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := lyricsAdapter(body).Lyrics(context.Background(), track)
			if !errors.Is(err, music.ErrNoLyrics) {
				t.Fatalf("a %s body gave err %v, want ErrNoLyrics", name, err)
			}
		})
	}
	for name, tc := range map[string]struct {
		body  string
		lines int
		text  string
	}{
		"json": {`{"lyrics":"[00:01.00]one\n[00:02.00]two"}`, 2, "one\ntwo"},
		"lrc":  {"[ar:Someone]\n[00:01.00]one\n[00:02.50]two", 2, "one\ntwo"},
		"ttml": {ttmlBody, 2, "First line\nSecond part\nuntimed"},
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := lyricsAdapter(tc.body).Lyrics(context.Background(), track)
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Lines) != tc.lines || doc.Text != tc.text || doc.Source != "Cider" {
				t.Fatalf("%s: lines %d text %q source %q", name, len(doc.Lines), doc.Text, doc.Source)
			}
		})
	}
}

func TestNET07_TTMLTimesBecomeLRCStamps(t *testing.T) {
	doc := music.ParseLyrics(parseLyricsText([]byte(ttmlBody)), "Cider")
	if len(doc.Lines) != 2 || doc.Lines[0].StartMS != 1500 || doc.Lines[1].StartMS != 62250 {
		t.Fatalf("ttml lines = %+v", doc.Lines)
	}
	for _, bad := range []string{"", "-1s", "x", "1:2:3:4", "99999999s", "60:00:00"} {
		if s, ok := ttmlStamp(bad); ok {
			t.Errorf("ttmlStamp(%q) = %q, want rejected", bad, s)
		}
	}
}

func TestNET07_TTMLInsideJSONIsConverted(t *testing.T) {
	got := parseLyricsText([]byte(`{"lyrics":` + strings.ReplaceAll(strings.ReplaceAll(`"`+ttmlBody+`"`, "\n", `\n`), `"UTF-8"`, `\"UTF-8\"`) + `}`))
	if strings.Contains(got, "<") {
		t.Fatalf("ttml markup reached the lyrics: %q", got)
	}
}
