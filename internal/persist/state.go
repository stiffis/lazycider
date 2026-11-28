package persist

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/stiffis/lazycider/internal/safefile"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	DirName  = "lazycider"
	FileName = "state.json"
	MaxBytes = 1 << 20
	Schema   = 1
)

type State struct {
	SchemaVersion      int      `json:"schemaVersion"`
	SavedAt            string   `json:"savedAt"`
	ActivePlaylistID   string   `json:"activePlaylistId"`
	ActivePlaylistName string   `json:"activePlaylistName"`
	ActivePlaylistURL  string   `json:"activePlaylistUrl"`
	CurrentTrackID     string   `json:"currentTrackId"`
	CenterSelected     int      `json:"centerSelected"`
	ContextTrackIDs    []string `json:"contextTrackIds"`
}

type Store struct {
	dir *safefile.Dir
}

func Open() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return OpenAt(base)
}

func OpenAt(parent string) (*Store, error) {
	d, err := safefile.OpenDir(parent, DirName)
	if err != nil {
		return nil, err
	}
	return &Store{dir: d}, nil
}

func (s *Store) Path() string { return filepath.Join(s.dir.Path(), FileName) }

func (s *Store) Close() error { return s.dir.Close() }

func (s *Store) Load() (State, error) {
	b, _, err := s.dir.ReadFile(FileName, MaxBytes)
	if err != nil {
		return State{}, err
	}
	return Decode(b)
}

func (s *Store) Save(st State) error {
	b, err := Encode(st)
	if err != nil {
		return err
	}
	return s.dir.WriteAtomic(FileName, b)
}

func Decode(b []byte) (State, error) {
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, err
	}
	if st.SchemaVersion > Schema {
		return State{}, fmt.Errorf("unsupported state schema %d", st.SchemaVersion)
	}
	if st.CenterSelected < 0 {
		st.CenterSelected = 0
	}
	st.ActivePlaylistName = text.Clean(st.ActivePlaylistName, text.MaxName)
	return st, nil
}

func Encode(st State) ([]byte, error) { return json.MarshalIndent(st, "", "  ") }

func Path() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, DirName, FileName), nil
}

func Load() (State, error) {
	s, err := Open()
	if err != nil {
		return State{}, err
	}
	defer s.Close()
	return s.Load()
}

func Save(st State) error {
	s, err := Open()
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Save(st)
}
