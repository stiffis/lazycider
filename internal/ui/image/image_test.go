package image

import (
	"bytes"
	"encoding/base64"
	goimage "image"
	"image/color"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/term/probe"
)

func testImage(t *testing.T) *artwork.Image {
	t.Helper()
	img := goimage.NewRGBA(goimage.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 30), uint8(y * 30), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return artwork.FromDisplay(7, &artwork.Display{Image: img, PNG: base64.StdEncoding.EncodeToString(buf.Bytes())})
}

func joined(p Placement) string {
	var b []byte
	for _, f := range p.Lines {
		b = AppendFrame(b, f)
		b = append(b, '\n')
	}
	return string(b)
}

func apcs(s string) []string {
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

func controls(s string) []string {
	head, _, _ := strings.Cut(s, ";")
	return strings.Split(head, ",")
}

func TestREQ07FS_KittyFramesUseDirectTransmissionAndIssuedIDs(t *testing.T) {
	r := NewRenderer(ModeKitty, Caps{Kitty: true})
	s := r.Acquire()
	now := time.Unix(10, 0)
	p := r.Place(s, testImage(t), 6, 3, now)
	if len(p.Lines) != 3 || p.Lines[0].Width() != 6 || !p.TransferUntil.Equal(now.Add(250*time.Millisecond)) {
		t.Fatalf("placement %d lines, until %v", len(p.Lines), p.TransferUntil)
	}
	out := joined(p) + r.Clear()
	seqs := apcs(out)
	if len(seqs) < 2 {
		t.Fatalf("expected a transfer and a delete, got %q", seqs)
	}
	for _, seq := range seqs {
		ctl := controls(seq)
		for _, c := range ctl {
			if c == "t=f" || c == "t=t" || c == "t=s" {
				t.Fatalf("file-based transmission in %q", seq)
			}
		}
		if len(ctl) == 1 && strings.HasPrefix(ctl[0], "m=") {
			continue
		}
		have := map[string]bool{}
		id := uint32(0)
		for _, c := range ctl {
			have[c] = true
			if v, ok := strings.CutPrefix(c, "i="); ok {
				n, err := strconv.ParseUint(v, 10, 32)
				if err != nil {
					t.Fatalf("bad id in %q", seq)
				}
				id = uint32(n)
			}
		}
		if !have["q=2"] || (!have["t=d"] && !have["a=d"]) {
			t.Fatalf("escape without t=d/q=2: %q", seq)
		}
		if id < IDBase || id >= IDLimit || !r.Issued(id) {
			t.Fatalf("id %#x outside the reserved range or not issued", id)
		}
	}
}

func TestREQ07FS_SettleDropsThePayload(t *testing.T) {
	r := NewRenderer(ModeKitty, Caps{Kitty: true})
	s := r.Acquire()
	now := time.Unix(10, 0)
	p := r.Place(s, testImage(t), 4, 2, now)
	if r.Settle(s, now.Add(249*time.Millisecond)) {
		t.Fatal("settled early")
	}
	if !r.Settle(s, p.TransferUntil) {
		t.Fatal("did not settle")
	}
	q := r.Place(s, testImage(t), 4, 2, p.TransferUntil)
	if q.Rev == p.Rev || strings.Contains(joined(q), "\x1b_G") {
		t.Fatalf("settled placement still transfers: rev %d/%d", p.Rev, q.Rev)
	}
}

func TestREQ07FS_OffAndBlocksEmitNoGraphicsEscapes(t *testing.T) {
	sgr := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, m := range []Mode{ModeOff, ModeBlocks} {
		r := NewRenderer(m, Caps{})
		s := r.Acquire()
		out := joined(r.Place(s, testImage(t), 6, 3, time.Unix(1, 0))) + r.Clear()
		if strings.Contains(out, "\x1b_") || strings.ContainsRune(out, 0x10eeee) {
			t.Fatalf("mode %d emitted graphics escapes", m)
		}
		if strings.Contains(sgr.ReplaceAllString(out, ""), "\x1b") {
			t.Fatalf("mode %d emitted a non-SGR escape", m)
		}
		if r.Issued(IDBase + uint32(s)) {
			t.Fatalf("mode %d issued a kitty id", m)
		}
	}
}

func TestOversizedPlacementFallsBackToBlocks(t *testing.T) {
	r := NewRenderer(ModeKitty, Caps{Kitty: true, MaxCells: 4})
	s := r.Acquire()
	if out := joined(r.Place(s, testImage(t), 5, 2, time.Unix(1, 0))); strings.Contains(out, "\x1b_G") {
		t.Fatal("a placement over MaxCells must use blocks")
	}
}

func TestFitKeepsTheCellAspect(t *testing.T) {
	if w, h := Fit(30, 30, 100, 100, Caps{}); w != 30 || h != 15 {
		t.Fatalf("square in 30x30: %dx%d", w, h)
	}
	if w, h := Fit(40, 10, 100, 100, Caps{}); w != 20 || h != 10 {
		t.Fatalf("height-limited: %dx%d", w, h)
	}
	if w, h := Fit(0, 10, 1, 1, Caps{}); w != 0 || h != 0 {
		t.Fatalf("empty panel: %dx%d", w, h)
	}
}

func TestDetectMatrix(t *testing.T) {
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i+1 < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	cases := []struct {
		get  func(string) string
		m    Mode
		want bool
	}{
		{env("TERM", "xterm-kitty"), ModeAuto, true},
		{env("TERM_PROGRAM", "ghostty"), ModeAuto, true},
		{env("TERM_PROGRAM", "WezTerm"), ModeAuto, true},
		{env("TERM", "xterm-kitty", "TMUX", "/tmp/x"), ModeAuto, false},
		{env("TERM", "screen-256color", "TERM_PROGRAM", "kitty"), ModeAuto, false},
		{env("TERM", "xterm-kitty", "ZELLIJ", "0"), ModeAuto, false},
		{env("TERM", "xterm-256color"), ModeAuto, false},
		{env("TERM", "xterm-kitty"), ModeBlocks, false},
		{env(), ModeKitty, true},
	}
	for i, c := range cases {
		if got := Detect(c.get, c.m, probe.Result{}).Kitty; got != c.want {
			t.Errorf("case %d: kitty %v", i, got)
		}
	}
	if c := Detect(env(), ModeAuto, probe.Result{CellW: 8, CellH: 17}); c.CellW != 8 || c.CellH != 17 || c.MaxCells != 64 {
		t.Fatalf("caps %+v", c)
	}
}
