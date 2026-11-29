package app

import (
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/svc"
)

func (a *App) onService(m svc.Addressed) {
	id := m.To()
	if id == 0 || id >= svc.Count || a.svcs[id] == nil {
		return
	}
	a.pump(a.svcs[id].Handle(m))
}

func (a *App) wireServices() {
	sub := func(k event.Kind, ids ...svc.ID) { a.svcSubs[k] = append(a.svcSubs[k], ids...) }
	sub(event.KindTrackChanged, svc.Lyrics, svc.Art, svc.Persist)
	sub(event.KindContextChanged, svc.Persist)
	sub(event.KindPinsChanged, svc.Persist)
	sub(event.KindLyricsProvidersChanged, svc.Lyrics)
	sub(event.KindConnectionChanged, svc.Lyrics)
	sub(event.KindBackendSwapped, svc.Playback, svc.Library, svc.Catalog, svc.Lyrics, svc.Art)
}
