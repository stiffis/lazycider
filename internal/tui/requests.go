package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/music"
)

type requestResultMsg struct {
	key      string
	revision uint64
	msg      tea.Msg
}

// Only the most recently requested result for each area may update the model.
func (m *Model) request(key string, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	m.requests[key]++
	revision := m.requests[key]
	m.inFlight[key] = true
	return func() tea.Msg { return requestResultMsg{key, revision, cmd()} }
}

func (m *Model) invalidate(keys ...string) {
	for _, key := range keys {
		m.requests[key]++
		delete(m.inFlight, key)
	}
}

func (m *Model) refreshPlayback() tea.Cmd {
	return m.request("playback", fetchPlaybackCmd(m.facets.Player))
}

func (m *Model) refreshCover() tea.Cmd {
	return m.request("cover", fetchCoverCmd(m.facets.Player, m.coverURL, m.coverArt))
}

func (m *Model) refreshQueue() tea.Cmd {
	return m.request("queue", fetchQueueCmd(m.facets.Queue, m.trackID))
}

func (m *Model) refreshLyrics() tea.Cmd {
	m.lyricsTrackID = m.trackID
	m.lyricsDocument = music.Lyrics{}
	m.lyricsFollow = true
	m.lyricsText, m.lyricsErr, m.lyricsTop = "", "", 0
	return m.request("lyrics", fetchLyricsCmd(m.facets.Lyrics, m.trackID, m.track, m.artist, m.album))
}

func (m *Model) startRequests() tea.Cmd {
	return tea.Batch(m.refreshPlayback(), m.refreshCover(), m.refreshQueue(), m.request("playlists", fetchPlaylistsCmd(m.facets.Library)))
}

type requestTickMsg struct {
	key      string
	revision uint64
}

func pollTick(key string, revision uint64) tea.Cmd {
	var interval time.Duration
	switch key {
	case "playback":
		interval = playbackPollInterval
	case "cover":
		interval = coverPollInterval
	case "queue":
		interval = queuePollInterval
	default:
		return nil
	}
	return tea.Tick(interval, func(time.Time) tea.Msg { return requestTickMsg{key, revision} })
}

// Mutating requests run in keypress order, including volume read/modify/write.
func (m *Model) control(cmd tea.Cmd) tea.Cmd {
	if m.controlBusy {
		m.controlQueue = append(m.controlQueue, cmd)
		return nil
	}
	m.controlBusy = true
	m.invalidate("playback", "cover", "queue")
	return m.request("control", cmd)
}

func (m *Model) openPlaylist() tea.Cmd {
	p, ok := m.selectedPlaylist()
	if !ok {
		return nil
	}
	m.invalidate("center", "detail")
	m.clearSearchContext()
	m.activePlaylistID, m.activePlaylistName, m.activePlaylistURL = p.ID, p.Name, p.URL
	m.focus, m.centerTitle = PanelCenter, "Playlist · "+p.Name
	m.centerSelected, m.centerTop, m.restoreCenterSelected = 0, 0, -1
	m.heroSelected = true
	m.centerSongs = []centerSongRow{{Title: "Loading playlist…", Artist: p.Name}}
	m.playlistLoading = true
	m.playlistSelected = 0
	m.playlistArt = nil
	return tea.Batch(m.request("center", fetchPlaylistTracksCmd(m.facets.Library, p.Name, p.ID)), m.request("playlist-art", fetchPlaylistArtCmd(p.ID, p.ArtworkURL)))
}

func (m *Model) playSelected() tea.Cmd {
	if _, ok := m.selectedCenterTrackID(); !ok {
		return nil
	}
	return m.control(playSongCmd(m.facets.Starter, m.centerSongs[m.centerSelected]))
}

func (m *Model) playActivePlaylist() tea.Cmd {
	if m.activePlaylistID == "" {
		return nil
	}
	return m.control(playPlaylistCmd(m.facets.Starter, m.activePlaylistID))
}

func (m *Model) openCatalogDetail(row centerSongRow) tea.Cmd {
	kind := strings.TrimSpace(row.Kind)
	if kind == "" || kind == "songs" || kind == "library-songs" || strings.TrimSpace(row.ID) == "" {
		return nil
	}
	m.beginCatalogDetail(row)
	return tea.Batch(
		m.request("detail", fetchSearchDetailCmd(m.facets.Catalog, kind, row.ID)),
		m.request("detail-art", fetchCatalogDetailArtCmd(kind, row.ID, row.ArtworkURL)),
	)
}
