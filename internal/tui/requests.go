package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/svc"
	"github.com/stiffis/lazycider/internal/svc/playback"
)

type requestResultMsg struct {
	key      string
	revision uint64
	msg      tea.Msg
}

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

func (m *Model) refreshCover() tea.Cmd {
	return m.request("cover", fetchCoverCmd(m.play.Status().Track, m.coverURL, m.coverArt))
}

func (m *Model) refreshLyrics() tea.Cmd {
	m.lyricsTrackID = m.trackID
	m.lyricsDocument = music.Lyrics{}
	m.lyricsFollow = true
	m.lyricsText, m.lyricsErr, m.lyricsTop = "", "", 0
	return m.request("lyrics", fetchLyricsCmd(m.facets.Lyrics, m.trackID, m.track, m.artist, m.album))
}

func (m *Model) startRequests() tea.Cmd {
	return tea.Batch(m.playbackOut(m.play.Start()), m.request("playlists", fetchPlaylistsCmd(m.facets.Library)))
}

func (m *Model) refreshAll() tea.Cmd {
	cmd := m.playbackOut(m.play.Refresh())
	if m.inFlight["playlists"] {
		return cmd
	}
	return tea.Batch(cmd, m.request("playlists", fetchPlaylistsCmd(m.facets.Library)))
}

func (m *Model) do(a playback.Action) tea.Cmd { return m.playbackOut(m.play.Do(a)) }

func (m *Model) syncVisibility() tea.Cmd {
	lyrics := m.rightPanelMode == RightPanelLyrics
	return m.playbackOut(m.play.SetVisibility(playback.Visibility{Queue: !lyrics, Lyrics: lyrics, TermFocus: true}))
}

func (m *Model) playbackOut(out svc.Out) tea.Cmd {
	cmds := []tea.Cmd{out.Cmd}
	applied := false
	for _, ev := range out.Events {
		switch e := ev.(type) {
		case event.TrackChanged:
			if !applied {
				applied = true
				cmds = append(cmds, m.applyPlayback(playbackLoaded(m.play.Status())))
			}
			if art := strings.TrimSpace(e.Track.Art.URL); !m.inFlight["cover"] && (m.coverArt == nil || m.coverURL != art) {
				cmds = append(cmds, m.refreshCover())
			}
		case event.PlaybackChanged:
			if e.Changed&^(music.FieldVolume|music.FieldAutoplay) == 0 {
				m.applySlowFields(e.Status)
			} else if !applied {
				applied = true
				cmds = append(cmds, m.applyPlayback(playbackLoaded(m.play.Status())))
			}
		case event.QueueChanged:
			m.applyQueue(upNextRows(e.Queue), nil)
		case event.QueueFailed:
			m.applyQueue(nil, e.Err)
		case event.ConnectionChanged:
			m.applyConnection(e.Health)
		case event.ControlDone:
			cmds = append(cmds, m.controlDone(e))
		case event.ControlFailed:
			m.statusError = "Playback: " + e.Err.Error()
		case event.LaneChanged:
			m.controlBusy = e.Busy
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) applySlowFields(st music.Status) {
	if st.Known&music.FieldVolume != 0 {
		m.volume, m.volumeKnown = st.Volume, true
	}
	if st.Known&music.FieldAutoplay != 0 {
		m.autoplay, m.autoplayKnown = st.Autoplay, true
	}
}

func (m *Model) applyConnection(h event.Health) {
	if h.Connected {
		m.playbackFailures = 0
		m.ciderConnected = true
		if strings.HasPrefix(m.statusError, "Cider") {
			m.statusError = ""
		}
		return
	}
	m.playbackFailures = h.Failures
	if !m.ciderConnected {
		m.playing = false
	}
	if m.playbackFailures >= 2 {
		m.statusError = "Cider is taking longer than usual · retrying…"
	}
}

func (m *Model) controlDone(e event.ControlDone) tea.Cmd {
	if e.Action == playback.ActPlay.String() && e.Ref.Kind == music.KindSong {
		return m.playItemResult(e.Ref.ID, nil)
	}
	m.statusError = ""
	return nil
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
	ref, err := songRef(m.centerSongs[m.centerSelected])
	if err != nil {
		m.statusError = "Playback: " + err.Error()
		return nil
	}
	return m.do(playback.Action{Kind: playback.ActPlay, Req: music.PlayRequest{Item: ref}})
}

func (m *Model) playActivePlaylist() tea.Cmd {
	if m.activePlaylistID == "" {
		return nil
	}
	id := strings.TrimSpace(m.activePlaylistID)
	if id == "" {
		m.statusError = "Playback: " + errMissingItemID.Error()
		return nil
	}
	return m.do(playback.Action{Kind: playback.ActPlay, Req: music.PlayRequest{Item: music.ItemRef{Kind: music.KindPlaylist, Origin: music.OriginLibrary, ID: id}}})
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
