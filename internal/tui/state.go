package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/persist"
)

type persistedState = persist.State

func loadStateCmd() tea.Cmd {
	return func() tea.Msg {
		st, err := loadPersistedState()
		return appStateLoadedMsg{state: st, err: err}
	}
}

type stateWriter struct {
	w persist.Writer
}

func (w *stateWriter) command(st persistedState, quit bool) tea.Cmd {
	revision := w.w.Issue()
	return func() tea.Msg {
		err := w.w.Run(revision, func() error { return persist.Save(st) })
		return stateSavedMsg{err: err, quit: quit}
	}
}

func (m Model) stateGate() persist.Gate {
	return persist.Gate{Loaded: m.stateLoaded, Failed: m.stateLoadFailed, ContextReady: !m.playlistLoading}
}

func (m Model) saveStateCmd() tea.Cmd {
	if !m.stateGate().Allows() {
		return nil
	}
	return m.stateWriter.command(m.snapshotState(), false)
}

func (m Model) quitCmd() tea.Cmd {
	if !m.stateGate().Allows() {
		return tea.Quit
	}
	return m.stateWriter.command(m.snapshotState(), true)
}

func (m Model) snapshotState() persistedState {
	rows, selected := m.centerSongs, m.centerSelected
	if m.searchActive {
		rows, selected = m.playlistCache[m.activePlaylistID], m.playlistSelected
	}
	ids := make([]string, 0, len(rows))
	for _, s := range rows {
		if !isSong(s) {
			continue
		}
		id := strings.TrimSpace(s.ID)
		if id != "" {
			ids = append(ids, id)
		}
	}
	return persistedState{
		SchemaVersion:      1,
		SavedAt:            time.Now().UTC().Format(time.RFC3339),
		ActivePlaylistID:   strings.TrimSpace(m.activePlaylistID),
		ActivePlaylistName: strings.TrimSpace(m.activePlaylistName),
		ActivePlaylistURL:  strings.TrimSpace(m.activePlaylistURL),
		CurrentTrackID:     strings.TrimSpace(m.trackID),
		CenterSelected:     selected,
		ContextTrackIDs:    ids,
	}
}

func stateFilePath() (string, error) { return persist.Path() }

func loadPersistedState() (persistedState, error) { return persist.Load() }

func savePersistedState(st persistedState) error { return persist.Save(st) }
