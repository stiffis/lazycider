package image

import (
	"math"
	"strings"

	"github.com/stiffis/lazycider/internal/term/probe"
)

const (
	defaultMaxCells = 64
	defaultCellW    = 10
	defaultCellH    = 20
)

func detect(getenv func(string) string, m Mode, p probe.Result) Caps {
	c := Caps{MaxCells: defaultMaxCells, CellW: defaultCellW, CellH: defaultCellH}
	if p.CellW > 0 && p.CellH > 0 {
		c.CellW, c.CellH = p.CellW, p.CellH
	}
	switch m {
	case ModeKitty:
		c.Kitty = true
	case ModeAuto:
		c.Kitty = autoKitty(getenv)
	}
	return c
}

func autoKitty(getenv func(string) string) bool {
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

func cells(c Caps) (int, int) {
	cw, ch := c.CellW, c.CellH
	if cw <= 0 || ch <= 0 {
		cw, ch = defaultCellW, defaultCellH
	}
	return cw, ch
}

func fit(panelW, panelH, imgW, imgH int, c Caps) (int, int) {
	if panelW <= 0 || panelH <= 0 {
		return 0, 0
	}
	if imgW <= 0 || imgH <= 0 {
		imgW, imgH = 1, 1
	}
	cw, ch := cells(c)
	w := panelW
	h := int(math.Round(float64(w*imgH*cw) / float64(imgW*ch)))
	if h > panelH {
		h = panelH
		w = int(math.Round(float64(h*imgW*ch) / float64(imgH*cw)))
	}
	return max(1, min(w, panelW)), max(1, min(h, panelH))
}
