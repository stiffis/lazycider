package tui_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/persist"
	core "github.com/stiffis/lazycider/internal/text"
	ui "github.com/stiffis/lazycider/internal/ui/text"
)

func TestTERM01_TruncateDisplaySanitizesBeforeMeasuring(t *testing.T) {
	in := "Name\x1b]52;c;SGVsbG8=\x07\u009b2J\u202e\U0010eeee tail"
	for _, w := range []int{3, 8, 40} {
		got := ui.Truncate(in, w)
		if strings.ContainsAny(got, "\x1b\x07\u009b\u202e\U0010eeee") {
			t.Errorf("truncateDisplay(%q, %d) = %q keeps a control rune", in, w, got)
		}
	}
	if got := ui.Truncate(in, 40); got != "Name]52;c;SGVsbG8=2J tail" {
		t.Errorf("truncateDisplay kept or lost the wrong runes: %q", got)
	}
	if got := core.Sanitize("a\tb\nc"); got != "a b c" {
		t.Errorf("sanitizeDisplay = %q", got)
	}
}

func TestSECFS01_LoadPersistedStateCleansPlaylistName(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "lazycider", persist.FileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(persist.State{SchemaVersion: 1, ActivePlaylistName: "  Evil\x1b]0;pwned\x07\u202e  name " + strings.Repeat("x", 600)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := persist.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(st.ActivePlaylistName, "Evil]0;pwned name x") || len([]rune(st.ActivePlaylistName)) != core.MaxName {
		t.Fatalf("ActivePlaylistName = %q (%d runes)", st.ActivePlaylistName, len([]rune(st.ActivePlaylistName)))
	}
}
