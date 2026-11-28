package kitty

import (
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	reservedBase  = 0x4c4300
	reservedLimit = 0x4c4400
)

func graphics(s string) []string {
	var out []string
	for {
		i := strings.Index(s, "\x1b_G")
		if i < 0 {
			return out
		}
		s = s[i+3:]
		j := strings.Index(s, "\x1b\\")
		if j < 0 {
			return append(out, s)
		}
		out = append(out, s[:j])
		s = s[j+2:]
	}
}

func keys(seq string) map[string]string {
	head, _, _ := strings.Cut(seq, ";")
	out := map[string]string{}
	for _, kv := range strings.Split(head, ",") {
		k, v, _ := strings.Cut(kv, "=")
		out[k] = v
	}
	return out
}

func checkEscapes(t *testing.T, out string) int {
	t.Helper()
	n := 0
	for _, seq := range graphics(out) {
		kv := keys(seq)
		if tr, ok := kv["t"]; ok && tr != "d" {
			t.Fatalf("transmission medium t=%s in %q", tr, seq)
		}
		if len(kv) == 1 {
			if _, ok := kv["m"]; ok {
				continue
			}
		}
		n++
		if kv["q"] != "2" {
			t.Fatalf("escape without q=2: %q", seq)
		}
		if kv["a"] == "T" && kv["t"] != "d" {
			t.Fatalf("transfer without t=d: %q", seq)
		}
		id, err := strconv.Atoi(kv["i"])
		if err != nil || id < reservedBase || id >= reservedLimit {
			t.Fatalf("id %q outside the reserved range in %q", kv["i"], seq)
		}
	}
	return n
}

func TestREQ07FS_InlineTransmitsDirectlyWithReservedIDs(t *testing.T) {
	payload := strings.Repeat("QUJD", 3000)
	for _, id := range []int{CoverImageID, PlaylistImageID} {
		out := Inline(payload, id, 10, 5, true)
		if n := checkEscapes(t, out); n != 1 {
			t.Fatalf("id %#x: %d control escapes, want 1", id, n)
		}
		if got := len(graphics(out)); got != (len(payload)+4095)/4096 {
			t.Fatalf("id %#x: %d chunks", id, got)
		}
		if strings.Contains(Inline(payload, id, 10, 5, false), "\x1b_G") {
			t.Fatalf("id %#x: a placement without transfer carries a graphics escape", id)
		}
	}
}

func TestREQ07FS_ClearDeletesOnlyReservedIDs(t *testing.T) {
	t.Setenv("TERM", "xterm-kitty")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	cerr := Clear()
	os.Stdout = old
	w.Close()
	out, _ := io.ReadAll(r)
	r.Close()
	if cerr != nil {
		t.Fatal(cerr)
	}
	if n := checkEscapes(t, string(out)); n != 2 {
		t.Fatalf("%d delete escapes, want 2: %q", n, out)
	}
	for _, seq := range graphics(string(out)) {
		if kv := keys(seq); kv["a"] != "d" || kv["d"] != "I" {
			t.Fatalf("not a delete: %q", seq)
		}
	}
}

func TestTERM10_InlineRefusesUnsafeInput(t *testing.T) {
	ok := strings.Repeat("QUJD", 4)
	cases := []struct {
		png      string
		id, w, h int
	}{
		{ok, 1, 2, 2},
		{ok, IDLimit, 2, 2},
		{ok, CoverImageID, 0, 2},
		{ok, CoverImageID, 65, 2},
		{ok, CoverImageID, 2, 65},
		{"QUJD\x1b\\", CoverImageID, 2, 2},
		{"/tmp/x", CoverImageID, 2, 2},
	}
	for _, c := range cases {
		if out := Inline(c.png, c.id, c.w, c.h, true); out != "" {
			t.Errorf("Inline(%q, %#x, %d, %d) = %q", c.png, c.id, c.w, c.h, out[:min(len(out), 24)])
		}
	}
	if Inline(ok, CoverImageID, 64, 64, true) == "" {
		t.Fatal("the 64x64 maximum must still render")
	}
	if Delete(1) != "" || !strings.Contains(Delete(CoverImageID), "a=d,d=I,") {
		t.Fatal("Delete must only address reserved ids, with d=I")
	}
}

func TestTERM06_SupportedIgnoresInheritedWindowID(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if Supported(get(map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-256color"})) {
		t.Fatal("KITTY_WINDOW_ID alone survives ssh and multiplexers")
	}
	if Supported(get(map[string]string{"TERM": "xterm-kitty", "ZELLIJ": "0"})) {
		t.Fatal("zellij does not pass kitty graphics through")
	}
	if !Supported(get(map[string]string{"TERM": "xterm-kitty"})) {
		t.Fatal("xterm-kitty")
	}
}
