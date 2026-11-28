package persist

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/safefile"
)

func TestStateSavesAreAtomicOrderedAndPrivate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := Save(State{ActivePlaylistID: "initial"}); err != nil {
		t.Fatal(err)
	}
	path, _ := Path()
	os.Chmod(path, 0644)
	os.Chmod(filepath.Dir(path), 0755)
	w := &Writer{}
	old := w.Issue()
	current := w.Issue()
	if err := w.Run(current, func() error { return Save(State{ActivePlaylistID: "current"}) }); err != nil {
		t.Fatal(err)
	}
	ran := false
	w.Run(old, func() error { ran = true; return Save(State{ActivePlaylistID: "old"}) })
	if ran {
		t.Fatal("an older revision ran after a newer one")
	}
	st, err := Load()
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
		rev := w.Issue()
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Run(rev, func() error { return Save(State{ActivePlaylistID: "concurrent"}) })
		}()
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

func TestStateFailedSaveDoesNotAdvanceTheWriter(t *testing.T) {
	w := &Writer{}
	rev := w.Issue()
	if err := w.Run(rev, func() error { return errors.New("disk full") }); err == nil {
		t.Fatal("error swallowed")
	}
	ran := false
	if err := w.Run(rev, func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatal("a failed revision cannot be retried")
	}
}

func TestStateV1ByteFormatIsUnchanged(t *testing.T) {
	st := State{SchemaVersion: 1, SavedAt: "2026-01-02T03:04:05Z", ActivePlaylistID: "p.1", ActivePlaylistName: "Mix", ActivePlaylistURL: "/v1/x", CurrentTrackID: "i.1", CenterSelected: 2, ContextTrackIDs: []string{"a", "b"}}
	b, err := Encode(st)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"schemaVersion\": 1,\n  \"savedAt\": \"2026-01-02T03:04:05Z\",\n  \"activePlaylistId\": \"p.1\",\n  \"activePlaylistName\": \"Mix\",\n  \"activePlaylistUrl\": \"/v1/x\",\n  \"currentTrackId\": \"i.1\",\n  \"centerSelected\": 2,\n  \"contextTrackIds\": [\n    \"a\",\n    \"b\"\n  ]\n}"
	if string(b) != want {
		t.Fatalf("format changed:\n%s", b)
	}
	got, err := Decode(b)
	if err != nil || got.CenterSelected != 2 || len(got.ContextTrackIDs) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestStateDecodeRefusesNewerSchemaAndClampsCursor(t *testing.T) {
	if _, err := Decode([]byte(`{"schemaVersion":2}`)); err == nil || err.Error() != "unsupported state schema 2" {
		t.Fatalf("err = %v", err)
	}
	st, err := Decode([]byte(`{"schemaVersion":1,"centerSelected":-4}`))
	if err != nil || st.CenterSelected != 0 {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestTERM01_LoadCleansThePlaylistName(t *testing.T) {
	st, err := Decode([]byte(`{"schemaVersion":1,"activePlaylistName":"  Evil\u001b]0;pwned\u0007‮  name ` + strings.Repeat("x", 600) + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(st.ActivePlaylistName, "Evil]0;pwned name x") || len([]rune(st.ActivePlaylistName)) != 512 {
		t.Fatalf("ActivePlaylistName = %q", st.ActivePlaylistName)
	}
}

func TestStateGate(t *testing.T) {
	for _, tc := range []struct {
		g    Gate
		want bool
	}{
		{Gate{}, false},
		{Gate{Loaded: true}, false},
		{Gate{Loaded: true, ContextReady: true}, true},
		{Gate{Loaded: true, Failed: true, ContextReady: true}, false},
		{Gate{Failed: true, ContextReady: true}, false},
	} {
		if got := tc.g.Allows(); got != tc.want {
			t.Errorf("%+v.Allows() = %v", tc.g, got)
		}
	}
}

func storeIn(t *testing.T) (*Store, string) {
	t.Helper()
	parent := t.TempDir()
	s, err := OpenAt(parent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, filepath.Join(parent, DirName)
}

func TestFS04_StaleStateTempIsReplaced(t *testing.T) {
	s, dir := storeIn(t)
	stale := filepath.Join(dir, ".state.json.tmp")
	if err := os.WriteFile(stale, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(State{SchemaVersion: 1, ActivePlaylistID: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("leftover still present: %v", err)
	}
	st, err := s.Load()
	if err != nil || st.ActivePlaylistID != "p" {
		t.Fatalf("%+v %v", st, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != FileName {
		t.Fatalf("dir holds %v", entries)
	}
}

func TestFS06_FIFOAtStateJSONIsRefusedQuickly(t *testing.T) {
	s, dir := storeIn(t)
	if err := syscall.Mkfifo(filepath.Join(dir, FileName), 0o600); err != nil {
		t.Skip("mkfifo:", err)
	}
	start := time.Now()
	if _, err := s.Load(); !errors.Is(err, safefile.ErrUnsafe) {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
	if el := time.Since(start); el > 10*time.Millisecond {
		t.Fatalf("load took %v", el)
	}
}

func TestFS06_SymlinkedStateDirIsRefused(t *testing.T) {
	parent := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(parent, DirName)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", parent)
	if err := Save(State{ActivePlaylistID: "x"}); !errors.Is(err, safefile.ErrUnsafe) {
		t.Fatalf("save err = %v", err)
	}
	if _, err := Load(); !errors.Is(err, safefile.ErrUnsafe) {
		t.Fatalf("load err = %v", err)
	}
}

func TestFS06_GroupWritableStateDirIsRefused(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, DirName)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenAt(parent); !errors.Is(err, safefile.ErrUnsafe) {
		t.Fatalf("err = %v", err)
	}
}

func TestFS09_UnchangedStateKeepsItsMtime(t *testing.T) {
	s, dir := storeIn(t)
	st := State{SchemaVersion: 1, ActivePlaylistID: "p"}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, FileName)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); !fi.ModTime().Equal(old) {
		t.Fatalf("mtime moved to %v", fi.ModTime())
	}
}

func TestREQ01FS_StateReadIsCappedAt1MiB(t *testing.T) {
	s, dir := storeIn(t)
	big := `{"schemaVersion":1,"savedAt":"` + strings.Repeat("x", MaxBytes) + `"}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); !errors.Is(err, safefile.ErrTooBig) {
		t.Fatalf("err = %v", err)
	}
}

func TestREQ01FS_MissingStateIsNotExist(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Load(); !os.IsNotExist(err) {
		t.Fatalf("err = %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "absent"))
	if _, err := Load(); !os.IsNotExist(err) {
		t.Fatalf("missing parent err = %v", err)
	}
}
