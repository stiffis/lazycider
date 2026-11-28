package i18n

import (
	"strings"
	"testing"
)

func TestCatalogCompleteCoreSettingsBackend(t *testing.T) {
	same := map[string]bool{
		"settings.section.connection": false,
		"settings.auto":               true,
		"settings.auto_resolved":      true,
		"settings.badge.env":          true,
		"settings.label.config_file":  true,
		"settings.label.backend":      true,
		"settings.applied":            true,
		"backend.cider":               true,
		"backend.mpd":                 true,
		"backend.mpris":               true,
	}
	en, es, nm := english(), spanish(), names()
	for _, a := range []Key{AreaCore, AreaSettings, AreaBackend} {
		i := a.area()
		if len(nm[i]) == 0 {
			t.Fatalf("area %d has no keys", i)
		}
		for j, n := range nm[i] {
			e, s := en[i][j], es[i][j]
			if e.Other == s.Other && !same[n] {
				t.Errorf("%s: es entry is the English text %q", n, e.Other)
			}
			if (e.Short == "") != (s.Short == "") {
				t.Errorf("%s: short form only in one catalog", n)
			}
			if strings.Contains(e.Other, "y/N") != strings.Contains(s.Other, "y/N") {
				t.Errorf("%s: confirmation keys differ between catalogs", n)
			}
		}
	}
}

func TestCatalogEveryKeyResolvesInBothLanguages(t *testing.T) {
	nm := names()
	for _, lang := range []string{"en", "es"} {
		c := Load(lang)
		for a := range nm {
			for i, n := range nm[a] {
				k := Key(a)<<areaShift | Key(i)
				if v := c.T(k); v == "" || strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") && strings.Contains(v, n) {
					t.Errorf("%s %s: unresolved %q", lang, n, v)
				}
			}
		}
	}
}

func TestDetectLocaleForms(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"LANG": "es_PE.UTF-8"}, "es"},
		{map[string]string{"LANG": "ES"}, "es"},
		{map[string]string{"LC_ALL": "C", "LANG": "es_PE.UTF-8"}, "en"},
		{map[string]string{"LC_ALL": "POSIX"}, "en"},
		{map[string]string{"LC_MESSAGES": "es_MX", "LANG": "en_GB"}, "es"},
		{map[string]string{"LC_ALL": " ", "LANG": "es"}, "es"},
		{map[string]string{"LANG": "fr_FR.UTF-8"}, "en"},
		{map[string]string{"LAZYCIDER_LANG": "es", "LC_ALL": "en_US"}, "es"},
	}
	for _, c := range cases {
		if got := Detect("auto", func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("Detect(%v) = %q, want %q", c.env, got, c.want)
		}
	}
	if got := Detect("fr", nil); got != "en" {
		t.Errorf("unsupported config language = %q", got)
	}
	if got := Detect("es", func(string) string { return "en" }); got != "es" {
		t.Errorf("config language must win, got %q", got)
	}
}

func TestPluralFormsInBothLanguages(t *testing.T) {
	en, es := Load("en"), Load("es")
	if got := en.P(SettingsNoteCaps, 1); got != "1 capability" {
		t.Errorf("en one = %q", got)
	}
	if got := en.P(SettingsNoteCaps, 12); got != "12 capabilities" {
		t.Errorf("en other = %q", got)
	}
	if got := es.P(SettingsNoteCaps, 1); got != "1 capacidad" {
		t.Errorf("es one = %q", got)
	}
	if got := es.P(SettingsNoteCaps, 0); got != "0 capacidades" {
		t.Errorf("es zero = %q", got)
	}
}

func TestFormatSanitizesEveryArgument(t *testing.T) {
	c := Load("es")
	got := c.F(SettingsConfirmSendToken, "evil\x1b]52;c;x\x07\u009bhost")
	if strings.ContainsAny(got, "\x1b\x07\u009b") {
		t.Fatalf("F kept a control character: %q", got)
	}
}

func BenchmarkLocaleSwap(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		c := Load("es")
		_ = c.T(SettingsTitle)
	}
}
