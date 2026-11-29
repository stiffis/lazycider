package app

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/svc"
)

type bootMsg struct{}

func (a *App) boot() tea.Cmd {
	out := a.per.Load()
	if out.Cmd == nil && len(out.Events) == 0 {
		return func() tea.Msg { return bootMsg{} }
	}
	a.pump(out)
	return a.flush()
}

func (a *App) onLoaded(e event.StateLoaded) {
	if a.loaded {
		return
	}
	a.loaded = true
	a.bootConfig()
	a.restoreUI(e.Snapshot.UI)
	a.startServices()
}

func (a *App) startServices() {
	for _, id := range []svc.ID{svc.Settings, svc.Playback, svc.Library, svc.Catalog, svc.Lyrics, svc.Art} {
		a.pump(a.svcs[id].Start())
	}
}
