package probe

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
)

const (
	Budget   = 150 * time.Millisecond
	maxReply = 4096
	query    = "\x1b]11;?\x1b\\\x1b]10;?\x1b\\" +
		"\x1b]4;0;?;1;?;2;?;3;?;4;?;5;?;6;?;7;?;8;?;9;?;10;?;11;?;12;?;13;?;14;?;15;?\x1b\\" +
		"\x1b[?2031$p\x1b[c"
)

func Query() string { return query }

func Wanted(getenv func(string) string) bool {
	t := getenv("TERM")
	return t != "" && t != "dumb" && getenv("NO_COLOR") == "" && getenv("LAZYCIDER_TERM_PROBE") != "off" &&
		term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func Run(getenv func(string) string, timeout time.Duration) Result {
	fallback := FromEnv(getenv)
	if !Wanted(getenv) {
		return fallback
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return fallback
	}
	defer tty.Close()
	state, err := term.MakeRaw(tty.Fd())
	if err != nil {
		return fallback
	}
	defer term.Restore(tty.Fd(), state)
	if err := tty.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return fallback
	}
	if _, err := tty.WriteString(query); err != nil {
		return fallback
	}
	buf := make([]byte, 0, 1024)
	chunk := make([]byte, 512)
	for len(buf) < maxReply {
		n, err := tty.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if hasDA1(buf) || err != nil {
			break
		}
	}
	r := Parse(buf)
	if !r.HasBG {
		r.Dark, r.Source = fallback.Dark, fallback.Source
	}
	return r
}

func FromEnv(getenv func(string) string) Result {
	if v := getenv("COLORFGBG"); v != "" {
		parts := strings.Split(v, ";")
		if bg, err := strconv.Atoi(parts[len(parts)-1]); err == nil && bg >= 0 && bg <= 15 {
			return Result{Dark: bg != 7 && bg != 15, Source: SourceColorFGBG}
		}
	}
	return Result{Dark: true, Source: SourceDefault}
}

func hasDA1(b []byte) bool {
	i := bytes.Index(b, []byte("\x1b[?"))
	for i >= 0 {
		j := i + 3
		for j < len(b) && (b[j] >= '0' && b[j] <= '9' || b[j] == ';') {
			j++
		}
		if j < len(b) && b[j] == 'c' {
			return true
		}
		k := bytes.Index(b[i+1:], []byte("\x1b[?"))
		if k < 0 {
			return false
		}
		i += 1 + k
	}
	return false
}

func Parse(b []byte) Result {
	r := Result{Ran: true, Dark: true, Source: SourceDefault}
	for len(b) > 0 {
		i := bytes.IndexByte(b, 0x1b)
		if i < 0 || i+1 >= len(b) {
			break
		}
		b = b[i:]
		switch b[1] {
		case ']':
			body, rest, ok := osc(b[2:])
			if !ok {
				return r
			}
			r.applyOSC(body)
			b = rest
		case '[':
			end := 2
			for end < len(b) && (b[end] < 0x40 || b[end] > 0x7e) {
				end++
			}
			if end >= len(b) {
				return r
			}
			seq := string(b[2 : end+1])
			if strings.HasPrefix(seq, "?2031;") && strings.HasSuffix(seq, "$y") {
				ps := strings.TrimSuffix(strings.TrimPrefix(seq, "?2031;"), "$y")
				r.SchemeNotify = ps == "1" || ps == "2"
			}
			b = b[end+1:]
		default:
			b = b[1:]
		}
	}
	if r.HasBG {
		r.Dark, r.Source = r.BG.luminance() < 128, SourceOSC11
	}
	return r
}

func osc(b []byte) (body, rest []byte, ok bool) {
	for i := 0; i < len(b) && i < 256; i++ {
		switch {
		case b[i] == 0x07:
			return b[:i], b[i+1:], true
		case b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\':
			return b[:i], b[i+2:], true
		case b[i] < 0x20 && b[i] != 0x1b:
			return nil, nil, false
		}
	}
	return nil, nil, false
}

func (r *Result) applyOSC(body []byte) {
	f := strings.Split(string(body), ";")
	switch {
	case len(f) == 2 && f[0] == "11":
		r.BG, r.HasBG = parseRGB(f[1])
	case len(f) == 2 && f[0] == "10":
		r.FG, r.HasFG = parseRGB(f[1])
	case len(f) >= 3 && f[0] == "4":
		for i := 1; i+1 < len(f); i += 2 {
			n, err := strconv.Atoi(f[i])
			if err != nil || n < 0 || n > 15 {
				continue
			}
			if c, ok := parseRGB(f[i+1]); ok {
				r.Palette[n], r.PaletteMask = c, r.PaletteMask|1<<n
			}
		}
	}
}

func parseRGB(s string) (RGB, bool) {
	s, ok := strings.CutPrefix(s, "rgb:")
	if !ok {
		return RGB{}, false
	}
	p := strings.Split(s, "/")
	if len(p) != 3 {
		return RGB{}, false
	}
	var out [3]uint8
	for i, h := range p {
		if len(h) < 1 || len(h) > 4 {
			return RGB{}, false
		}
		v, err := strconv.ParseUint(h, 16, 16)
		if err != nil {
			return RGB{}, false
		}
		full := uint64(1)<<(4*len(h)) - 1
		out[i] = uint8(v * 255 / full)
	}
	return RGB{out[0], out[1], out[2]}, true
}
