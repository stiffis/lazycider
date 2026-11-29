package app

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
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
	if b := a.deps.Backend; b != nil {
		kind := b.Info().Kind
		saved := e.Snapshot.BackendKind
		if saved == kind || (saved == "" && kind == "cider") {
			for _, ref := range e.Snapshot.Pins {
				a.pump(a.lib.Pin(ref, 0, true))
			}
			if id := e.Snapshot.State.ActivePlaylistID; id != "" {
				origin := music.OriginLibrary
				if kind == "mpd" {
					origin = music.OriginLocal
				}
				route := intent.Route{Page: intent.PagePlaylist, Ref: music.ItemRef{Kind: music.KindPlaylist, Origin: origin, ID: id}}
				a.navigate(a.router.Open(route))
			}
		}
		a.per.SetBackendKind(kind)
	}
	a.announceRoute()
	a.startServices()
	a.pump(a.play.SetVisibility(a.visibility()))
	route, _ := a.router.Current()
	a.load(route)
}

func (a *App) startServices() {
	for _, id := range []svc.ID{svc.Settings, svc.Playback, svc.Library, svc.Catalog, svc.Lyrics, svc.Art} {
		a.pump(a.svcs[id].Start())
	}
}
