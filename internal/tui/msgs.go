package tui

import (
	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/music"
	"time"
)

type coverLoadedMsg struct {
	display   *artwork.Display
	coverURL  string
	coverPath string
	coverW    int
	coverH    int
	trackID   string
	track     string
	artist    string
	album     string
	err       error
}

type playlistArtLoadedMsg struct {
	id      string
	display *artwork.Display
	err     error
}

type catalogDetailArtLoadedMsg struct {
	kind    string
	id      string
	url     string
	display *artwork.Display
	err     error
}

type playbackLoadedMsg struct {
	observedAt    time.Time
	volume        int
	volumeKnown   bool
	trackID       string
	track         string
	artist        string
	album         string
	shuffleMode   int
	repeatMode    int
	autoplay      bool
	autoplayKnown bool
	playing       bool
	playingKnown  bool
	currentSec    float64
	totalSec      float64
	current       string
	total         string
	progress      float64
	valid         bool
	err           error
}

type playlistsLoadedMsg struct {
	playlists []music.LegacyPlaylist
	err       error
}

type playlistTracksLoadedMsg struct {
	id    string
	name  string
	songs []centerSongRow
	err   error
}

type playItemResultMsg struct {
	trackID string
	err     error
}

type queueLoadedMsg struct {
	items []upNextRow
	err   error
}

type playbackControlMsg struct {
	action    string
	volume    int
	setVolume bool
	err       error
}

type lyricsLoadedMsg struct {
	document music.Lyrics
	trackID  string
	text     string
	err      error
}

type appStateLoadedMsg struct {
	state persistedState
	err   error
}

type searchSongsLoadedMsg struct {
	query    string
	sections []searchSection
	err      error
}

type searchDetailLoadedMsg struct {
	kind   string
	id     string
	detail music.SearchDetail
	err    error
}

type stateSavedMsg struct {
	err  error
	quit bool
}
