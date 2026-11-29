package tui_test

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/ui/keymap"
)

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

func TestV2ActionsResolveUnderDefaultVim(t *testing.T) {
	want := map[string]struct {
		ctx keymap.Context
		act keymap.Action
	}{
		"open":           {keymap.CtxList, keymap.ActOpen},
		"down":           {keymap.CtxList, keymap.ActDown},
		"up":             {keymap.CtxList, keymap.ActUp},
		"bottom":         {keymap.CtxList, keymap.ActLast},
		"top":            {keymap.CtxList, keymap.ActFirst},
		"search":         {keymap.CtxList, keymap.ActCatalogSearch},
		"catalog-search": {keymap.CtxTree, keymap.ActCatalogSearch},
		"lyrics":         {keymap.CtxList, keymap.ActLyrics},
		"upnext":         {keymap.CtxList, keymap.ActUpNext},
		"focus-right":    {keymap.CtxList, keymap.ActPaneRight},
		"pane-left":      {keymap.CtxQueue, keymap.ActPaneLeft},
		"command":        {keymap.CtxNone, keymap.ActCmdline},
		"settings":       {keymap.CtxList, keymap.ActSettings},
		"help":           {keymap.CtxList, keymap.ActHelp},
		"tab-next":       {keymap.CtxQueue, keymap.ActTabNext},
	}
	for _, table := range []*keymap.Table{keymap.DefaultVim(), keymap.Bootstrap()} {
		r := keymap.NewResolver(table, keymap.Options{Timeout: keymap.DefaultTimeout})
		for name, w := range want {
			if !table.Full() && (name == "pane-left" || name == "settings" || name == "help" || name == "tab-next" || name == "upnext") {
				continue
			}
			r.Reset()
			var got keymap.Result
			var buf [16]keymap.Key
			for _, msg := range v2Actions[name] {
				n, _ := keymap.Normalize(msg, &buf)
				for i := 0; i < n; i++ {
					got = r.Feed(buf[i], w.ctx, keymap.ModeNormal, ^caps.Set(0), time.Time{})
				}
			}
			if !got.Fired() || got.Inv.Action != w.act {
				t.Errorf("full=%v %s resolves to %+v, want action %d", table.Full(), name, got, w.act)
			}
		}
	}
}
