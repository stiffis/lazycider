package kitty

import (
	"os"
	"strings"
)

func Supported(getenv func(string) string) bool {
	if getenv == nil {
		return false
	}
	term := getenv("TERM")
	if getenv("ZELLIJ") != "" || getenv("TMUX") != "" || getenv("STY") != "" ||
		strings.HasPrefix(term, "screen") || strings.HasPrefix(term, "tmux") {
		return false
	}
	switch getenv("TERM_PROGRAM") {
	case "kitty", "ghostty", "WezTerm":
		return true
	}
	return term == "xterm-kitty"
}

func IsKitty() bool { return Supported(os.Getenv) }
