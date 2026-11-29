package app

import (
	"time"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/artsvc"
	"github.com/stiffis/lazycider/internal/svc/playback"
	"github.com/stiffis/lazycider/internal/text"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/ui/layout"
)

func (a *App) dispatch(in intent.Intent) {
	switch in := in.(type) {
	case intent.Quit:
		a.quit(in)
	case intent.Open:
		a.navigate(a.router.Open(in.Route))
		a.load(in.Route)
	case intent.Back:
		if c, ok := a.router.Back(max(in.N, 1)); ok {
			a.navigate(c)
			route, _ := a.router.Current()
			a.load(route)
		}
	case intent.Forward:
		if c, ok := a.router.Forward(max(in.N, 1)); ok {
			a.navigate(c)
			route, _ := a.router.Current()
			a.load(route)
		}
	case intent.Search:
		a.navigate(a.router.Open(intent.Route{Page: intent.PageSearch, Query: in.Text}))
		a.pump(a.cat.Search(in.Text))
	case intent.Preview:
		a.pump(a.cat.Preview(in.Ref))
	case intent.LoadMore:
		a.loadMore(in)
	case intent.Play:
		a.pump(a.play.Do(playback.Action{Kind: playback.ActPlay, Req: in.Req}))
	case intent.Enqueue:
		kind := playback.ActPlayLater
		if in.Next {
			kind = playback.ActPlayNext
		}
		a.pump(a.play.Do(playback.Action{Kind: kind, Refs: in.Refs}))
	case intent.QueueEdit:
		a.queueEdit(in)
	case intent.Transport:
		if act, ok := a.transportAction(in); ok {
			a.pump(a.play.Do(act))
		}
	case intent.ShowRight:
		a.showRight(in.Mode)
	case intent.SetConfig:
		a.pump(a.set.Apply(in.Patch))
	case intent.Pin:
		a.pump(a.lib.Pin(in.Ref, in.Mark, in.On))
	case intent.WantArt:
		reqs := make([]artsvc.Request, len(in.Reqs))
		for i, r := range in.Reqs {
			reqs[i] = artsvc.Request{Token: r.Token, Ref: r.Ref, Px: r.Px}
		}
		a.pump(a.art.Want(reqs))
	case intent.DropArt:
		a.pump(a.art.Drop(in.Tokens))
	case intent.RefreshLyrics:
		a.pump(a.lyr.Refresh())
	case intent.Refresh:
		a.refresh()
	}
}

func (a *App) quit(q intent.Quit) {
	if a.quitting {
		return
	}
	if !q.Save {
		a.quitting = true
		a.cmds = append(a.cmds, a.quitCmd())
		return
	}
	a.rememberCursor()
	a.per.SetUI(a.snapshotUI())
	out := a.per.SaveAndQuit()
	if out.Cmd == nil && len(out.Events) == 0 {
		out.Events = []event.Event{event.StateSaved{Quit: true}}
	}
	a.pump(out)
}

func (a *App) navigate(c comp.Component) {
	if c == nil {
		return
	}
	a.rememberCursor()
	a.setRegion(int(layout.RegPage), c)
	if rs, ok := c.(comp.Resizer); ok && a.lay.Visible(layout.RegPage) {
		rs.Resize(&a.env, a.box(layout.RegPage))
	}
	if h, ok := c.(comp.Handler); ok {
		st := a.play.Status()
		if st.Known != 0 {
			a.effect(h.Handle(&a.env, event.PlaybackChanged{Status: st, Changed: st.Known}))
		}
	}
	a.announceRoute()
}

func (a *App) announceRoute() {
	rt, _ := a.router.Current()
	var title string
	if spec, ok := a.router.spec(rt.Page); ok {
		title = a.env.Text.T(spec.Title)
	}
	if rt.Page == intent.PageSearch && rt.Query != "" {
		title += " · " + text.Clean(rt.Query, text.MaxName)
	}
	a.pump(svc.Out{Events: []event.Event{event.RouteChanged{Route: rt, Title: title, CanBack: a.router.CanBack(), CanForward: a.router.CanForward()}}})
}

func (a *App) load(rt intent.Route) {
	switch rt.Page {
	case intent.PageHome, intent.PageRecentlyPlayed:
		a.pump(a.lib.LoadRecentlyPlayed())
	case intent.PageNew:
		a.pump(a.cat.Browse(music.BrowseNew))
	case intent.PageRadio:
		a.pump(a.cat.Browse(music.BrowseRadio))
	case intent.PageAppleMusicPlaylists:
		a.pump(a.cat.Browse(music.BrowseAppleMusicPlaylists))
	case intent.PageRecentlyAdded:
		a.pump(a.lib.LoadSection(music.SectionRecentlyAdded, ""))
	case intent.PageAlbums:
		a.pump(a.lib.LoadSection(music.SectionAlbums, ""))
	case intent.PageArtists:
		a.pump(a.lib.LoadSection(music.SectionArtists, ""))
	case intent.PageSongs:
		a.pump(a.lib.LoadSongs(""))
	case intent.PagePlaylist, intent.PageAlbum, intent.PageArtist:
		if rt.Ref.Origin == music.OriginLibrary || (rt.Ref.Origin == music.OriginLocal && rt.Page == intent.PagePlaylist) {
			a.pump(a.lib.Open(rt.Ref))
		} else {
			a.pump(a.cat.Open(rt.Ref))
		}
	case intent.PageSearch:
		if rt.Query != "" {
			a.pump(a.cat.Search(rt.Query))
		}
	case intent.PageSettings:
		a.pump(a.set.Announce())
		a.relayout()
	}
}

func (a *App) loadMore(in intent.LoadMore) {
	switch in.Route.Page {
	case intent.PageSongs:
		a.pump(a.lib.LoadSongs(in.Token))
	case intent.PageRecentlyAdded:
		a.pump(a.lib.LoadSection(music.SectionRecentlyAdded, in.Token))
	case intent.PageAlbums:
		a.pump(a.lib.LoadSection(music.SectionAlbums, in.Token))
	case intent.PageArtists:
		a.pump(a.lib.LoadSection(music.SectionArtists, in.Token))
	case intent.PagePlaylist, intent.PageAlbum, intent.PageArtist:
		a.pump(a.lib.LoadMore(in.Route.Ref, in.Token))
	}
}

func (a *App) refresh() {
	a.pump(a.play.Refresh())
	if a.right == intent.RightLyrics {
		a.pump(a.lyr.Refresh())
	}
	if rt, _ := a.router.Current(); rt.Page != intent.PageSettings {
		a.load(rt)
	}
}

func (a *App) queueEdit(q intent.QueueEdit) {
	switch q.Op {
	case intent.OpQueueRemove:
		for i := 0; i < max(q.N, 1); i++ {
			a.pump(a.play.Do(playback.Action{Kind: playback.ActQueueRemove, From: q.From}))
		}
	case intent.OpQueueMove:
		a.pump(a.play.Do(playback.Action{Kind: playback.ActQueueMove, From: q.From, To: q.To}))
	case intent.OpQueueClear:
		a.pump(a.play.Do(playback.Action{Kind: playback.ActQueueClear}))
	}
}

func (a *App) showRight(m intent.RightMode) {
	if m == a.right {
		return
	}
	if m != intent.RightClosed && m != a.rightIn {
		shown, hidden := a.comps[layout.RegRight], a.comps[regHidden]
		a.setRegion(int(layout.RegRight), hidden)
		a.setRegion(regHidden, shown)
		a.rightIn = m
	}
	a.right = m
	if m == intent.RightClosed && columnOf(a.focus.pane) == colRight {
		a.focus.prev = a.focus.pane
		a.focus.pane = layout.RegPage
		a.focus.rev++
	}
	a.relayoutInput()
	a.pump(a.play.SetVisibility(a.visibility()))
	a.pump(a.lyr.SetVisible(m == intent.RightLyrics))
}

func (a *App) seekTarget(by time.Duration) time.Duration {
	st := a.play.Status()
	pos := st.PositionAt(a.deps.Clock.Now()) + by
	if st.Duration > 0 {
		pos = min(pos, st.Duration)
	}
	return max(pos, 0)
}

func (a *App) transportAction(t intent.Transport) (playback.Action, bool) {
	switch t.Op {
	case intent.OpPlayPause:
		return playback.Action{Kind: playback.ActPlayPause}, true
	case intent.OpNext:
		return playback.Action{Kind: playback.ActNext}, true
	case intent.OpPrevious:
		return playback.Action{Kind: playback.ActPrevious}, true
	case intent.OpVolume:
		return playback.Action{Kind: playback.ActVolume, Delta: t.Delta}, true
	case intent.OpSetVolume:
		return playback.Action{Kind: playback.ActSetVolume, Value: min(max(t.Value, 0), 100)}, true
	case intent.OpToggleShuffle:
		return playback.Action{Kind: playback.ActToggleShuffle}, true
	case intent.OpCycleRepeat:
		return playback.Action{Kind: playback.ActCycleRepeat}, true
	case intent.OpToggleAutoplay:
		return playback.Action{Kind: playback.ActToggleAutoplay}, true
	case intent.OpSeek:
		return playback.Action{Kind: playback.ActSeek, Pos: max(t.Pos, 0)}, true
	case intent.OpSeekBy:
		return playback.Action{Kind: playback.ActSeek, Pos: a.seekTarget(t.Pos)}, true
	case intent.OpQueueRemove:
		return playback.Action{Kind: playback.ActQueueRemove, From: t.N}, true
	case intent.OpQueueClear:
		return playback.Action{Kind: playback.ActQueueClear}, true
	}
	return playback.Action{}, false
}

func (a *App) rememberCursor() {
	page, ok := a.comps[layout.RegPage].(interface {
		Route() intent.Route
		Cursor() (int, bool)
	})
	if !ok || page.Route().Page != intent.PagePlaylist || !a.lib.IsContext(page.Route().Ref) {
		return
	}
	i, _ := page.Cursor()
	a.pump(a.lib.SetContextCursor(i))
}
