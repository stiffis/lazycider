package keymap

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	MaxBurst    = 16
	ReplyWindow = 50 * time.Millisecond
)

func normalized(t tea.KeyType, buf *[16]Key, n int) int {
	switch t {
	case tea.KeyDown:
		buf[n] = R('j')
	case tea.KeyUp:
		buf[n] = R('k')
	case tea.KeyLeft:
		buf[n] = R('h')
	case tea.KeyRight:
		buf[n] = R('l')
	case tea.KeyPgDown:
		buf[n] = T(tea.KeyCtrlF)
	case tea.KeyPgUp:
		buf[n] = T(tea.KeyCtrlB)
	case tea.KeyEnd:
		buf[n] = R('G')
	case tea.KeyHome:
		buf[n] = R('g')
		buf[n+1] = R('g')
		return n + 2
	case tea.KeySpace:
		buf[n] = R(' ')
	default:
		buf[n] = T(t)
	}
	return n + 1
}

func Normalize(msg tea.KeyMsg, buf *[16]Key) (n int, paste bool) {
	if msg.Paste {
		return 0, true
	}
	if msg.Alt {
		buf[0] = T(tea.KeyEsc)
		n = 1
	}
	if msg.Type != tea.KeyRunes {
		return normalized(msg.Type, buf, n), false
	}
	if len(msg.Runes)+n > MaxBurst || len(msg.Runes) == 0 {
		return 0, len(msg.Runes) > 0
	}
	if len(msg.Runes) > 1 && ReplyShaped(msg.Runes) {
		return 0, false
	}
	for _, r := range msg.Runes {
		buf[n] = R(r)
		n++
	}
	return n, false
}

func ReplyShaped(rs []rune) bool {
	if len(rs) < 2 {
		return false
	}
	semi, digit, shape := false, false, true
	for i, r := range rs {
		switch {
		case r == ';':
			semi = true
		case r >= '0' && r <= '9':
			digit = true
		case r == '?':
		case i == len(rs)-1 && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '~'):
		default:
			shape = false
		}
	}
	last := rs[len(rs)-1]
	shape = shape && (last >= 'A' && last <= 'Z' || last >= 'a' && last <= 'z' || last == '~')
	return semi && digit || shape
}

type ReplyFilter struct {
	until time.Time
	open  bool
}

func replyIntroducer(msg tea.KeyMsg) bool {
	if !msg.Alt || msg.Paste || msg.Type != tea.KeyRunes || len(msg.Runes) != 1 {
		return false
	}
	switch msg.Runes[0] {
	case ']', 'P', '_', '^', 'X', '[':
		return true
	}
	return false
}

func replyTerminator(msg tea.KeyMsg) bool {
	if msg.Type == tea.KeyCtrlG {
		return true
	}
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 && msg.Runes[len(msg.Runes)-1] == '\a' {
		return true
	}
	return msg.Alt && msg.Type == tea.KeyRunes && len(msg.Runes) == 1 && msg.Runes[0] == '\\'
}

func (f *ReplyFilter) Open() bool { return f.open }

func (f *ReplyFilter) Drop(msg tea.KeyMsg, now time.Time) bool {
	if f.open {
		if now.Before(f.until) {
			if replyTerminator(msg) {
				f.open = false
			}
			return true
		}
		f.open = false
	}
	if replyIntroducer(msg) {
		f.open, f.until = true, now.Add(ReplyWindow)
		return true
	}
	return false
}
