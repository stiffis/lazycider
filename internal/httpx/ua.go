package httpx

import "runtime/debug"

const projectURL = "https://github.com/stiffis/lazycider"

func UserAgent(version string) string {
	if version == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			version = bi.Main.Version
		}
	}
	if version == "" || version == "(devel)" || !tokenSafe(version) {
		version = "dev"
	}
	return "lazycider/" + version + " (+" + projectURL + ")"
}

func tokenSafe(s string) bool {
	if len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.' || c == '-' || c == '+' || c == '_':
		default:
			return false
		}
	}
	return true
}
