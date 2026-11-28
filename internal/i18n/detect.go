package i18n

import "strings"

func detect(cfg string, getenv func(string) string) string {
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
