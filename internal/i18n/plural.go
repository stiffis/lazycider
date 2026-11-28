package i18n

import (
	"strconv"
	"strings"
)

func (c *Catalog) plural(k Key, n int, args []string) string {
	e := c.entry(k)
	s := e.Other
	if n == 1 && e.One != "" {
		s = e.One
	}
	return format(s, n, args)
}

func format(s string, n int, args []string) string {
	if strings.IndexByte(s, '{') < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := 0; i < len(s); i++ {
		if s[i] == '{' {
			if end := strings.IndexByte(s[i:], '}'); end > 1 {
				tok := s[i+1 : i+end]
				if tok == "n" && n >= 0 {
					b.WriteString(strconv.Itoa(n))
					i += end
					continue
				}
				if p, err := strconv.Atoi(tok); err == nil && p >= 1 && p <= len(args) {
					writeClean(&b, args[p-1])
					i += end
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func writeClean(b *strings.Builder, s string) {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
}
