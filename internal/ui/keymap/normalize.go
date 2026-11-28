package keymap

import tea "github.com/charmbracelet/bubbletea"

const MaxBurst = 16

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
	for _, r := range msg.Runes {
		buf[n] = R(r)
		n++
	}
	return n, false
}
