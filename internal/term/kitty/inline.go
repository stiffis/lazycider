package kitty

import (
	"fmt"
	"os"
	"strings"
)

const CoverImageID = 0x4c4301
const PlaylistImageID = 0x4c4302

// First 64 entries of Kitty's published row/column diacritic table.
// https://sw.kovidgoyal.net/kitty/graphics-protocol/#unicode-placeholders
var diacritics = []rune{
	0x305, 0x30d, 0x30e, 0x310, 0x312, 0x33d, 0x33e, 0x33f,
	0x346, 0x34a, 0x34b, 0x34c, 0x350, 0x351, 0x352, 0x357,
	0x35b, 0x363, 0x364, 0x365, 0x366, 0x367, 0x368, 0x369,
	0x36a, 0x36b, 0x36c, 0x36d, 0x36e, 0x36f, 0x483, 0x484,
	0x485, 0x486, 0x487, 0x592, 0x593, 0x594, 0x595, 0x597,
	0x598, 0x599, 0x59c, 0x59d, 0x59e, 0x59f, 0x5a0, 0x5a1,
	0x5a8, 0x5a9, 0x5ab, 0x5ac, 0x5af, 0x5c4, 0x610, 0x611,
	0x612, 0x613, 0x614, 0x615, 0x616, 0x617, 0x657, 0x658,
}

func InlineSupported() bool {
	return IsKitty() && os.Getenv("TMUX") == "" && os.Getenv("STY") == "" && os.Getenv("LAZYCIDER_ARTWORK") != "blocks"
}

// Inline belongs to the normal Bubble Tea frame. The renderer can diff its
// unchanged rows: no competing stdout writer, subprocess or delayed overlay.
func Inline(png string, id, width, height int, transfer bool) string {
	if png == "" || width < 1 || height < 1 || width > len(diacritics) || height > len(diacritics) {
		return ""
	}
	var out strings.Builder
	if transfer {
		for offset := 0; offset < len(png); offset += 4096 {
			end := min(offset+4096, len(png))
			more := 0
			if end < len(png) {
				more = 1
			}
			if offset == 0 {
				fmt.Fprintf(&out, "\x1b_Ga=T,f=100,t=d,q=2,U=1,i=%d,c=%d,r=%d,m=%d;", id, width, height, more)
			} else {
				fmt.Fprintf(&out, "\x1b_Gm=%d;", more)
			}
			out.WriteString(png[offset:end])
			out.WriteString("\x1b\\")
		}
	}
	for y := 0; y < height; y++ {
		if y > 0 {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", (id>>16)&255, (id>>8)&255, id&255)
		for x := 0; x < width; x++ {
			out.WriteRune(0x10eeee)
			out.WriteRune(diacritics[y])
			out.WriteRune(diacritics[x])
		}
		out.WriteString("\x1b[39m")
	}
	return out.String()
}
