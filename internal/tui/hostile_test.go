package tui_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	hostileFixture         = "\x01\x02\x7f\u009b31m\x1b]52;c;SGVsbG8=\x07\x1bP+q544e\x1b\\\x1b_Ga=T,f=100,i=7;AAAA\x1b\\\x07\r‮⁦\U0010eeee\U0010eeee" + "é́́́́́" + "\tTAB\nNL"
	hostileFailingPlaylist = 2
	hostileLongTitle       = 10 << 10
)

var hostileKeys = map[string]bool{"name": true, "artistName": true, "albumName": true, "curatorName": true, "genreNames": true}

type hostileWriter struct {
	http.ResponseWriter
}

func (h *hostileWriter) Write(b []byte) (int, error) {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return h.ResponseWriter.Write(b)
	}
	out, err := json.Marshal(hostileValue("", v))
	if err != nil {
		return 0, err
	}
	if _, err := h.ResponseWriter.Write(out); err != nil {
		return 0, err
	}
	return len(b), nil
}

func hostileString(key, s string) string {
	marked := "HX-" + key + " " + s + hostileFixture + " end"
	if key == "info.name" {
		marked += strings.Repeat("長", hostileLongTitle/3)
	}
	return marked
}

func hostileLyrics(doc string) string {
	lines := strings.Split(doc, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = l + " HX-LYRIC" + hostileFixture
		}
	}
	return strings.Join(lines, "\n")
}

func hostileValue(key string, v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if lyrics, ok := val.(string); ok && k == "lyrics" {
				x[k] = hostileLyrics(lyrics)
				continue
			}
			child := k
			if key == "info" {
				child = "info." + k
			}
			x[k] = hostileValue(child, val)
		}
	case []any:
		for i := range x {
			x[i] = hostileValue(key, x[i])
		}
	case string:
		if hostileKeys[strings.TrimPrefix(key, "info.")] {
			return hostileString(key, x)
		}
	}
	return v
}

func startHostileFake(tb testing.TB) *backend {
	tb.Helper()
	be := startInProcessCider(tb)
	be.fake.hostile = true
	return be
}

var hostileScenarios = []scenario{
	{"playlist_error", []step{
		{label: "playlist with a hostile 500 body", actions: []string{"down", "open"}, frame: true},
	}},
	{"catalog_playlist", []step{
		{actions: []string{"search", "type:tokyo", "submit"}},
		{label: "catalog playlist detail", actions: []string{"down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "open"}, frame: true},
	}},
	{"search_echo", []step{
		{label: "hostile query typed", actions: []string{"search", "type:q" + hostileFixture}, frame: true},
		{label: "hostile query submitted", actions: []string{"submit"}, frame: true},
	}},
}

type frameIssue struct {
	at   int
	what string
}

func kittyAPCAllowed(data []byte) bool {
	if len(data) == 0 || data[0] != 'G' {
		return false
	}
	ctrl, _, _ := bytes.Cut(data[1:], []byte(";"))
	keys := map[string]string{}
	for _, kv := range bytes.Split(ctrl, []byte(",")) {
		k, v, ok := bytes.Cut(kv, []byte("="))
		if !ok {
			return false
		}
		keys[string(k)] = string(v)
	}
	switch keys["a"] {
	case "T", "p", "d":
	default:
		return false
	}
	if keys["a"] == "T" && keys["t"] != "d" {
		return false
	}
	return keys["q"] == "2" && keys["i"] != ""
}

func ansiwalk(frame string) []frameIssue {
	var issues []frameIssue
	p := ansi.NewParser()
	var state byte
	placed := false
	for i := 0; i < len(frame); {
		seq, _, n, next := ansi.DecodeSequence(frame[i:], state, p)
		if n <= 0 {
			issues = append(issues, frameIssue{i, "decoder stalled"})
			break
		}
		state = next
		switch {
		case ansi.HasCsiPrefix(seq):
			cmd := ansi.Cmd(p.Command())
			ok := cmd.Prefix() == 0 && cmd.Intermediate() == 0 && (cmd.Final() == 'm' || cmd.Final() == 'K')
			if ok && cmd.Final() == 'K' {
				v, _ := p.Param(0, 0)
				ok = v <= 2 && len(p.Params()) <= 1
			}
			if !ok {
				issues = append(issues, frameIssue{i, fmt.Sprintf("CSI %q", seq)})
			}
		case ansi.HasApcPrefix(seq):
			if !kittyAPCAllowed(p.Data()) {
				issues = append(issues, frameIssue{i, fmt.Sprintf("APC %q", seq)})
			} else {
				placed = true
			}
		case ansi.HasEscPrefix(seq) || ansi.HasOscPrefix(seq) || ansi.HasDcsPrefix(seq) || ansi.HasSosPrefix(seq) || ansi.HasPmPrefix(seq) || ansi.HasStPrefix(seq):
			issues = append(issues, frameIssue{i, fmt.Sprintf("escape %q", seq)})
		default:
			for _, r := range seq {
				if bad := badFrameRune(r, placed); bad != "" {
					issues = append(issues, frameIssue{i, fmt.Sprintf("%s %U", bad, r)})
				}
			}
		}
		i += n
	}
	if !utf8.ValidString(frame) {
		issues = append(issues, frameIssue{0, "invalid UTF-8"})
	}
	return issues
}

func badFrameRune(r rune, placed bool) string {
	switch {
	case r == '\n':
		return ""
	case r == utf8.RuneError:
		return "replacement"
	case r == 0x10eeee:
		if placed {
			return ""
		}
		return "kitty placeholder outside an image"
	case r < 0x20 || (r >= 0x7f && r < 0xa0):
		return "control"
	case r == '‌' || r == '‍':
		return ""
	case unicode.In(r, unicode.Cf, unicode.Cs):
		return "format character"
	}
	return ""
}

func TestHostileTERM02_AnsiwalkRejectsEveryHostileSequence(t *testing.T) {
	for _, bad := range []string{
		"\x1b]52;c;SGVsbG8=\x07", "\x1bP+q544e\x1b\\", "\x1b_Ga=T,f=100;AAAA\x1b\\", "\x1b[2J", "\x1b[?25l", "\x1b[3A",
		"\x07", "\r", "\x7f", "\u009b31m", "‮", "⁦", "\U0010eeee", "\t", "\xff",
	} {
		if len(ansiwalk("ok "+bad+" ok")) == 0 {
			t.Errorf("ansiwalk accepted %q", bad)
		}
	}
	for _, good := range []string{
		"plain", "\x1b[38;5;214mcolor\x1b[0m", "\x1b[K", "\x1b[2K", "a\nb", "東京事変 ★ é́", "a‍b",
		"\x1b_Ga=T,t=d,q=2,i=9;AAAA\x1b\\\U0010eeee",
	} {
		if issues := ansiwalk(good); len(issues) != 0 {
			t.Errorf("ansiwalk rejected %q: %v", good, issues)
		}
	}
}

func TestHostileTERM02_FixturesNeverReachTheTerminal(t *testing.T) {
	all := append(append([]scenario(nil), scenarios...), hostileScenarios...)
	for _, sc := range all {
		for _, size := range goldenSizes {
			w, h := size[0], size[1]
			t.Run(goldenName(sc.name, w, h), func(t *testing.T) {
				be := startHostileFake(t)
				check := func(label, view string) {
					if got := lipgloss.Width(view); got > w {
						t.Errorf("frame %q is %d columns wide, terminal has %d", label, got, w)
					}
					if got := lipgloss.Height(view); got > h {
						t.Errorf("frame %q is %d rows tall, terminal has %d", label, got, h)
					}
					for _, is := range ansiwalk(view) {
						t.Errorf("frame %q byte %d: %s", label, is.at, is.what)
						return
					}
				}
				s := playScenario(t, be, sc, w, h, check)
				check("final", s.view())
			})
		}
	}
}

func TestHostileTERM02_FieldsReachTheScreen(t *testing.T) {
	seen := map[string]bool{}
	for _, sc := range append(append([]scenario(nil), scenarios...), hostileScenarios...) {
		be := startHostileFake(t)
		playScenario(t, be, sc, 200, 60, func(_, view string) {
			for _, m := range []string{"HX-name", "HX-artistName", "HX-albumName", "HX-curatorName", "HX-info.name", "HX-info.artistName", "HX-LYRIC", "status 500: HX", "TAB", "Search · q"} {
				if strings.Contains(ansi.Strip(view), m) {
					seen[m] = true
				}
			}
		})
	}
	for _, m := range []string{"HX-name", "HX-artistName", "HX-curatorName", "HX-info.name", "HX-info.artistName", "HX-LYRIC", "status 500: HX", "Search · q"} {
		if !seen[m] {
			t.Errorf("no frame shows %q, so that hostile field never reached the screen", m)
		}
	}
}
