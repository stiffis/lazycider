package lineinput

import (
	"strings"

	uitext "github.com/stiffis/lazycider/internal/ui/text"
)

func Window(value string, cursor, w int, masked bool) (string, int) {
	rs := []rune(value)
	return window(rs, min(max(cursor, 0), len(rs)), w, masked)
}

func window(rs []rune, cur, w int, masked bool) (string, int) {
	if w <= 0 {
		return "", 0
	}
	if masked {
		cells := uitext.Width(string(maskRune))
		start := max(0, cur-(w-1)/cells)
		return strings.Repeat(string(maskRune), min(len(rs)-start, w/cells)), (cur - start) * cells
	}
	start, cursorWidth := cur, 0
	for start > 0 {
		cw := uitext.Width(string(rs[start-1]))
		if cursorWidth+cw >= w {
			break
		}
		start--
		cursorWidth += cw
	}
	end, used := cur, cursorWidth
	for end < len(rs) {
		cw := uitext.Width(string(rs[end]))
		if used+cw > w {
			break
		}
		used += cw
		end++
	}
	return string(rs[start:end]), cursorWidth
}
