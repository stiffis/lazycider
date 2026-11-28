package persist

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stiffis/lazycider/internal/music"
)

func TestFS08_StateIDsValidated(t *testing.T) {
	for _, bad := range []string{
		`{"activePlaylistId":"p.1"}`,
		`{"schemaVersion":0,"activePlaylistId":"p.1"}`,
		`{"schemaVersion":1,"activePlaylistId":".."}`,
		`{"schemaVersion":1,"activePlaylistId":"."}`,
		`{"schemaVersion":1,"activePlaylistId":"p/../../v1/me"}`,
		`{"schemaVersion":1,"activePlaylistId":"` + strings.Repeat("a", 129) + `"}`,
		`{"schemaVersion":1,"activePlaylistId":"p 1"}`,
		`not json`,
	} {
		if _, err := Decode([]byte(bad)); !errors.Is(err, ErrRejected) {
			t.Errorf("Decode(%.40q) = %v, want a rejection", bad, err)
		}
	}
	ids := []string{"i.ok", "..", "a/b", "i:2", ".", strings.Repeat("z", 200), "x-y_z"}
	st, err := Decode([]byte(`{"schemaVersion":1,"activePlaylistId":"p.1","currentTrackId":"../x","activePlaylistUrl":"http://evil.example/x",` +
		`"contextTrackIds":["` + strings.Join(ids, `","`) + `"],"pins":[{"kind":4,"id":".."},{"kind":4,"id":"p.2"}],"right":"lyrics/../x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(st.ContextTrackIDs, ",") != "i.ok,i:2,x-y_z" || st.CurrentTrackID != "" || st.ActivePlaylistURL != "" {
		t.Fatalf("ids not filtered: %+v", st)
	}
	if len(st.Pins) != 1 || st.Pins[0].ID != "p.2" || st.Right != "" {
		t.Fatalf("optional fields not validated: %+v", st)
	}
	for _, u := range []string{"https://music.apple.com/library/playlist/p.1", "/v1/me/library/playlists/p.1"} {
		if st, err := Decode([]byte(`{"schemaVersion":1,"activePlaylistUrl":"` + u + `"}`)); err != nil || st.ActivePlaylistURL != u {
			t.Errorf("url %q dropped: %+v %v", u, st, err)
		}
	}
	for _, u := range []string{"https://user:pw@h/x", "/v1/../admin", "//evil/x", "javascript:x", "https://h/" + strings.Repeat("a", MaxURL)} {
		if st, _ := Decode([]byte(`{"schemaVersion":1,"activePlaylistUrl":"` + u + `"}`)); st.ActivePlaylistURL != "" {
			t.Errorf("url %q kept", u)
		}
	}
	if _, err := Encode(State{SchemaVersion: 1, ActivePlaylistID: "../x"}); !errors.Is(err, ErrRejected) {
		t.Fatalf("Encode accepted a bad id: %v", err)
	}
}

func TestFS08_ContextTrackIDsAreCapped(t *testing.T) {
	ids := make([]string, MaxContext+50)
	for i := range ids {
		ids[i] = "i." + strconv.Itoa(i)
	}
	st, err := sanitize(State{SchemaVersion: 1, ContextTrackIDs: ids}, 512)
	if err != nil || len(st.ContextTrackIDs) != MaxContext {
		t.Fatalf("%d ids, %v", len(st.ContextTrackIDs), err)
	}
}

func largestState() Snapshot {
	ids := make([]string, MaxContext)
	for i := range ids {
		ids[i] = strings.Repeat("i", MaxID-6) + strconv.Itoa(100000+i)
	}
	s := Snapshot{
		State: State{
			SavedAt:            "2026-01-02T03:04:05Z",
			ActivePlaylistID:   strings.Repeat("p", MaxID),
			ActivePlaylistName: strings.Repeat("名", 600),
			ActivePlaylistURL:  "https://music.apple.com/" + strings.Repeat("u", MaxURL-30),
			CurrentTrackID:     strings.Repeat("t", MaxID),
			ContextTrackIDs:    ids,
		},
		UI:          UI{Right: "lyrics", UpNextTab: "history"},
		BackendKind: "cider",
	}
	for i := 0; i < MaxPins+10; i++ {
		s.Pins = append(s.Pins, music.ItemRef{Kind: music.KindPlaylist, ID: strings.Repeat("q", MaxID-6) + strconv.Itoa(100000+i)})
	}
	for i := 0; i < MaxFolds+10; i++ {
		s.UI.Folds = append(s.UI.Folds, "fold"+strconv.Itoa(i))
	}
	return s
}

func TestREQ04FS_MaxStateUnderHalfCap(t *testing.T) {
	b, err := Encode(largestState().Encode())
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > MaxBytes/2 {
		t.Fatalf("largest state is %d bytes, over half the %d cap", len(b), MaxBytes)
	}
	st, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.ActivePlaylistName) > MaxNameBytes || len(st.Pins) > MaxPins || len(st.Folds) > MaxFolds || len(st.ContextTrackIDs) == 0 {
		t.Fatalf("caps not applied: name %d, pins %d, folds %d, ids %d", len(st.ActivePlaylistName), len(st.Pins), len(st.Folds), len(st.ContextTrackIDs))
	}
}

func TestREQ04FS_RejectedStateIsRenamedNotDeleted(t *testing.T) {
	s, dir := storeIn(t)
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"activePlaylistId":".."}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); !errors.Is(err, ErrRejected) {
		t.Fatalf("load = %v", err)
	}
	if err := s.Reject(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("state.json still present")
	}
	if b, err := os.ReadFile(filepath.Join(dir, RejectedName)); err != nil || !strings.Contains(string(b), `".."`) {
		t.Fatalf("rejected copy %q %v", b, err)
	}
	if err := s.Save(State{ActivePlaylistID: "p.1"}); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotRoundTripKeepsOptionalFields(t *testing.T) {
	in := Snapshot{
		State:       State{SchemaVersion: 1, ActivePlaylistID: "p.1", ContextTrackIDs: []string{"i.1"}},
		Pins:        []music.ItemRef{{Kind: music.KindAlbum, Origin: music.OriginCatalog, ID: "1440"}},
		UI:          UI{Folds: []string{"library"}, Right: "lyrics", UpNextTab: "history"},
		BackendKind: "cider",
	}
	b, err := Encode(in.Encode())
	if err != nil {
		t.Fatal(err)
	}
	st, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	out := SnapshotOf(st)
	if out.Pins[0] != in.Pins[0] || out.UI.Right != "lyrics" || out.UI.Folds[0] != "library" || out.BackendKind != "cider" || out.State.Pins != nil {
		t.Fatalf("round trip: %+v", out)
	}
	if b2, _ := Encode(State{SchemaVersion: 1}); strings.Contains(string(b2), "pins") || strings.Contains(string(b2), "backendKind") {
		t.Fatalf("optional fields are not omitted: %s", b2)
	}
}

func TestIdleSaveWritesNothing(t *testing.T) {
	s, _ := storeIn(t)
	st := State{SchemaVersion: 1, SavedAt: "x", ActivePlaylistID: "p.1"}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	before := s.Syncs()
	for i := 0; i < 3; i++ {
		if err := s.Save(st); err != nil {
			t.Fatal(err)
		}
	}
	if s.Syncs() != before {
		t.Fatalf("idle saves synced %d times", s.Syncs()-before)
	}
}
