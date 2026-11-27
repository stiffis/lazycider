package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTERM01_TruncateDisplaySanitizesBeforeMeasuring(t *testing.T) {
	in := "Name\x1b]52;c;SGVsbG8=\x07\u009b2J\u202e\U0010eeee tail"
	for _, w := range []int{3, 8, 40} {
		got := truncateDisplay(in, w)
		if strings.ContainsAny(got, "\x1b\x07\u009b\u202e\U0010eeee") {
			t.Errorf("truncateDisplay(%q, %d) = %q keeps a control rune", in, w, got)
		}
	}
	if got := truncateDisplay(in, 40); got != "Name]52;c;SGVsbG8=2J tail" {
		t.Errorf("truncateDisplay kept or lost the wrong runes: %q", got)
	}
	if got := sanitizeDisplay("a\tb\nc"); got != "a b c" {
		t.Errorf("sanitizeDisplay = %q", got)
	}
}

func TestSECFS01_LoadPersistedStateCleansPlaylistName(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := stateFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(persistedState{SchemaVersion: 1, ActivePlaylistName: "  Evil\x1b]0;pwned\x07\u202e  name " + strings.Repeat("x", 600)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := loadPersistedState()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(st.ActivePlaylistName, "Evil]0;pwned name x") || len([]rune(st.ActivePlaylistName)) != 512 {
		t.Fatalf("ActivePlaylistName = %q (%d runes)", st.ActivePlaylistName, len([]rune(st.ActivePlaylistName)))
	}
}
