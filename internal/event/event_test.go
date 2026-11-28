package event

import "testing"

func TestKindsStayInsideTheirAreaRanges(t *testing.T) {
	areas := []struct {
		base, next Kind
		events     []Event
	}{
		{basePlayback, baseLibrary, []Event{PlaybackChanged{}, TrackChanged{}, QueueChanged{}, ConnectionChanged{}, ControlFailed{}, LaneChanged{}}},
		{baseLibrary, baseCatalog, []Event{PlaylistsLoaded{}, ContainerLoaded{}, SongsLoaded{}, SectionLoaded{}, PinsChanged{}, ContextChanged{}, RecentlyPlayedLoaded{}}},
		{baseCatalog, baseLyrics, []Event{SearchStarted{}, SearchLoaded{}, DetailLoaded{}, PreviewLoaded{}, BrowseLoaded{}}},
		{baseLyrics, baseArt, []Event{LyricsLoading{}, LyricsReady{}}},
		{baseArt, baseApp, []Event{ArtReady{}}},
		{baseApp, baseInput, []Event{StateLoaded{}, StateSaved{}, ConfigChanged{}, LayoutOptionsChanged{}, KeyOptionsChanged{}, ArtworkModeChanged{}, LyricsProvidersChanged{}, CapsChanged{}, BackendSwapped{}, VisibilityChanged{}, Notice{}}},
		{baseInput, KindCount, []Event{RouteChanged{}, FocusChanged{}, ModeChanged{}, KeysPending{}}},
	}
	seen := map[Kind]bool{}
	for _, a := range areas {
		for _, e := range a.events {
			k := e.Kind()
			if k < a.base || k >= a.next || seen[k] {
				t.Errorf("%T has kind %d outside [%d,%d) or duplicated", e, k, a.base, a.next)
			}
			seen[k] = true
		}
	}
}
