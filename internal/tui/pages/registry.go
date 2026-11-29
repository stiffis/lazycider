package pages

import (
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/intent"
	"github.com/stiffis/lazycider/internal/tui/comp"
	"github.com/stiffis/lazycider/internal/tui/comp/grid"
	"github.com/stiffis/lazycider/internal/tui/comp/home"
	"github.com/stiffis/lazycider/internal/tui/comp/search"
	"github.com/stiffis/lazycider/internal/tui/comp/settings"
	"github.com/stiffis/lazycider/internal/tui/comp/tracklist"
)

func newHome(d Deps, r intent.Route) comp.Component      { return home.New(d.Env) }
func newGrid(d Deps, r intent.Route) comp.Component      { return grid.ForRoute(d.Env, r) }
func newTracklist(d Deps, r intent.Route) comp.Component { return tracklist.ForRoute(d.Env, r) }
func newSearch(d Deps, r intent.Route) comp.Component    { return search.ForRoute(d.Env, r) }
func newSettings(d Deps, r intent.Route) comp.Component  { return settings.New(d.Env) }

func Registry() []Spec {
	library := caps.Library | caps.LibrarySections
	return []Spec{
		{ID: intent.PageHome, Sec: SecAppleMusic, Title: i18n.ContentPageHome, Needs: caps.Catalog, New: newHome},
		{ID: intent.PageNew, Sec: SecAppleMusic, Title: i18n.ContentPageNew, Needs: caps.Catalog | caps.Browse, New: newGrid},
		{ID: intent.PageRadio, Sec: SecAppleMusic, Title: i18n.ContentPageRadio, Needs: caps.Catalog | caps.Browse, New: newGrid},
		{ID: intent.PageRecentlyAdded, Sec: SecLibrary, Title: i18n.ContentPageRecentlyAdded, Needs: library, New: newGrid},
		{ID: intent.PageSongs, Sec: SecLibrary, Title: i18n.ContentPageSongs, Needs: library, New: newTracklist},
		{ID: intent.PageAlbums, Sec: SecLibrary, Title: i18n.ContentPageAlbums, Needs: library, New: newGrid},
		{ID: intent.PageArtists, Sec: SecLibrary, Title: i18n.ContentPageArtists, Needs: library, New: newGrid},
		{ID: intent.PageAppleMusicPlaylists, Sec: SecAppleMusicPlaylists, Title: i18n.ContentPageAppleMusicPlaylists, Needs: caps.EditorialPlaylists, New: newGrid},
		{ID: intent.PagePlaylist, Sec: SecNone, Title: i18n.ContentPagePlaylist, Needs: caps.Library, New: newTracklist},
		{ID: intent.PageAlbum, Sec: SecNone, Title: i18n.ContentPageAlbum, New: newTracklist},
		{ID: intent.PageArtist, Sec: SecNone, Title: i18n.ContentPageArtist, New: newTracklist},
		{ID: intent.PageSearch, Sec: SecNone, Title: i18n.ContentPageSearch, Needs: caps.Catalog, New: newSearch},
		{ID: intent.PageSettings, Sec: SecNone, Title: i18n.ContentPageSettings, New: newSettings},
		{ID: intent.PageRecentlyPlayed, Sec: SecNone, Title: i18n.ContentPageRecentlyPlayed, Needs: caps.RecentlyPlayed, New: newGrid},
	}
}
