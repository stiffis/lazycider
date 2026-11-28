package i18n

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func placeholders(s string) []string {
	out := regexp.MustCompile(`\{[0-9n]+\}`).FindAllString(s, -1)
	slices.Sort(out)
	return out
}

func TestCatalogComplete(t *testing.T) {
	en, es, nm := english(), spanish(), names()
	namePat := regexp.MustCompile(`^[a-z]+(\.[a-z_]+)+$`)
	seen := map[string]bool{}
	for a := 0; a < areaCount; a++ {
		if len(en[a]) != len(nm[a]) || len(es[a]) != len(nm[a]) {
			t.Fatalf("area %d: %d names, %d en, %d es", a, len(nm[a]), len(en[a]), len(es[a]))
		}
		for i := range nm[a] {
			n := nm[a][i]
			if !namePat.MatchString(n) || seen[n] {
				t.Errorf("bad or duplicate name %q", n)
			}
			seen[n] = true
			e, s := en[a][i], es[a][i]
			if e.Other == "" || s.Other == "" {
				t.Errorf("%s: missing entry", n)
			}
			if (e.One == "") != (s.One == "") {
				t.Errorf("%s: plural form only in one catalog", n)
			}
			if !slices.Equal(placeholders(e.Other), placeholders(s.Other)) || !slices.Equal(placeholders(e.One), placeholders(s.One)) {
				t.Errorf("%s: placeholder mismatch", n)
			}
			for _, v := range []string{e.One, e.Other, e.Short, s.One, s.Other, s.Short} {
				if strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) }) {
					t.Errorf("%s: control character in %q", n, v)
				}
			}
			if k, ok := ByName(n); !ok || k != Key(a)<<areaShift|Key(i) {
				t.Errorf("ByName(%q) = %d, %v", n, k, ok)
			}
		}
	}
}

func TestCatalogLookupAndFormat(t *testing.T) {
	en, es := Load("en"), Load("es")
	if en.Lang() != "en" || es.Lang() != "es" || en.Rev() == es.Rev() {
		t.Fatal("catalog identity")
	}
	if got := en.F(CoreNotSupported, "MPD\x1b[2J"); got != "not supported by MPD[2J" {
		t.Fatalf("F = %q", got)
	}
	if got := es.T(CoreTerminalTooSmall); got != "Terminal demasiado pequeña" {
		t.Fatalf("T = %q", got)
	}
	if got := en.Short(CoreTerminalTooSmall); got != "Too small" {
		t.Fatalf("Short = %q", got)
	}
	if got := en.T(AreaPlayback + 900); got != "[key.1924]" {
		t.Fatalf("missing key = %q", got)
	}
}

func TestCatalogTDoesNotAllocate(t *testing.T) {
	c := Load("es")
	if n := testing.AllocsPerRun(100, func() { _ = c.T(CorePasteIgnored) }); n != 0 {
		t.Fatalf("T allocates %v", n)
	}
}

func TestDetectOrder(t *testing.T) {
	env := map[string]string{"LC_ALL": "es_PE.UTF-8", "LANG": "en_US.UTF-8"}
	get := func(k string) string { return env[k] }
	cases := []struct{ cfg, want string }{{"en", "en"}, {"es", "es"}, {"auto", "es"}, {"", "es"}}
	for _, c := range cases {
		if got := Detect(c.cfg, get); got != c.want {
			t.Errorf("Detect(%q) = %q, want %q", c.cfg, got, c.want)
		}
	}
	env["LAZYCIDER_LANG"] = "en"
	if got := Detect("auto", get); got != "en" {
		t.Errorf("LAZYCIDER_LANG must win, got %q", got)
	}
	if got := Detect("auto", func(string) string { return "" }); got != "en" {
		t.Errorf("default = %q", got)
	}
}
