package keymap

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

var ErrNotation = errors.New("keymap: invalid key notation")

type Key struct {
	Type tea.KeyType
	Rune rune
	Alt  bool
}

func R(r rune) Key { return Key{Type: tea.KeyRunes, Rune: r} }

func T(t tea.KeyType) Key { return Key{Type: t} }

func named(name string) (Key, bool) {
	switch name {
	case "CR":
		return T(tea.KeyEnter), true
	case "Esc", "C-[":
		return T(tea.KeyEsc), true
	case "Space":
		return R(' '), true
	case "BS":
		return T(tea.KeyBackspace), true
	case "Tab", "C-i":
		return T(tea.KeyTab), true
	case "S-Tab":
		return T(tea.KeyShiftTab), true
	case "Del":
		return T(tea.KeyDelete), true
	case "Up":
		return T(tea.KeyUp), true
	case "Down":
		return T(tea.KeyDown), true
	case "Left":
		return T(tea.KeyLeft), true
	case "Right":
		return T(tea.KeyRight), true
	case "C-Left":
		return T(tea.KeyCtrlLeft), true
	case "C-Right":
		return T(tea.KeyCtrlRight), true
	case "Home":
		return T(tea.KeyHome), true
	case "End":
		return T(tea.KeyEnd), true
	case "PageUp":
		return T(tea.KeyPgUp), true
	case "PageDown":
		return T(tea.KeyPgDown), true
	case "F1":
		return T(tea.KeyF1), true
	case "lt":
		return R('<'), true
	case "Bar":
		return R('|'), true
	case "C-^", "C-6":
		return T(tea.KeyCtrlCaret), true
	case "C-m":
		return T(tea.KeyEnter), true
	}
	if len(name) == 3 && name[:2] == "C-" && name[2] >= 'a' && name[2] <= 'z' {
		return T(tea.KeyCtrlA + tea.KeyType(name[2]-'a')), true
	}
	return Key{}, false
}

func ParseSeq(s string) ([]Key, error) {
	var out []Key
	for len(s) > 0 {
		if s[0] == '<' {
			if end := strings.IndexByte(s, '>'); end > 1 {
				k, ok := named(s[1:end])
				if !ok {
					return nil, ErrNotation
				}
				out = append(out, k)
				s = s[end+1:]
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s)
		if r < 0x21 || r == 0x7f || r == utf8.RuneError || unicode.IsControl(r) {
			return nil, ErrNotation
		}
		out = append(out, R(r))
		s = s[size:]
	}
	if len(out) == 0 {
		return nil, ErrNotation
	}
	return out, nil
}

func MustSeq(s string) []Key {
	k, err := ParseSeq(s)
	if err != nil {
		panic("keymap: bad sequence " + s)
	}
	return k
}

func (k Key) name() string {
	switch k.Type {
	case tea.KeyRunes:
		switch k.Rune {
		case ' ':
			return "<Space>"
		case '<':
			return "<lt>"
		case '|':
			return "<Bar>"
		}
		return string(k.Rune)
	case tea.KeyEnter:
		return "<CR>"
	case tea.KeyEsc:
		return "<Esc>"
	case tea.KeyBackspace:
		return "<BS>"
	case tea.KeyTab:
		return "<Tab>"
	case tea.KeyShiftTab:
		return "<S-Tab>"
	case tea.KeyDelete:
		return "<Del>"
	case tea.KeyUp:
		return "<Up>"
	case tea.KeyDown:
		return "<Down>"
	case tea.KeyLeft:
		return "<Left>"
	case tea.KeyRight:
		return "<Right>"
	case tea.KeyCtrlLeft:
		return "<C-Left>"
	case tea.KeyCtrlRight:
		return "<C-Right>"
	case tea.KeyHome:
		return "<Home>"
	case tea.KeyEnd:
		return "<End>"
	case tea.KeyPgUp:
		return "<PageUp>"
	case tea.KeyPgDown:
		return "<PageDown>"
	case tea.KeyF1:
		return "<F1>"
	case tea.KeyCtrlCaret:
		return "<C-^>"
	}
	if k.Type >= tea.KeyCtrlA && k.Type <= tea.KeyCtrlZ {
		return "<C-" + string(rune('a'+k.Type-tea.KeyCtrlA)) + ">"
	}
	return "<?>"
}

func (k Key) String() string {
	if k.Alt {
		return "<M-" + strings.Trim(k.name(), "<>") + ">"
	}
	return k.name()
}

func SeqString(seq []Key) string {
	var b strings.Builder
	for _, k := range seq {
		b.WriteString(k.String())
	}
	return b.String()
}
