package osc

import (
	"encoding/base64"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/text"
)

const (
	MaxClipboard = 8 << 10
	MaxTitle     = 128
	MaxLabel     = 512
	MaxID        = 64
	st           = "\x1b\\"
)

func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func Clipboard(s string) string {
	body := capBytes(text.Clean(s, MaxClipboard), MaxClipboard)
	if body == "" {
		return ""
	}
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(body)) + st
}

func Title(s string) string {
	return "\x1b]2;" + text.Clean(strings.ReplaceAll(s, "\a", ""), MaxTitle) + st
}

func encodeURI(s string) string {
	var b strings.Builder
	const hex = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x20 || c >= 0x7f {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func cleanID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r < 0x21 || r == 0x7f || r >= 0x80 && r <= 0x9f || r == ';' || r == ':' || r == utf8.RuneError {
			continue
		}
		if b.Len()+utf8.RuneLen(r) > MaxID {
			break
		}
		b.WriteRune(r)
	}
	return text.Clean(b.String(), MaxID)
}

func Hyperlink(u *url.URL, id, label string) string {
	label = text.Clean(label, MaxLabel)
	if u == nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return label
	}
	params := ""
	if id = cleanID(id); id != "" {
		params = "id=" + id
	}
	return "\x1b]8;" + params + ";" + encodeURI(u.String()) + st + label + "\x1b]8;;" + st
}
