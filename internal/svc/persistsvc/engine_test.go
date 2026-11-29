package persistsvc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/stiffis/lazycider/internal/event"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/persist"
	"github.com/stiffis/lazycider/internal/svc"
)

func TestChangeBackendDropsOldPlaylistAndKeepsUI(t *testing.T) {
	e := NewEngine(Deps{})
	e.finish(persist.State{ActivePlaylistID: "p.1", Right: "lyrics", Pins: []persist.Pin{{ID: "p.1"}}}, nil)
	e.SetBackendKind("cider")
	if e.Snapshot().State.ActivePlaylistID != "p.1" {
		t.Fatal("legacy Cider session lost its playlist")
	}
	e.SetBackendKind("mpris")
	st := e.Snapshot().Encode()
	if st.ActivePlaylistID != "" || len(st.Pins) != 0 || st.Right != "lyrics" || st.BackendKind != "mpris" {
		t.Fatalf("backend change retained another library or lost the layout: %+v", st)
	}
}

func store(t *testing.T, body string) (*persist.Store, string) {
	t.Helper()
	parent := t.TempDir()
	s, err := persist.OpenAt(parent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	path := filepath.Join(parent, persist.DirName, persist.FileName)
	if body != "" {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s, path
}

func boot(t *testing.T, e *Engine) svc.Out {
	t.Helper()
	out := e.Load()
	if out.Cmd == nil {
		return out
	}
	return e.Handle(out.Cmd().(svc.Addressed))
}

func first[T event.Event](out svc.Out) (T, bool) {
	for _, ev := range out.Events {
		if v, ok := ev.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func runSave(t *testing.T, e *Engine, cmd tea.Cmd) svc.Out {
	t.Helper()
	if cmd == nil {
		t.Fatal("no save command")
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out svc.Out
		for _, c := range b {
			if c == nil {
				continue
			}
			if a, ok := c().(svc.Addressed); ok {
				o := e.Handle(a)
				out.Events = append(out.Events, o.Events...)
			}
		}
		return out
	}
	return e.Handle(msg.(svc.Addressed))
}

func TestMissingStateLoadsEmptyAndAllowsSaves(t *testing.T) {
	s, path := store(t, "")
	e := NewEngine(Deps{Store: s})
	ld, ok := first[event.StateLoaded](boot(t, e))
	if !ok || ld.Err != nil || !e.Gate().Allows() {
		t.Fatalf("boot: %+v gate %+v", ld, e.Gate())
	}
	e.OnEvent(event.ContextChanged{Ctx: event.PlaylistContext{Ref: music.ItemRef{Kind: music.KindPlaylist, ID: "p.7"}, Name: "Mix", IDs: []string{"i.1", "i.2"}, Cursor: 1, Ready: true}})
	e.OnEvent(event.TrackChanged{To: music.ItemRef{ID: " i.2 "}})
	e.OnEvent(event.TrackChanged{})
	e.OnEvent(event.PinsChanged{Pins: []music.Item{{Ref: music.ItemRef{Kind: music.KindAlbum, ID: "1440"}}}})
	e.SetUI(persist.UI{Right: "lyrics", Folds: []string{"library"}})
	out := runSave(t, e, e.Save().Cmd)
	if sv, ok := first[event.StateSaved](out); !ok || sv.Err != nil || sv.Quit {
		t.Fatalf("save: %+v", out)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var st persist.State
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	if st.ActivePlaylistID != "p.7" || st.CurrentTrackID != "i.2" || st.CenterSelected != 1 || len(st.Pins) != 1 || st.Right != "lyrics" || st.SchemaVersion != 1 {
		t.Fatalf("saved %+v", st)
	}
}

func TestContextNotReadyClosesTheGate(t *testing.T) {
	s, _ := store(t, "")
	e := NewEngine(Deps{Store: s})
	boot(t, e)
	e.OnEvent(event.ContextChanged{Ctx: event.PlaylistContext{Ready: false}})
	if out := e.Save(); out.Cmd != nil {
		t.Fatal("saved while the context was loading")
	}
	out := e.SaveAndQuit()
	if sv, ok := first[event.StateSaved](out); !ok || !sv.Quit || out.Cmd != nil {
		t.Fatalf("quit while loading: %+v", out)
	}
}

func TestFS08_RejectedStateAsksAndIsRenamed(t *testing.T) {
	body := `{"schemaVersion":1,"activePlaylistId":"../../v1/me"}`
	s, path := store(t, body)
	e := NewEngine(Deps{Store: s})
	out := boot(t, e)
	ld, _ := first[event.StateLoaded](out)
	ask, ok := first[event.ConfirmRequested](out)
	if ld.Err == nil || !ok || ask.Key != event.NoticeStateReplace || e.Gate().Allows() {
		t.Fatalf("rejected boot: %+v", out)
	}
	if q := e.SaveAndQuit(); q.Cmd != nil {
		t.Fatal("a rejected file was overwritten")
	}
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatal("rejected file changed before the answer")
	}
	e.Confirm(ask.Token, true)
	if _, err := os.Stat(path + ".rejected"); err != nil {
		t.Fatalf("not renamed: %v", err)
	}
	if !e.Gate().Allows() {
		t.Fatal("gate stays closed after the rename")
	}
}

func TestNewerStateIsReadOnly(t *testing.T) {
	body := `{"schemaVersion":2,"activePlaylistId":"p.1"}`
	s, path := store(t, body)
	e := NewEngine(Deps{Store: s})
	out := boot(t, e)
	if n, ok := first[event.Notice](out); !ok || n.Key != event.NoticeStateNewer {
		t.Fatalf("newer: %+v", out)
	}
	if _, ok := first[event.ConfirmRequested](out); ok {
		t.Fatal("a newer file offered replacement")
	}
	e.SaveAndQuit()
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatal("newer file changed")
	}
}

func TestSaveAndQuitFlushesSettingsFirst(t *testing.T) {
	s, _ := store(t, "")
	e := NewEngine(Deps{Store: s})
	boot(t, e)
	flushed := 0
	e.OnQuitFlush(func() svc.Out { flushed++; return svc.Out{} })
	out := runSave(t, e, e.SaveAndQuit().Cmd)
	if sv, ok := first[event.StateSaved](out); !ok || !sv.Quit || flushed != 1 {
		t.Fatalf("quit: %+v flushed %d", out, flushed)
	}
}

func TestLoadIsIdempotent(t *testing.T) {
	s, _ := store(t, `{"schemaVersion":1,"activePlaylistId":"p.1"}`)
	e := NewEngine(Deps{Store: s})
	boot(t, e)
	if out := boot(t, e); len(out.Events) != 0 {
		t.Fatal("a second load re-announced the state")
	}
	if e.Snapshot().State.ActivePlaylistID != "p.1" {
		t.Fatal("snapshot lost")
	}
}
