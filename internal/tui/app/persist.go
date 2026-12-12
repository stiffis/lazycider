package app

import (
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/tui/comp"
)

const (
	rightClosed = "closed"
	rightLyrics = "lyrics"
	rightUpNext = "upnext"
)

func rightName(m intent.RightMode) string {
	switch m {
	case intent.RightClosed:
		return rightClosed
	case intent.RightLyrics:
		return rightLyrics
	}
	return rightUpNext
}

func rightMode(s string) (intent.RightMode, bool) {
	switch s {
	case rightClosed:
		return intent.RightClosed, true
	case rightLyrics:
		return intent.RightLyrics, true
	case rightUpNext:
		return intent.RightUpNext, true
	}
	return 0, false
}

func (a *App) snapshotUI() persist.UI {
	ui := persist.UI{Right: rightName(a.right), Marks: a.ist().marks.save()}
	for _, c := range a.comps {
		if p, ok := c.(comp.Persister); ok {
			p.SaveUI(&ui)
		}
	}
	return ui
}

func (a *App) restoreUI(ui persist.UI) {
	a.ist().marks.load(ui.Marks)
	for _, c := range a.comps {
		if p, ok := c.(comp.Persister); ok {
			p.LoadUI(ui)
		}
	}
	if m, ok := rightMode(ui.Right); ok && m != a.right {
		a.dispatch(intent.ShowRight{Mode: m})
	}
}
