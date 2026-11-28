package kitty

import (
	"os"
	"strconv"
	"strings"
)

const (
	IDBase          = 0x4c4300
	IDLimit         = 0x4c4400
	CoverImageID    = 0x4c4301
	PlaylistImageID = 0x4c4302
	MaxCells        = 64
	ChunkSize       = 4096
	placeholder     = '\U0010EEEE'
)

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
	return IsKitty() && os.Getenv("LAZYCIDER_ARTWORK") != "blocks"
}

func ValidID(id int) bool { return id >= IDBase && id < IDLimit }

func base64Only(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=') {
			return false
		}
	}
	return len(s)%4 == 0
}

func Delete(id int) string {
	if !ValidID(id) {
		return ""
	}
	return "\x1b_Ga=d,d=I,i=" + strconv.Itoa(id) + ",q=2;\x1b\\"
}

func Inline(png string, id, width, height int, transfer bool) string {
	if png == "" || !ValidID(id) || width < 1 || height < 1 || width > MaxCells || height > MaxCells || !base64Only(png) {
		return ""
	}
	var out strings.Builder
	grid := height * (width*12 + 32)
	if transfer {
		out.Grow(len(png) + (len(png)/ChunkSize+1)*16 + 64 + grid)
		for offset := 0; offset < len(png); offset += ChunkSize {
			end := min(offset+ChunkSize, len(png))
			more := "0"
			if end < len(png) {
				more = "1"
			}
			if offset == 0 {
				out.WriteString("\x1b_Ga=T,f=100,t=d,q=2,U=1,i=")
				out.WriteString(strconv.Itoa(id))
				out.WriteString(",c=")
				out.WriteString(strconv.Itoa(width))
				out.WriteString(",r=")
				out.WriteString(strconv.Itoa(height))
				out.WriteString(",m=")
			} else {
				out.WriteString("\x1b_Gm=")
			}
			out.WriteString(more)
			out.WriteByte(';')
			out.WriteString(png[offset:end])
			out.WriteString("\x1b\\")
		}
	} else {
		out.Grow(grid)
	}
	color := "\x1b[38;2;" + strconv.Itoa((id>>16)&255) + ";" + strconv.Itoa((id>>8)&255) + ";" + strconv.Itoa(id&255) + "m"
	for y := 0; y < height; y++ {
		if y > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(color)
		for x := 0; x < width; x++ {
			out.WriteRune(placeholder)
			out.WriteRune(diacritics[y])
			out.WriteRune(diacritics[x])
		}
		out.WriteString("\x1b[39m")
	}
	return out.String()
}
