package tui_test

import tea "github.com/charmbracelet/bubbletea"

var v2Actions = map[string][]tea.KeyMsg{
	"open":           {{Type: tea.KeyEnter}},
	"submit":         {{Type: tea.KeyEnter}},
	"down":           {runes("j")},
	"up":             {runes("k")},
	"bottom":         {runes("G")},
	"top":            {runes("g"), runes("g")},
	"search":         {runes("g"), runes("/")},
	"catalog-search": {runes("g"), runes("/")},
	"lyrics":         {runes("g"), runes("l")},
	"upnext":         {runes("g"), runes("q")},
	"focus-right":    {{Type: tea.KeyCtrlL}},
	"pane-left":      {{Type: tea.KeyCtrlH}},
	"command":        {runes(":")},
	"settings":       {runes("g"), runes("s")},
	"help":           {runes("g"), runes("?")},
	"tab-next":       {runes("g"), runes("t")},
}
