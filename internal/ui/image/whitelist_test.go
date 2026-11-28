package image

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/stiffis/lazycider/internal/term/probe"
)

func frameText(fs []Frame) string {
	var b []byte
	for i, f := range fs {
		if i > 0 {
			b = append(b, '\n')
		}
		b = AppendFrame(b, f)
	}
	return string(b)
}

func checkAPC(t *testing.T, r Renderer, body string) {
	t.Helper()
	if !strings.HasPrefix(body, "G") {
		t.Fatalf("APC that is not kitty graphics: %q", body[:min(len(body), 16)])
	}
	head, _, _ := strings.Cut(body[1:], ";")
	kv := map[string]string{}
	for _, part := range strings.Split(head, ",") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "a", "f", "t", "q", "U", "i", "c", "r", "m", "d":
		default:
			t.Fatalf("unknown graphics key %q in %q", k, head)
		}
		kv[k] = v
	}
	if len(kv) == 1 && kv["m"] != "" {
		return
	}
	if kv["q"] != "2" {
		t.Fatalf("graphics escape without q=2: %q", head)
	}
	switch kv["a"] {
	case "T":
		if kv["t"] != "d" || kv["f"] != "100" {
			t.Fatalf("transfer not direct PNG: %q", head)
		}
		c, _ := strconv.Atoi(kv["c"])
		rr, _ := strconv.Atoi(kv["r"])
		if c < 1 || c > 64 || rr < 1 || rr > 64 {
			t.Fatalf("placement %dx%d outside 1..64", c, rr)
		}
	case "d", "p":
	default:
		t.Fatalf("graphics action %q not allowed", kv["a"])
	}
	id, err := strconv.ParseUint(kv["i"], 10, 32)
	if err != nil || !r.Issued(uint32(id)) {
		t.Fatalf("id %q was not issued by the renderer", kv["i"])
	}
}

func whitelist(t *testing.T, r Renderer, s string) {
	t.Helper()
	p := ansi.NewParser()
	var state byte
	for len(s) > 0 {
		seq, width, n, next := ansi.DecodeSequence(s, state, p)
		state = next
		switch {
		case ansi.HasApcPrefix(seq):
			checkAPC(t, r, string(p.Data()))
		case ansi.HasCsiPrefix(seq):
			if ansi.Cmd(p.Command()).Final() != 'm' {
				t.Fatalf("non-SGR CSI %q", seq)
			}
		case strings.HasPrefix(seq, "\x1b"):
			t.Fatalf("escape %q is neither SGR nor kitty graphics", seq)
		case seq == "\n":
		case width == 0 && seq != "":
			for _, ru := range seq {
				if ru < 0x300 && ru != 0x10eeee {
					t.Fatalf("zero-width control %q", seq)
				}
			}
		default:
			for _, ru := range seq {
				if ru < 0x20 || ru == 0x7f || ru >= 0x80 && ru < 0xa0 {
					t.Fatalf("control rune %U", ru)
				}
			}
		}
		s = s[n:]
	}
}

func TestTERM10_FrameWhitelist(t *testing.T) {
	now := time.Unix(10, 0)
	for _, m := range []Mode{ModeKitty, ModeBlocks, ModeOff} {
		r := NewRenderer(m, Caps{Kitty: true})
		s := r.Acquire()
		for _, size := range [][2]int{{1, 1}, {6, 3}, {64, 32}, {65, 10}} {
			p := r.Place(s, testImage(t), size[0], size[1], now)
			whitelist(t, r, frameText(p.Lines))
			r.Settle(s, p.TransferUntil)
			whitelist(t, r, frameText(r.Place(s, testImage(t), size[0], size[1], p.TransferUntil).Lines))
		}
		whitelist(t, r, r.Clear())
		if m == ModeOff && (strings.Contains(frameText(r.Place(s, testImage(t), 4, 2, now).Lines), "\x1b_") || r.Clear() != "") {
			t.Fatal("off mode emitted graphics")
		}
	}
}

func TestTERM10_FramesAreBuiltOnlyHere(t *testing.T) {
	var f Frame
	if f.Width() != 0 || string(AppendFrame(nil, f)) != "" {
		t.Fatal("the zero Frame must be empty")
	}
}

func TestTERM06_DetectMatrix(t *testing.T) {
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
		name string
		get  func(string) string
		m    Mode
		want bool
	}{
		{"kitty term", env("TERM", "xterm-kitty"), ModeAuto, true},
		{"ghostty", env("TERM_PROGRAM", "ghostty", "TERM", "xterm-ghostty"), ModeAuto, true},
		{"wezterm", env("TERM_PROGRAM", "WezTerm"), ModeAuto, true},
		{"kitty program", env("TERM_PROGRAM", "kitty"), ModeAuto, true},
		{"inherited window id only", env("KITTY_WINDOW_ID", "3", "TERM", "xterm-256color"), ModeAuto, false},
		{"tmux", env("TERM", "xterm-kitty", "TMUX", "/tmp/x"), ModeAuto, false},
		{"screen session", env("TERM", "xterm-kitty", "STY", "1.pts"), ModeAuto, false},
		{"screen term", env("TERM", "screen-256color", "TERM_PROGRAM", "kitty"), ModeAuto, false},
		{"tmux term", env("TERM", "tmux-256color", "TERM_PROGRAM", "ghostty"), ModeAuto, false},
		{"zellij", env("TERM", "xterm-kitty", "ZELLIJ", "0"), ModeAuto, false},
		{"other program", env("TERM_PROGRAM", "vscode", "TERM", "xterm-256color"), ModeAuto, false},
		{"blocks forced", env("TERM", "xterm-kitty"), ModeBlocks, false},
		{"off forced", env("TERM", "xterm-kitty"), ModeOff, false},
		{"kitty forced in tmux", env("TMUX", "/tmp/x"), ModeKitty, true},
		{"no env", nil, ModeAuto, false},
	}
	for _, c := range cases {
		if got := Detect(c.get, c.m, probe.Result{}).Kitty; got != c.want {
			t.Errorf("%s: kitty %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTERM05_SentRecordsInlineTransfers(t *testing.T) {
	r := NewRenderer(ModeKitty, Caps{Kitty: true})
	if Sent(r) {
		t.Fatal("sent before any placement")
	}
	s := r.Acquire()
	r.Place(s, testImage(t), 4, 2, time.Unix(1, 0))
	if !Sent(r) || !strings.Contains(r.Clear(), "a=d,d=I") {
		t.Fatal("a transfer must mark the session and Clear must delete with d=I")
	}
	b := NewRenderer(ModeBlocks, Caps{})
	b.Place(b.Acquire(), testImage(t), 4, 2, time.Unix(1, 0))
	if Sent(b) || b.Clear() != "" {
		t.Fatal("blocks mode never sends inline images")
	}
}
