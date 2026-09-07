package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStateSavesAreAtomicOrderedAndPrivate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := savePersistedState(persistedState{ActivePlaylistID: "initial"}); err != nil {
		t.Fatal(err)
	}
	path, _ := stateFilePath()
	os.Chmod(path, 0644)
	os.Chmod(filepath.Dir(path), 0755)
	w := &stateWriter{}
	old := w.command(persistedState{ActivePlaylistID: "old"}, false)
	current := w.command(persistedState{ActivePlaylistID: "current"}, false)
	if msg := current().(stateSavedMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	old()
	st, err := loadPersistedState()
	if err != nil || st.ActivePlaylistID != "current" {
		t.Fatalf("older save replaced current: %+v %v", st, err)
	}
	for _, p := range []string{path, filepath.Dir(path)} {
		info, _ := os.Stat(p)
		want := os.FileMode(0600)
		if info.IsDir() {
			want = 0700
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s permissions %o", p, info.Mode().Perm())
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		cmd := w.command(persistedState{ActivePlaylistID: "concurrent"}, false)
		wg.Add(1)
		go func() { defer wg.Done(); cmd() }()
	}
	for i := 0; i < 100; i++ {
		b, err := os.ReadFile(path)
		if err != nil || !json.Valid(b) {
			t.Errorf("reader saw incomplete JSON: %v", err)
			break
		}
	}
	wg.Wait()
}

func TestStateSaveFailureIsVisibleAndDoesNotQuit(t *testing.T) {
	base := t.TempDir()
	blocked := filepath.Join(base, "file")
	os.WriteFile(blocked, []byte("x"), 0600)
	t.Setenv("XDG_CONFIG_HOME", blocked)
	m := readyModel()
	m.state = StateCommand
	m.cmdInput = ":q"
	m.statusError = "Cider: offline"
	next, cmd := m.Update(m.quitCmd()())
	if cmd != nil || next.(Model).stateError == "" || next.(Model).state != StateNormal {
		t.Fatal("failed save silently quit")
	}
}
