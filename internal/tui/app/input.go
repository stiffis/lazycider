package app

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/keymap"
	"github.com/stiffis/lazycider/internal/ui/layout"
	"github.com/stiffis/lazycider/internal/ui/lineinput"
)

type promptKind uint8

const (
	promptNone promptKind = iota
	promptCommand
	promptSearch
)

func (a *App) onKey(msg tea.KeyMsg) tea.Cmd {
	a.play.NoteInput()
	if a.prompt != promptNone {
		a.onPromptKey(msg)
		return nil
	}
	var buf [16]keymap.Key
	n, paste := keymap.Normalize(msg, &buf)
	if paste {
		return nil
	}
	for i := 0; i < n; i++ {
		a.feed(buf[i])
		if a.prompt != promptNone || a.quitting {
			break
		}
	}
	return nil
}

func (a *App) feed(k keymap.Key) {
	actor, _ := a.comps[a.focus.pane].(comp.Actor)
	ctx := keymap.CtxNone
	if actor != nil {
		ctx = actor.Context()
	}
	res := a.keys.Feed(k, ctx, a.mode, a.env.Caps, a.deps.Clock.Now())
	if !res.Fired() {
		return
	}
	inv := res.Inv
	switch inv.Action {
	case keymap.ActQuit:
		a.dispatch(intent.Quit{Save: true})
	case keymap.ActCmdline:
		a.openPrompt(promptCommand)
	case keymap.ActCatalogSearch:
		a.openPrompt(promptSearch)
	case keymap.ActEscape:
		a.keys.Reset()
	case keymap.ActLyrics:
		a.dispatch(intent.ShowRight{Mode: a.toggled(intent.RightLyrics)})
	case keymap.ActUpNext:
		a.dispatch(intent.ShowRight{Mode: a.toggled(intent.RightUpNext)})
	case keymap.ActPaneRight:
		a.moveFocus(max(inv.Count, 1))
	default:
		if actor != nil {
			if out := actor.Act(&a.env, inv); out.Handled {
				a.effect(out.Effect)
				return
			}
		}
		if inv.Action == keymap.ActLeft && a.focus.pane == layout.RegPage {
			a.dispatch(intent.Back{N: max(inv.Count, 1)})
		}
	}
}

func (a *App) toggled(m intent.RightMode) intent.RightMode {
	if a.right == m {
		return intent.RightClosed
	}
	return m
}

func (a *App) openPrompt(p promptKind) {
	a.prompt = p
	a.mode = keymap.ModeCmdline
	a.keys.Reset()
	a.input.Reset("", lineinput.Options{CancelOnEmptyBS: true})
}

func (a *App) closePrompt() {
	a.prompt = promptNone
	a.mode = keymap.ModeNormal
}

func (a *App) onPromptKey(msg tea.KeyMsg) {
	res := a.input.Update(msg)
	switch res.Event {
	case lineinput.EventSubmit:
		p := a.prompt
		a.closePrompt()
		a.submit(p, res.Value)
	case lineinput.EventEscape, lineinput.EventCancel:
		a.closePrompt()
	}
}

func (a *App) submit(p promptKind, v string) {
	switch p {
	case promptSearch:
		if v != "" {
			a.dispatch(intent.Search{Text: v})
		}
	case promptCommand:
		switch v {
		case "q", "qa", "wq", "x":
			a.dispatch(intent.Quit{Save: true})
		case "q!", "qa!":
			a.dispatch(intent.Quit{Force: true})
		}
	}
}
