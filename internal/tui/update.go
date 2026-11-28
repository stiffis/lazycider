package tui

import (
	"github.com/stiffis/lazycider/internal/music"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) Init() tea.Cmd { return loadStateCmd() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case animationTickMsg:
		m.karaokeTicking = false
		m.animationAt = time.Time(msg)
		return m, m.startKaraokeTick()
	case requestResultMsg:
		if m.requests[msg.key] != msg.revision {
			return m, nil
		}
		delete(m.inFlight, msg.key)
		if msg.key == "control" {
			m.controlBusy = false
		}
		next, cmd := m.Update(msg.msg)
		m = next.(Model)
		if msg.key == "control" && len(m.controlQueue) > 0 {
			queued := m.controlQueue[0]
			m.controlQueue = m.controlQueue[1:]
			follow := m.control(queued)
			cmd := tea.Batch(cmd, follow)
			return m, cmd
		}
		if msg.key == "control" {
			cmd = tea.Batch(cmd, m.refreshPlayback(), m.refreshCover(), m.refreshQueue())
		}
		cmd = tea.Batch(cmd, pollTick(msg.key, msg.revision))
		return m, cmd
	case requestTickMsg:
		if m.requests[msg.key] != msg.revision || m.inFlight[msg.key] || m.controlBusy {
			return m, nil
		}
		var cmd tea.Cmd
		switch msg.key {
		case "playback":
			cmd = m.refreshPlayback()
		case "cover":
			cmd = m.refreshCover()
		case "queue":
			cmd = m.refreshQueue()
		}
		return m, cmd
	case stateSavedMsg:
		if msg.err != nil {
			m.stateError = "Could not save state: " + msg.err.Error()
			m.state, m.cmdInput = StateNormal, ""
			return m, nil
		}
		m.stateError = ""
		if msg.quit {
			return m, tea.Quit
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if !m.playlistHeroVisible() {
			m.heroSelected = false
		}
		l := m.layoutInfo()
		m.ensureUpNextViewport(upNextVisibleItems(l.rightQueueHeight))
		lyricsLines := m.lyricsBodyLines(l.rightWidth)
		m.ensureLyricsViewport(lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
		m.ensureLeftViewport(leftVisibleItems(l.panelHeight))
		m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
		m.ensureSearchDetailViewport(searchDetailVisibleItems(l.panelHeight))
		return m, nil

	case appStateLoadedMsg:
		if m.stateLoaded {
			return m, nil
		}
		m.stateLoaded = true
		if msg.err != nil {
			if !os.IsNotExist(msg.err) {
				m.stateLoadFailed = true
				m.stateError = "Could not load state: " + msg.err.Error()
			}
			cmd := m.startRequests()
			return m, cmd
		}
		m.activePlaylistID = strings.TrimSpace(msg.state.ActivePlaylistID)
		m.activePlaylistName = strings.TrimSpace(msg.state.ActivePlaylistName)
		if m.activePlaylistName != "" && strings.TrimSpace(msg.state.ActivePlaylistURL) != "" {
			m.activePlaylistURL = strings.TrimSpace(msg.state.ActivePlaylistURL)
		}
		if strings.TrimSpace(msg.state.CurrentTrackID) != "" {
			m.trackID = strings.TrimSpace(msg.state.CurrentTrackID)
		}
		if len(msg.state.ContextTrackIDs) > 0 {
			restored := make([]centerSongRow, 0, len(msg.state.ContextTrackIDs))
			for i, id := range msg.state.ContextTrackIDs {
				id = strings.TrimSpace(id)
				if id == "" {
					continue
				}
				restored = append(restored, centerSongRow{ID: id, Title: "Track " + strconv.Itoa(i+1), Artist: "Restored context", Kind: "library-songs"})
			}
			if len(restored) > 0 {
				m.centerSongs = restored
				m.centerSelected = msg.state.CenterSelected
				l := m.layoutInfo()
				m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
			}
		}
		if m.activePlaylistName != "" {
			m.centerTitle = "Playlist · " + m.activePlaylistName
		}
		if m.activePlaylistID != "" {
			m.restoreCenterSelected = msg.state.CenterSelected
			m.playlistLoading = true
			m.playlistSelected = msg.state.CenterSelected
			cmd := tea.Batch(m.startRequests(), m.request("center", fetchPlaylistTracksCmd(m.facets.Library, m.activePlaylistName, m.activePlaylistID)))
			return m, cmd
		}
		cmd := m.startRequests()
		return m, cmd

	case searchSongsLoadedMsg:
		m.heroSelected = false
		m.catalogDetailActive = false
		m.catalogDetailLoading = false
		m.catalogDetailArt = nil
		if msg.err != nil {
			m.searchActive = true
			m.searchQuery = strings.TrimSpace(msg.query)
			m.searchSections = []searchSection{{Title: "Songs (0)", Expanded: true, Songs: nil}, {Title: "Artists (0)", Expanded: true, Songs: nil}, {Title: "Albums (0)", Expanded: true, Songs: nil}, {Title: "Playlists (0)", Expanded: true, Songs: nil}}
			m.rebuildCenterFromSearch()
			m.setSearchDetail("Detail", []string{"Search failed", msg.err.Error()})
			m.centerTitle = "Search · " + msg.query
			m.centerSelected = 0
			m.centerTop = 0
			l := m.layoutInfo()
			m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
			m.ensureSearchDetailViewport(searchDetailVisibleItems(l.panelHeight))
			m.focus = PanelCenter
			return m, nil
		}

		m.searchActive = true
		m.searchQuery = strings.TrimSpace(msg.query)
		m.searchSections = append([]searchSection(nil), msg.sections...)
		m.rebuildCenterFromSearch()
		m.setSearchDetail("Detail", []string{"Select a result and press Enter"})
		m.centerTitle = "Search · " + msg.query
		m.centerSelected = 0
		if len(m.centerSongs) > 1 {
			m.centerSelected = 1
		}
		m.centerTop = 0
		l := m.layoutInfo()
		m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
		m.ensureSearchDetailViewport(searchDetailVisibleItems(l.panelHeight))
		m.focus = PanelCenter
		return m, nil

	case searchDetailLoadedMsg:
		if !m.searchActive || !m.catalogDetailActive || msg.kind != m.catalogDetailKind || msg.id != m.catalogDetailID {
			return m, nil
		}
		if msg.err != nil {
			m.catalogDetailLoading = false
			m.centerTitle = catalogTrackListTitle(m.catalogDetailKind, m.catalogDetailTitle)
			m.centerSongs = []centerSongRow{{Title: "Could not load this item", Artist: msg.err.Error()}}
			m.centerSelected, m.centerTop = 0, 0
			m.statusError = "Catalog: " + msg.err.Error()
			l := m.layoutInfo()
			m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
			return m, nil
		}
		detail := msg.detail
		if title := strings.TrimSpace(detail.Title); title != "" {
			m.catalogDetailTitle = title
		}
		if subtitle := strings.TrimSpace(detail.Subtitle); subtitle != "" {
			m.catalogDetailSubtitle = subtitle
		}
		m.catalogDetailLoading = false
		m.centerTitle = catalogTrackListTitle(m.catalogDetailKind, m.catalogDetailTitle)
		m.centerSongs = centerRowsFromTracks(detail.Tracks, "No songs available", m.catalogDetailTitle)
		m.centerSelected, m.centerTop = 0, 0
		m.statusError = ""
		l := m.layoutInfo()
		m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
		m.focus = PanelCenter
		artURL := strings.TrimSpace(detail.ArtworkURL)
		if artURL != "" && artURL != m.catalogDetailArtURL {
			m.catalogDetailArtURL = artURL
			m.catalogDetailArt = nil
			return m, m.request("detail-art", fetchCatalogDetailArtCmd(m.catalogDetailKind, m.catalogDetailID, artURL))
		}
		return m, nil

	case playbackLoadedMsg:
		prevTrackID := strings.TrimSpace(m.trackID)

		if msg.err == nil {
			m.playbackFailures = 0
			m.ciderConnected = true
			m.trackID = strings.TrimSpace(msg.trackID)
			if strings.HasPrefix(m.statusError, "Cider") {
				m.statusError = ""
			}
			m.track, m.artist, m.album = strings.TrimSpace(msg.track), strings.TrimSpace(msg.artist), strings.TrimSpace(msg.album)
			if m.track == "" {
				m.track = "Nothing playing"
			}
			if msg.volumeKnown {
				m.volume, m.volumeKnown = msg.volume, true
			}
			m.shuffle = msg.shuffleMode != 0
			m.repeat = msg.repeatMode
			if msg.autoplayKnown {
				m.autoplay = msg.autoplay
				m.autoplayKnown = true
			}
			if msg.playingKnown {
				m.playing = msg.playing
			}
			m.animationAt = time.Now()
			if msg.valid {
				if msg.current != "" {
					m.current = msg.current
				}
				if msg.total != "" {
					m.total = msg.total
				}
				m.progress = msg.progress
				m.positionSec, m.durationSec = msg.currentSec, msg.totalSec
				m.positionAt = msg.observedAt
				if m.positionAt.IsZero() {
					m.positionAt = time.Now()
				}
			}

			if !msg.valid {
				m.current, m.total, m.progress = "0:00", "0:00", 0
				m.positionSec, m.durationSec = 0, 0
			}
			trackChanged := m.trackID != prevTrackID
			var cmds []tea.Cmd
			if trackChanged {
				m.invalidate("lyrics", "cover", "queue")
				m.lyricsTrackID, m.lyricsText, m.lyricsErr, m.lyricsTop = "", "", "", 0
				m.lyricsDocument = music.Lyrics{}
				m.lyricsFollow = true
				m.coverPath, m.coverURL = "", ""
				m.coverArt = nil
				m.coverW, m.coverH = 0, 0
				cmds = append(cmds, m.refreshCover(), m.refreshQueue(), m.saveStateCmd())
			}
			if m.rightPanelMode == RightPanelLyrics && m.trackID != "" && (m.lyricsTrackID != m.trackID || (m.lyricsText == "" && m.lyricsErr == "" && !m.inFlight["lyrics"])) {
				cmds = append(cmds, m.refreshLyrics())
			}
			cmds = append(cmds, m.startKaraokeTick())

			cmd := tea.Batch(cmds...)
			return m, cmd

		} else {
			m.playbackFailures++
			if !m.ciderConnected {
				m.playing = false
			}
			if m.playbackFailures >= 2 {
				m.statusError = "Cider is taking longer than usual · retrying…"
			}
		}
		return m, nil

	case playItemResultMsg:
		if msg.err == nil && strings.TrimSpace(msg.trackID) != "" {
			m.statusError = ""
			return m, m.saveStateCmd()
		}
		if msg.err != nil {
			m.statusError = "Playback: " + msg.err.Error()
		}
		return m, nil

	case queueLoadedMsg:
		if msg.err == nil {
			m.queueError = ""
			selectedID := ""
			if m.upNextSelected >= 0 && m.upNextSelected < len(m.upNext) {
				selectedID = m.upNext[m.upNextSelected].ID
			}
			m.upNext = append([]upNextRow(nil), msg.items...)
			if selectedID != "" {
				for i, row := range m.upNext {
					if row.ID == selectedID {
						m.upNextSelected = i
						break
					}
				}
			}
			l := m.layoutInfo()
			m.ensureUpNextViewport(upNextVisibleItems(l.rightQueueHeight))
		} else {
			m.queueError = msg.err.Error()
		}
		return m, nil

	case playbackControlMsg:
		if msg.err == nil {
			m.statusError = ""
			if msg.setVolume {
				m.volume = msg.volume
				m.volumeKnown = true
			}
			return m, nil
		}
		m.statusError = "Playback: " + msg.err.Error()
		return m, nil

	case playlistsLoadedMsg:
		if msg.err != nil {
			m.statusError = "Could not load playlists: " + msg.err.Error()
			return m, nil
		}
		m.playlists = append(m.playlists[:0], msg.playlists...)
		if strings.HasPrefix(m.statusError, "Could not load playlists:") {
			m.statusError = ""
		}
		names := make([]string, 0, len(m.playlists))
		for _, p := range m.playlists {
			names = append(names, p.Name)
		}
		for i := range m.leftModules {
			if m.leftModules[i].Name == "Playlists" {
				m.leftModules[i].Items = names
			}
		}
		if m.activePlaylistID == "" && !m.searchActive && len(m.playlists) > 0 {
			m.focus = PanelLeft
			m.leftSelected = 1
		}
		m.ensureLeftViewport(leftVisibleItems(m.layoutInfo().panelHeight))
		for _, p := range m.playlists {
			if p.ID == m.activePlaylistID && m.playlistArt == nil {
				return m, m.request("playlist-art", fetchPlaylistArtCmd(p.ID, p.ArtworkURL))
			}
		}
		return m, nil

	case playlistTracksLoadedMsg:
		if msg.id != m.activePlaylistID || m.searchActive {
			return m, nil
		}
		m.clearSearchContext()
		if msg.err != nil {
			m.centerSongs = []centerSongRow{{Title: "Could not load playlist", Artist: msg.err.Error()}}
			return m, nil
		} else {
			m.centerSongs = append([]centerSongRow(nil), msg.songs...)
			m.playlistCache[msg.id] = append([]centerSongRow(nil), msg.songs...)
			m.playlistLoading = false
		}
		m.centerSelected = 0
		m.centerTop = 0
		l := m.layoutInfo()
		m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
		if m.restoreCenterSelected >= 0 && len(m.centerSongs) > 0 {
			if m.restoreCenterSelected >= len(m.centerSongs) {
				m.centerSelected = len(m.centerSongs) - 1
			} else {
				m.centerSelected = m.restoreCenterSelected
			}
			m.restoreCenterSelected = -1
			m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
		}
		cmd := tea.Batch(m.refreshQueue(), m.saveStateCmd())
		return m, cmd

	case coverLoadedMsg:
		if msg.trackID != m.trackID {
			return m, nil
		}
		if msg.err != nil {
			m.coverErr = msg.err.Error()
			return m, nil
		}
		m.coverArt = msg.display
		m.coverURL, m.coverPath, m.coverW, m.coverH = msg.coverURL, msg.coverPath, msg.coverW, msg.coverH
		m.coverErr = ""
		return m, nil

	case lyricsLoadedMsg:
		if msg.trackID != m.trackID || msg.trackID != m.lyricsTrackID {
			return m, nil
		}
		if msg.err != nil {
			m.lyricsErr = msg.err.Error()
			m.lyricsTop = 0
			return m, nil
		}
		m.lyricsText = msg.text
		m.lyricsDocument = msg.document
		m.lyricsFollow = true
		m.lyricsErr = ""
		m.lyricsTop = 0
		l := m.layoutInfo()
		lyricsLines := m.lyricsBodyLines(l.rightWidth)
		m.ensureLyricsViewport(lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
		return m, m.startKaraokeTick()

	case playlistArtLoadedMsg:
		if msg.id == m.activePlaylistID && msg.err == nil {
			m.playlistArt = msg.display
		}
		return m, nil

	case catalogDetailArtLoadedMsg:
		if !m.catalogDetailActive || msg.kind != m.catalogDetailKind || msg.id != m.catalogDetailID || strings.TrimSpace(msg.url) != m.catalogDetailArtURL {
			return m, nil
		}
		if msg.err == nil {
			m.catalogDetailArt = msg.display
		}
		return m, nil

	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	return m, nil
}
