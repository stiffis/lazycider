package i18n

import (
	"strconv"
	"strings"
)

type Key uint16

const (
	AreaCore     Key = 0 << 10
	AreaPlayback Key = 1 << 10
	AreaChrome   Key = 2 << 10
	AreaInput    Key = 3 << 10
	AreaContent  Key = 4 << 10
	AreaSettings Key = 5 << 10
	AreaBackend  Key = 6 << 10
)

const (
	areaShift = 10
	areaMask  = 1<<areaShift - 1
	areaCount = 7
)

func (k Key) area() int  { return int(k >> areaShift) }
func (k Key) index() int { return int(k & areaMask) }

type Entry struct {
	One   string
	Other string
	Short string
}

type tables [areaCount][]Entry

type Catalog struct {
	lang     string
	rev      uint64
	entries  tables
	fallback tables
	names    [areaCount][]string
}

func names() [areaCount][]string {
	return [areaCount][]string{coreNames(), playbackNames(), chromeNames(), inputNames(), contentNames(), settingsNames(), backendNames()}
}

func english() tables {
	return tables{enCore(), enPlayback(), enChrome(), enInput(), enContent(), enSettings(), enBackend()}
}

func spanish() tables {
	return tables{esCore(), esPlayback(), esChrome(), esInput(), esContent(), esSettings(), esBackend()}
}

func Load(lang string) *Catalog {
	c := &Catalog{lang: "en", rev: 1, entries: english(), names: names()}
	c.fallback = c.entries
	if lang == "es" {
		c.lang, c.rev, c.entries = "es", 2, spanish()
	}
	return c
}

func (c *Catalog) Lang() string { return c.lang }

func (c *Catalog) Rev() uint64 { return c.rev }

func lookup(t *tables, k Key) (Entry, bool) {
	a, i := k.area(), k.index()
	if a >= areaCount || i >= len(t[a]) {
		return Entry{}, false
	}
	e := t[a][i]
	return e, e.Other != ""
}

func (c *Catalog) entry(k Key) Entry {
	if e, ok := lookup(&c.entries, k); ok {
		return e
	}
	if e, ok := lookup(&c.fallback, k); ok {
		return e
	}
	return Entry{Other: "[" + c.name(k) + "]"}
}

func (c *Catalog) name(k Key) string {
	a, i := k.area(), k.index()
	if a < areaCount && i < len(c.names[a]) {
		return c.names[a][i]
	}
	return "key." + strconv.Itoa(int(k))
}

func (c *Catalog) T(k Key) string { return c.entry(k).Other }

func (c *Catalog) Short(k Key) string {
	e := c.entry(k)
	if e.Short != "" {
		return e.Short
	}
	return e.Other
}

func (c *Catalog) F(k Key, args ...string) string { return format(c.entry(k).Other, -1, args) }

func (c *Catalog) P(k Key, n int, args ...string) string {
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

func ByName(name string) (Key, bool) {
	all := names()
	for a := range all {
		for i, n := range all[a] {
			if n == name {
				return Key(a)<<areaShift | Key(i), true
			}
		}
	}
	return 0, false
}

func Detect(cfg string, getenv func(string) string) string {
	if cfg != "" && cfg != "auto" {
		return normalize(cfg)
	}
	if getenv != nil {
		for _, v := range [...]string{"LAZYCIDER_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
			if s := strings.TrimSpace(getenv(v)); s != "" {
				return normalize(s)
			}
		}
	}
	return "en"
}

func normalize(s string) string {
	if strings.HasPrefix(strings.ToLower(s), "es") {
		return "es"
	}
	return "en"
}
