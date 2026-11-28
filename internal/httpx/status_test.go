package httpx

import (
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/secret"
	"github.com/stiffis/lazycider/internal/text"
)

func TestNET03_StatusErrorSnippetIsCleanRedactedAndBounded(t *testing.T) {
	tok, err := secret.New("SENTINEL-httpx-77aa")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"unauthorized", 401, "Apptoken: SENTINEL-httpx-77aa", ""},
		{"forbidden", 403, "anything", ""},
		{"echo", 500, "Apptoken: SENTINEL-httpx-77aa\r\n", "Apptoken: [redacted]"},
		{"split", 502, "SENTINEL-\x00httpx-​77aa", "[redacted]"},
		{"hostile", 500, "\x1b]52;c;SGVsbG8=\x07boom‮", "]52;c;SGVsbG8=boom"},
		{"long", 500, strings.Repeat("a", 500), strings.Repeat("a", MaxSnippet)},
		{"noisy", 500, strings.Repeat("\x01", snippetRead-5) + "SENTINEL-httpx-77aa", ""},
		{"empty", 404, "", ""},
	} {
		e := NewStatusError(tc.status, strings.NewReader(tc.body), tok)
		if e.Status != tc.status || e.Snippet != tc.want {
			t.Errorf("%s: %+v, want snippet %q", tc.name, e, tc.want)
		}
		if strings.Contains(e.Error(), "SENTINEL") || !text.IsClean(e.Snippet) || len(e.Snippet) > MaxSnippet {
			t.Errorf("%s: unsafe snippet %q", tc.name, e.Snippet)
		}
	}
	if e := NewStatusError(500, nil); e.Snippet != "" || e.Error() != "http 500" {
		t.Fatalf("nil body: %+v", e)
	}
}
