package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/backend/cider"
	"github.com/stiffis/lazycider/internal/music"
)

const (
	coverPollInterval    = 6 * time.Second
	playbackPollInterval = 1 * time.Second
	queuePollInterval    = 3 * time.Second
)

func fetchCoverCmd(client *cider.Client, knownURL string, knownArt *artwork.Display) tea.Cmd {
	return func() tea.Msg {
		np, err := client.NowPlaying()
		if err != nil {
			return coverLoadedMsg{err: err}
		}

		if strings.TrimSpace(np.ArtworkURL) == "" {
			return coverLoadedMsg{trackID: np.TrackID}
		}

		path, w, h, err := artwork.Cache(np.ArtworkURL)
		if err != nil {
			return coverLoadedMsg{trackID: np.TrackID, err: err}
		}

		display := knownArt
		if knownURL != np.ArtworkURL || display == nil {
			display, err = artwork.LoadDisplay(path)
			if err != nil {
				return coverLoadedMsg{trackID: np.TrackID, err: err}
			}
		}
		return coverLoadedMsg{
			display:   display,
			coverURL:  np.ArtworkURL,
			coverPath: path,
			coverW:    w,
			coverH:    h,
			trackID:   np.TrackID,
			track:     np.Track,
			artist:    np.Artist,
			album:     np.Album,
		}
	}
}

func fetchPlaybackCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		np, err := client.NowPlaying()
		observedAt := time.Now()
		if err != nil {
			return playbackLoadedMsg{err: err}
		}
		autoplay, aErr := client.Autoplay()
		isPlaying, pErr := client.IsPlaying()
		volume, vErr := client.VolumePercent()

		totalSec := float64(np.DurationMS) / 1000.0
		if totalSec <= 0 && np.RemainingSec > 0 {
			totalSec = np.CurrentSec + np.RemainingSec
		}
		currentSec := max(0, np.CurrentSec)
		if totalSec <= 0 {
			return playbackLoadedMsg{
				trackID:       strings.TrimSpace(np.TrackID),
				track:         strings.TrimSpace(np.Track),
				artist:        strings.TrimSpace(np.Artist),
				album:         strings.TrimSpace(np.Album),
				shuffleMode:   np.ShuffleMode,
				repeatMode:    np.RepeatMode,
				autoplay:      autoplay,
				autoplayKnown: aErr == nil,
				volume:        volume,
				volumeKnown:   vErr == nil,
				playing:       isPlaying,
				playingKnown:  pErr == nil,
				observedAt:    observedAt,
				currentSec:    currentSec,
				current:       formatClock(currentSec),
				total:         "--:--",
				valid:         true,
			}
		}

		if currentSec > totalSec {
			currentSec = totalSec
		}

		progress := currentSec / totalSec
		if progress < 0 {
			progress = 0
		}
		if progress > 1 {
			progress = 1
		}

		return playbackLoadedMsg{
			trackID:       strings.TrimSpace(np.TrackID),
			track:         strings.TrimSpace(np.Track),
			artist:        strings.TrimSpace(np.Artist),
			album:         strings.TrimSpace(np.Album),
			shuffleMode:   np.ShuffleMode,
			repeatMode:    np.RepeatMode,
			autoplay:      autoplay,
			autoplayKnown: aErr == nil,
			volume:        volume,
			volumeKnown:   vErr == nil,
			playing:       isPlaying,
			playingKnown:  pErr == nil,
			observedAt:    observedAt,
			currentSec:    currentSec,
			totalSec:      totalSec,
			current:       formatClock(currentSec),
			total:         formatClock(totalSec),
			progress:      progress,
			valid:         true,
		}
	}
}

func playPauseCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.PlayPause()
		return playbackControlMsg{action: "playpause", err: err}
	}
}

func fetchPlaylistsCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		playlists, err := client.ListLibraryPlaylists()
		return playlistsLoadedMsg{playlists: playlists, err: err}
	}
}

func fetchPlaylistTracksCmd(client *cider.Client, name, playlistID string) tea.Cmd {
	return func() tea.Msg {
		id := strings.TrimSpace(playlistID)
		if id == "" {
			return playlistTracksLoadedMsg{id: playlistID, name: name, err: fmt.Errorf("missing playlist id for %q", name)}
		}

		tracks, err := client.ListPlaylistTracks(id)
		if err != nil {
			return playlistTracksLoadedMsg{id: playlistID, name: name, err: err}
		}

		songs := make([]centerSongRow, 0, len(tracks))
		for _, t := range tracks {
			artist := strings.TrimSpace(t.Artist)
			if artist == "" {
				artist = strings.TrimSpace(t.Album)
			}
			songs = append(songs, centerSongRow{
				ID:       strings.TrimSpace(t.ID),
				URL:      strings.TrimSpace(t.URL),
				Title:    t.Title,
				Artist:   artist,
				Duration: formatTrackDuration(t),
				Kind:     t.Type,
			})
		}
		if len(songs) == 0 {
			songs = []centerSongRow{{Title: "Empty playlist", Artist: name, Duration: ""}}
		}

		return playlistTracksLoadedMsg{id: playlistID, name: name, songs: songs}
	}
}

func fetchLyricsCmd(client *cider.Client, trackID, track, artist, album string) tea.Cmd {
	return func() tea.Msg {
		if trackID == "" {
			return lyricsLoadedMsg{trackID: trackID, err: cider.ErrMissingTrackID}
		}
		doc, err := client.LyricsDocument(trackID, track, artist, album)
		return lyricsLoadedMsg{trackID: trackID, text: doc.Text, document: doc, err: err}
	}
}

func searchSongsCmd(client *cider.Client, query string) tea.Cmd {
	q := strings.TrimSpace(query)
	return func() tea.Msg {
		if q == "" {
			return searchSongsLoadedMsg{query: q, sections: []searchSection{{Title: "Songs (0)", Expanded: true}, {Title: "Artists (0)", Expanded: true}, {Title: "Albums (0)", Expanded: true}, {Title: "Playlists (0)", Expanded: true}}}
		}

		results, err := client.SearchAll(q, 25)
		if err != nil {
			return searchSongsLoadedMsg{query: q, err: err}
		}

		buildRows := func(kind string, items []music.SearchResult) []centerSongRow {
			rows := make([]centerSongRow, 0, len(items))
			for _, it := range items {
				artist := strings.TrimSpace(it.Artist)
				if artist == "" {
					artist = strings.TrimSpace(it.Album)
				}
				rows = append(rows, centerSongRow{
					ID:         strings.TrimSpace(it.ID),
					URL:        strings.TrimSpace(it.URL),
					ArtworkURL: strings.TrimSpace(it.ArtworkURL),
					Title:      strings.TrimSpace(it.Title),
					Artist:     artist,
					Duration:   formatTrackDuration(music.LegacyTrack{DurationMS: it.DurationMS}),
					Kind:       it.Type,
				})
			}
			return rows
		}

		sections := []searchSection{
			{Title: "Songs (" + strconv.Itoa(len(results["songs"])) + ")", Expanded: true, Songs: buildRows("songs", results["songs"])},
			{Title: "Artists (" + strconv.Itoa(len(results["artists"])) + ")", Expanded: true, Songs: buildRows("artists", results["artists"])},
			{Title: "Albums (" + strconv.Itoa(len(results["albums"])) + ")", Expanded: true, Songs: buildRows("albums", results["albums"])},
			{Title: "Playlists (" + strconv.Itoa(len(results["playlists"])) + ")", Expanded: true, Songs: buildRows("playlists", results["playlists"])},
		}
		return searchSongsLoadedMsg{query: q, sections: sections}
	}
}

func fetchSearchDetailCmd(client *cider.Client, kind, id string) tea.Cmd {
	k := strings.TrimSpace(kind)
	itemID := strings.TrimSpace(id)
	return func() tea.Msg {
		detail, err := client.SearchDetail(k, itemID)
		if err != nil {
			return searchDetailLoadedMsg{kind: k, id: itemID, err: err}
		}
		return searchDetailLoadedMsg{kind: k, id: itemID, detail: detail}
	}
}

func centerRowsFromTracks(tracks []music.LegacyTrack, emptyTitle, emptySubtitle string) []centerSongRow {
	rows := make([]centerSongRow, 0, len(tracks))
	for _, t := range tracks {
		artist := strings.TrimSpace(t.Artist)
		if artist == "" {
			artist = strings.TrimSpace(t.Album)
		}
		rows = append(rows, centerSongRow{
			ID: strings.TrimSpace(t.ID), URL: strings.TrimSpace(t.URL), Title: strings.TrimSpace(t.Title),
			Artist: artist, Duration: formatTrackDuration(t), Kind: strings.TrimSpace(t.Type),
		})
	}
	if len(rows) == 0 {
		rows = []centerSongRow{{Title: emptyTitle, Artist: emptySubtitle}}
	}
	return rows
}

func playSongCmd(client *cider.Client, song centerSongRow) tea.Cmd {
	return func() tea.Msg {
		if !isSong(song) {
			return playItemResultMsg{err: fmt.Errorf("selection is not a song")}
		}
		kind := song.Kind
		if kind == "" {
			kind = "songs"
		}
		err := client.PlayItem(kind, song.ID)
		return playItemResultMsg{trackID: song.ID, err: err}
	}
}

func playPlaylistCmd(client *cider.Client, playlistID string) tea.Cmd {
	return func() tea.Msg {
		err := client.PlayItem("library-playlists", playlistID)
		return playbackControlMsg{action: "playlist", err: err}
	}
}

func fetchQueueCmd(client *cider.Client, nowPlayingTrackID string) tea.Cmd {
	nowID := strings.TrimSpace(nowPlayingTrackID)
	return func() tea.Msg {
		tracks, currentIdx, err := client.QueueTracks()
		if err != nil {
			return queueLoadedMsg{err: err}
		}
		if len(tracks) == 0 {
			return queueLoadedMsg{items: nil}
		}

		start := 0
		foundCurrent := false
		if currentIdx >= 0 && currentIdx < len(tracks) {
			start = currentIdx + 1
			foundCurrent = true
		} else if nowID != "" {
			for i, t := range tracks {
				if strings.TrimSpace(t.ID) == nowID {
					start = i + 1
					foundCurrent = true
					break
				}
			}
		}
		if !foundCurrent {
			return queueLoadedMsg{items: nil}
		}
		if start < 0 {
			start = 0
		}
		if start > len(tracks) {
			start = len(tracks)
		}

		rows := make([]upNextRow, 0, len(tracks)-start)
		for _, t := range tracks[start:] {
			sub := strings.TrimSpace(t.Artist)
			if sub == "" {
				sub = strings.TrimSpace(t.Album)
			}
			if sub == "" {
				sub = "Unknown artist"
			}
			rows = append(rows, upNextRow{ID: t.ID, Title: t.Title, Subtitle: sub})
		}
		return queueLoadedMsg{items: rows}
	}
}

func toggleShuffleCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.ToggleShuffle()
		return playbackControlMsg{action: "shuffle", err: err}
	}
}

func toggleRepeatCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.ToggleRepeat()
		return playbackControlMsg{action: "repeat", err: err}
	}
}

func toggleAutoplayCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.ToggleAutoplay()
		return playbackControlMsg{action: "autoplay", err: err}
	}
}

func nextCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.Next()
		return playbackControlMsg{action: "next", err: err}
	}
}

func previousCmd(client *cider.Client) tea.Cmd {
	return func() tea.Msg {
		err := client.Previous()
		return playbackControlMsg{action: "previous", err: err}
	}
}

func adjustVolumeCmd(client *cider.Client, delta int) tea.Cmd {
	return func() tea.Msg {
		current, err := client.VolumePercent()
		if err != nil {
			return playbackControlMsg{action: "volume", err: err}
		}
		target := max(0, min(100, current+delta))
		err = client.SetVolumePercent(target)
		return playbackControlMsg{action: "volume", volume: target, setVolume: true, err: err}
	}
}

func formatClock(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	total := int(seconds + 0.5)
	min := total / 60
	sec := total % 60
	if sec < 10 {
		return strconv.Itoa(min) + ":0" + strconv.Itoa(sec)
	}
	return strconv.Itoa(min) + ":" + strconv.Itoa(sec)
}

func formatTrackDuration(t music.LegacyTrack) string {
	if t.DurationMS <= 0 {
		return ""
	}
	sec := t.DurationMS / 1000
	min := sec / 60
	rem := sec % 60
	return fmt.Sprintf("%d:%02d", min, rem)
}
