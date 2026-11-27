package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stiffis/lazycider/internal/text"
)

type persistedState struct {
	SchemaVersion      int      `json:"schemaVersion"`
	SavedAt            string   `json:"savedAt"`
	ActivePlaylistID   string   `json:"activePlaylistId"`
	ActivePlaylistName string   `json:"activePlaylistName"`
	ActivePlaylistURL  string   `json:"activePlaylistUrl"`
	CurrentTrackID     string   `json:"currentTrackId"`
	CenterSelected     int      `json:"centerSelected"`
	ContextTrackIDs    []string `json:"contextTrackIds"`
}

func loadStateCmd() tea.Cmd {
	return func() tea.Msg {
		st, err := loadPersistedState()
		return appStateLoadedMsg{state: st, err: err}
	}
}

// Commands may finish out of order. Only the newest successful save wins.
type stateWriter struct {
	mu      sync.Mutex
	issued  atomic.Uint64
	written uint64
}

func (w *stateWriter) command(st persistedState, quit bool) tea.Cmd {
	revision := w.issued.Add(1)
	return func() tea.Msg {
		w.mu.Lock()
		defer w.mu.Unlock()
		if revision <= w.written {
			return stateSavedMsg{quit: quit}
		}
		err := savePersistedState(st)
		if err == nil {
			w.written = revision
		}
		return stateSavedMsg{err: err, quit: quit}
	}
}

func (m Model) saveStateCmd() tea.Cmd {
	if !m.stateLoaded || m.stateLoadFailed || m.playlistLoading {
		return nil
	}
	return m.stateWriter.command(m.snapshotState(), false)
}

func (m Model) quitCmd() tea.Cmd {
	if !m.stateLoaded || m.stateLoadFailed || m.playlistLoading {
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

func stateFilePath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "lazycider", "state.json"), nil
}

func loadPersistedState() (persistedState, error) {
	path, err := stateFilePath()
	if err != nil {
		return persistedState{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return persistedState{}, err
	}
	var st persistedState
	if err := json.Unmarshal(b, &st); err != nil {
		return persistedState{}, err
	}
	if st.SchemaVersion > 1 {
		return persistedState{}, fmt.Errorf("unsupported state schema %d", st.SchemaVersion)
	}
	if st.CenterSelected < 0 {
		st.CenterSelected = 0
	}
	st.ActivePlaylistName = text.Clean(st.ActivePlaylistName, text.MaxName)
	return st, nil
}

func savePersistedState(st persistedState) error {
	path, err := stateFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
