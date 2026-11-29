package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/svc/playback"
	"strings"
)

func (m Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, m.quitCmd()
	}
	if !m.stateLoaded {
		return m, nil
	}
	m.play.NoteInput()
	switch m.state {
	case StateNormal:
		key := msg.String()
		if key != "g" {
			m.pendingG = false
		}
		switch key {
		case ":":
			m.state = StateCommand
			m.cmdInput = ":"
		case "ctrl+s":
			m.searchPrevFocus = m.focus
			m.state = StateSearch
			m.cmdInput = ""
			m.focus = PanelLeft
		case "ctrl+h", "ctrl+k":
			switch m.focus {
			case PanelRight:
				if m.searchResultsVisible() {
					m.focus = PanelCenterDetail
				} else {
					m.focus = PanelCenter
				}
			case PanelCenterDetail:
				m.focus = PanelCenter
			case PanelCenter:
				m.focus = PanelLeft
			}
		case "ctrl+l", "ctrl+j":
			switch m.focus {
			case PanelLeft:
				m.focus = PanelCenter
			case PanelCenter:
				if m.searchResultsVisible() {
					m.focus = PanelCenterDetail
				} else {
					m.focus = PanelRight
				}
			case PanelCenterDetail:
				m.focus = PanelRight
			}
		case "j", "down":
			if m.focus == PanelLeft {
				l := m.layoutInfo()
				m.moveLeftSelection(1, leftVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenter {
				l := m.layoutInfo()
				m.moveCenterSelection(1, m.centerVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenterDetail && m.searchActive {
				l := m.layoutInfo()
				m.moveSearchDetail(1, searchDetailVisibleItems(l.panelHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelCover {
				l := m.layoutInfo()
				m.moveUpNextSelection(1, upNextVisibleItems(l.rightQueueHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelLyrics {
				l := m.layoutInfo()
				lyricsLines := m.lyricsBodyLines(l.rightWidth)
				m.lyricsFollow = false
				m.moveLyricsScroll(1, lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
			}
		case "k", "up":
			if m.focus == PanelLeft {
				l := m.layoutInfo()
				m.moveLeftSelection(-1, leftVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenter {
				l := m.layoutInfo()
				m.moveCenterSelection(-1, m.centerVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenterDetail && m.searchActive {
				l := m.layoutInfo()
				m.moveSearchDetail(-1, searchDetailVisibleItems(l.panelHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelCover {
				l := m.layoutInfo()
				m.moveUpNextSelection(-1, upNextVisibleItems(l.rightQueueHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelLyrics {
				l := m.layoutInfo()
				lyricsLines := m.lyricsBodyLines(l.rightWidth)
				m.lyricsFollow = false
				m.moveLyricsScroll(-1, lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
			}
		case "enter":
			if m.focus == PanelLeft {
				if _, ok := m.selectedPlaylist(); ok {
					cmd := m.openPlaylist()
					return m, cmd
				}
				l := m.layoutInfo()
				m.toggleLeftModuleAtSelection(leftVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenter {
				if m.heroSelected && m.playlistHeroVisible() {
					return m, m.playActivePlaylist()
				}
				if m.searchResultsVisible() && len(m.centerSongs) > 0 && m.centerSelected >= 0 && m.centerSelected < len(m.centerSongs) {
					if m.centerSongs[m.centerSelected].IsModule {
						l := m.layoutInfo()
						m.toggleCenterSearchModuleAtSelection(m.centerVisibleItems(l.panelHeight))
						return m, nil
					}
					row := m.centerSongs[m.centerSelected]
					kind := strings.TrimSpace(row.Kind)
					if kind != "" && kind != "songs" && kind != "library-songs" {
						return m, m.openCatalogDetail(row)
					}
				}
				if _, ok := m.selectedCenterTrackID(); ok {
					cmd := m.playSelected()
					return m, cmd
				}
			}
		case "l":
			if m.focus == PanelLeft {
				if _, ok := m.selectedPlaylist(); ok {
					cmd := m.openPlaylist()
					return m, cmd
				}
				l := m.layoutInfo()
				m.expandLeftModuleAtSelection(leftVisibleItems(l.panelHeight))
			}
			if m.focus == PanelCenter && m.heroSelected && m.playlistHeroVisible() {
				return m, m.playActivePlaylist()
			}
			if m.focus == PanelCenter && m.searchResultsVisible() {
				if row, ok := m.selectedCenterSearchRow(); ok && !row.IsModule {
					kind := strings.TrimSpace(row.Kind)
					if kind != "" && kind != "songs" && kind != "library-songs" {
						return m, m.openCatalogDetail(row)
					}
				}
				l := m.layoutInfo()
				m.setCenterSearchModuleExpandedAtSelection(true, m.centerVisibleItems(l.panelHeight))
			}
		case "h":
			if m.catalogDetailActive && (m.focus == PanelCenter || m.focus == PanelCenterDetail) {
				m.closeCatalogDetail()
				return m, nil
			}
			if m.focus == PanelLeft {
				l := m.layoutInfo()
				m.collapseLeftModuleAtSelection(leftVisibleItems(l.panelHeight))
			}
			if m.focus == PanelCenter && m.searchResultsVisible() {
				l := m.layoutInfo()
				m.setCenterSearchModuleExpandedAtSelection(false, m.centerVisibleItems(l.panelHeight))
			}
		case "g":
			if !m.pendingG {
				m.pendingG = true
				return m, nil
			}
			m.pendingG = false
			l := m.layoutInfo()
			if m.focus == PanelLeft {
				m.leftSelected = 0
				m.ensureLeftViewport(leftVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenter {
				m.centerSelected = 0
				m.heroSelected = m.playlistHeroVisible()
				m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
			} else if m.focus == PanelCenterDetail && m.searchActive {
				m.searchDetailTop = 0
				m.ensureSearchDetailViewport(searchDetailVisibleItems(l.panelHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelCover {
				m.upNextSelected = 0
				m.ensureUpNextViewport(upNextVisibleItems(l.rightQueueHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelLyrics {
				m.lyricsFollow = false
				m.lyricsTop = 0
				lyricsLines := m.lyricsBodyLines(l.rightWidth)
				m.ensureLyricsViewport(lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
			}
		case "G":
			l := m.layoutInfo()
			if m.focus == PanelLeft {
				rows := m.leftVisibleRows()
				if len(rows) > 0 {
					m.leftSelected = len(rows) - 1
					m.ensureLeftViewport(leftVisibleItems(l.panelHeight))
				}
			} else if m.focus == PanelCenter {
				m.heroSelected = false
				if len(m.centerSongs) > 0 {
					m.centerSelected = len(m.centerSongs) - 1
					m.ensureCenterViewport(m.centerVisibleItems(l.panelHeight))
				}
			} else if m.focus == PanelCenterDetail && m.searchActive {
				m.searchDetailTop = len(m.searchDetailLines)
				m.ensureSearchDetailViewport(searchDetailVisibleItems(l.panelHeight))
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelCover {
				if len(m.upNext) > 0 {
					m.upNextSelected = len(m.upNext) - 1
					m.ensureUpNextViewport(upNextVisibleItems(l.rightQueueHeight))
				}
			} else if m.focus == PanelRight && m.rightPanelMode == RightPanelLyrics {
				lyricsLines := m.lyricsBodyLines(l.rightWidth)
				m.ensureLyricsViewport(lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
				m.lyricsFollow = false
				m.lyricsTop = len(lyricsLines)
				m.ensureLyricsViewport(lyricsVisibleItems(l.rightQueueHeight), len(lyricsLines))
			}
		case "f":
			if m.rightPanelMode == RightPanelLyrics {
				m.lyricsFollow = true
				return m, m.startKaraokeTick()
			}
		case "r":
			if m.rightPanelMode == RightPanelLyrics {
				cmd := tea.Batch(m.refreshAll(), m.refreshLyrics())
				return m, cmd
			}
			cmd := m.refreshAll()
			return m, cmd
		case "n", "p":
			act := playback.Action{Kind: playback.ActNext}
			if key == "p" {
				act.Kind = playback.ActPrevious
			}
			cmd := m.do(act)
			return m, cmd
		case " ":
			cmd := m.do(playback.Action{Kind: playback.ActPlayPause})
			return m, cmd
		case "+", "=":
			cmd := m.do(playback.Action{Kind: playback.ActVolume, Delta: 5})
			return m, cmd
		case "-", "_":
			cmd := m.do(playback.Action{Kind: playback.ActVolume, Delta: -5})
			return m, cmd
		case "s":
			cmd := m.do(playback.Action{Kind: playback.ActToggleShuffle})
			return m, cmd
		case "e":
			cmd := m.do(playback.Action{Kind: playback.ActCycleRepeat})
			return m, cmd
		case "a":
			cmd := m.do(playback.Action{Kind: playback.ActToggleAutoplay})
			return m, cmd
		case "y":
			if m.rightPanelMode == RightPanelLyrics {
				m.rightPanelMode = RightPanelCover
				m.lyricsErr = ""
				l := m.layoutInfo()
				m.ensureUpNextViewport(upNextVisibleItems(l.rightQueueHeight))
				return m, m.syncVisibility()
			}

			m.rightPanelMode = RightPanelLyrics
			m.lyricsFollow = true
			vis := m.syncVisibility()
			if m.lyricsTrackID == m.trackID && (m.lyricsText != "" || m.inFlight["lyrics"]) {
				return m, tea.Batch(vis, m.startKaraokeTick())
			}
			cmd := m.refreshLyrics()
			return m, tea.Batch(vis, cmd)
		case "esc":
			if m.catalogDetailActive {
				m.closeCatalogDetail()
				return m, nil
			}
		}
	case StateCommand:
		switch msg.String() {
		case "enter":
			switch m.cmdInput {
			case ":q":
				return m, m.quitCmd()
			}
			m.state = StateNormal
			m.cmdInput = ""
		case "esc":
			m.state = StateNormal
			m.cmdInput = ""
		case "backspace":
			if len(m.cmdInput) > 0 {
				r := []rune(m.cmdInput)
				m.cmdInput = string(r[:len(r)-1])
			}
		default:
			if runes := []rune(msg.String()); len(runes) == 1 {
				m.cmdInput += msg.String()
			}
		}
	case StateSearch:
		switch msg.String() {
		case "enter":
			q := strings.TrimSpace(m.cmdInput)
			if !m.searchActive {
				m.playlistSelected = m.centerSelected
			}
			m.state = StateNormal
			m.cmdInput = ""
			m.focus = m.searchPrevFocus
			m.invalidate("center", "detail", "detail-art")
			m.searchActive = true
			m.catalogDetailActive = false
			m.catalogDetailLoading = false
			m.catalogDetailKind = ""
			m.catalogDetailID = ""
			m.catalogDetailTitle = ""
			m.catalogDetailSubtitle = ""
			m.catalogDetailArtURL = ""
			m.catalogDetailArt = nil
			m.heroSelected = false
			m.searchQuery = q
			m.centerTitle = "Search · " + q
			m.centerSongs = []centerSongRow{{Title: "Searching…"}}
			m.centerTop, m.centerSelected = 0, 0
			m.setSearchDetail("Detail", []string{"Searching…"})
			cmd := m.request("center", searchSongsCmd(m.facets.Catalog, q))
			return m, cmd
		case "esc":
			m.state = StateNormal
			m.cmdInput = ""
			m.focus = m.searchPrevFocus
		case "backspace":
			if len(m.cmdInput) > 0 {
				r := []rune(m.cmdInput)
				m.cmdInput = string(r[:len(r)-1])
			}
		default:
			if runes := []rune(msg.String()); len(runes) == 1 {
				m.cmdInput += msg.String()
			}
		}
	}
	return m, nil
}
