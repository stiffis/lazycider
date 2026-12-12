package app

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/text"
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
			for i, ref := range e.Snapshot.Pins {
				var mark rune
				if i < len(e.Snapshot.PinMarks) {
					mark = e.Snapshot.PinMarks[i]
				}
				a.pump(a.lib.Pin(ref, mark, true))
			}
			if id := e.Snapshot.State.ActivePlaylistID; id != "" && b.Facets().Library != nil {
				origin := music.OriginLibrary
				if kind == "mpd" {
					origin = music.OriginLocal
				}
				route := intent.Route{Page: intent.PagePlaylist, Ref: music.ItemRef{Kind: music.KindPlaylist, Origin: origin, ID: id}}
				c := a.router.Open(route)
				if page, ok := c.(interface{ RestoreSelection(string, int) }); ok {
					page.RestoreSelection(e.Snapshot.State.ActivePlaylistName, e.Snapshot.State.CenterSelected)
				}
				a.navigate(c)
				a.pump(svc.Out{Events: []event.Event{event.ContextChanged{Ctx: event.PlaylistContext{Ref: route.Ref, Ready: false}}}})
			}
		}
		a.per.SetBackendKind(kind)
	}
	a.announceRoute()
	a.startServices()
	a.pump(a.play.SetVisibility(a.visibility()))
	route, _ := a.router.Current()
	a.load(route)
	if b, ok := a.deps.Backend.(interface{ Warning() string }); ok && b.Warning() != "" {
		a.notice(event.SevWarn, i18n.BackendWarning, b.Warning())
	}
	if err := a.deps.StateOpenError; err != nil {
		a.notice(event.SevWarn, i18n.CoreStateUnavailable, text.Clean(err.Error(), 128))
	}
}

func (a *App) startServices() {
	for _, id := range []svc.ID{svc.Settings, svc.Playback, svc.Library, svc.Catalog, svc.Lyrics, svc.Art} {
		a.pump(a.svcs[id].Start())
	}
}
