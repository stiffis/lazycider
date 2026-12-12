package persist

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/stiffis/lazycider/internal/safefile"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	DirName      = "lazycider"
	FileName     = "state.json"
	RejectedName = "state.json.rejected"
	MaxBytes     = 1 << 20
	Schema       = 1
	MaxID        = 128
	MaxNameBytes = 256
	MaxURL       = 2048
	MaxContext   = 10000
	MaxPins      = 64
	MaxFolds     = 32
	MaxUIValue   = 32
	MaxMarkPages = 50
	MaxMarks     = MaxMarkPages * 26
	keptMarks    = 4 * 26
)

var ErrRejected = errors.New("state.json rejected")

type RejectError struct {
	Reason string
	Newer  bool
}

func (e *RejectError) Error() string { return e.Reason }

func (e *RejectError) Unwrap() error { return ErrRejected }

func IsNewer(err error) bool {
	var re *RejectError
	return errors.As(err, &re) && re.Newer
}

type Pin struct {
	Kind   uint8  `json:"kind"`
	Origin uint8  `json:"origin"`
	ID     string `json:"id"`
	Mark   string `json:"mark,omitempty"`
}

type Mark struct {
	Page   uint8  `json:"page"`
	Kind   uint8  `json:"kind"`
	Origin uint8  `json:"origin"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Item   string `json:"item,omitempty"`
	Index  int    `json:"index"`
}

type State struct {
	SchemaVersion      int      `json:"schemaVersion"`
	SavedAt            string   `json:"savedAt"`
	ActivePlaylistID   string   `json:"activePlaylistId"`
	ActivePlaylistName string   `json:"activePlaylistName"`
	ActivePlaylistURL  string   `json:"activePlaylistUrl"`
	CurrentTrackID     string   `json:"currentTrackId"`
	CenterSelected     int      `json:"centerSelected"`
	ContextTrackIDs    []string `json:"contextTrackIds"`
	Pins               []Pin    `json:"pins,omitempty"`
	Folds              []string `json:"folds,omitempty"`
	Right              string   `json:"right,omitempty"`
	UpNextTab          string   `json:"upnextTab,omitempty"`
	BackendKind        string   `json:"backendKind,omitempty"`
	Marks              []Mark   `json:"marks,omitempty"`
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

func (s *Store) Reject() error { return s.dir.Rename(FileName, RejectedName) }

func (s *Store) Syncs() int { return s.dir.Syncs() }

func ValidID(id string) bool {
	if len(id) == 0 || len(id) > MaxID || id == "." || id == ".." {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '_', c == ':', c == '-':
		default:
			return false
		}
	}
	return true
}

func validURL(raw string) bool {
	if raw == "" {
		return true
	}
	if len(raw) > MaxURL {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" {
		return false
	}
	switch {
	case u.Scheme == "https" && u.Host != "":
	case u.Scheme == "" && u.Host == "" && strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//"):
	default:
		return false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func cleanUI(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxUIValue || !ValidID(s) {
		return ""
	}
	return s
}

func validIDs(ids []string, max int) []string {
	out := ids[:0:0]
	for _, id := range ids {
		if len(out) == max {
			break
		}
		if id = strings.TrimSpace(id); ValidID(id) {
			out = append(out, id)
		}
	}
	return out
}

func validPins(pins []Pin) []Pin {
	var out []Pin
	for _, p := range pins {
		if len(out) == MaxPins {
			break
		}
		if !ValidID(p.ID) {
			continue
		}
		if len(p.Mark) != 1 || p.Mark[0] < 'A' || p.Mark[0] > 'Z' {
			p.Mark = ""
		}
		out = append(out, p)
	}
	return out
}

func validMarks(marks []Mark) []Mark {
	var out []Mark
	type key struct {
		page, kind, origin uint8
		id, name           string
	}
	seen := map[key]bool{}
	for _, m := range marks {
		if len(out) == MaxMarks {
			break
		}
		if len(m.Name) != 1 || m.Name[0] < 'a' || m.Name[0] > 'z' || !ValidID(m.ID) || m.Index < 0 || m.Index >= MaxContext {
			continue
		}
		if m.Item != "" && !ValidID(m.Item) {
			m.Item = ""
		}
		k := key{m.Page, m.Kind, m.Origin, m.ID, m.Name}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, m)
	}
	return out
}

func sanitize(st State, nameRunes int) (State, error) {
	if st.SchemaVersion > Schema {
		return State{}, &RejectError{Reason: fmt.Sprintf("unsupported state schema %d", st.SchemaVersion), Newer: true}
	}
	if st.SchemaVersion < Schema {
		return State{}, &RejectError{Reason: "missing state schema"}
	}
	st.ActivePlaylistID = strings.TrimSpace(st.ActivePlaylistID)
	if st.ActivePlaylistID != "" && !ValidID(st.ActivePlaylistID) {
		return State{}, &RejectError{Reason: "invalid playlist id"}
	}
	if st.CurrentTrackID = strings.TrimSpace(st.CurrentTrackID); st.CurrentTrackID != "" && !ValidID(st.CurrentTrackID) {
		st.CurrentTrackID = ""
	}
	if st.CenterSelected < 0 {
		st.CenterSelected = 0
	}
	st.ActivePlaylistName = text.Clean(st.ActivePlaylistName, nameRunes)
	if st.ActivePlaylistURL = strings.TrimSpace(st.ActivePlaylistURL); !validURL(st.ActivePlaylistURL) {
		st.ActivePlaylistURL = ""
	}
	st.SavedAt = capBytes(text.Clean(st.SavedAt, 64), 64)
	st.ContextTrackIDs = validIDs(st.ContextTrackIDs, MaxContext)
	st.Pins = validPins(st.Pins)
	st.Marks = validMarks(st.Marks)
	st.Folds = validIDs(st.Folds, MaxFolds)
	st.Right, st.UpNextTab = cleanUI(st.Right), cleanUI(st.UpNextTab)
	st.BackendKind = cleanUI(st.BackendKind)
	return st, nil
}

func Decode(b []byte) (State, error) {
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, &RejectError{Reason: "invalid state JSON"}
	}
	return sanitize(st, text.MaxName)
}

func Encode(st State) ([]byte, error) {
	if st.SchemaVersion == 0 {
		st.SchemaVersion = Schema
	}
	st, err := sanitize(st, text.MaxName)
	if err != nil {
		return nil, err
	}
	st.ActivePlaylistName = capBytes(st.ActivePlaylistName, MaxNameBytes)
	b, err := json.MarshalIndent(st, "", "  ")
	for err == nil && len(b) > MaxBytes/2 && len(st.Marks) > keptMarks {
		st.Marks = st.Marks[:max(len(st.Marks)/2, keptMarks)]
		b, err = json.MarshalIndent(st, "", "  ")
	}
	for err == nil && len(b) > MaxBytes/2 && len(st.ContextTrackIDs) > 0 {
		st.ContextTrackIDs = st.ContextTrackIDs[:len(st.ContextTrackIDs)/2]
		b, err = json.MarshalIndent(st, "", "  ")
	}
	for err == nil && len(b) > MaxBytes/2 && len(st.Marks) > 0 {
		st.Marks = st.Marks[:len(st.Marks)/2]
		b, err = json.MarshalIndent(st, "", "  ")
	}
	if err == nil && len(b) > MaxBytes/2 {
		return nil, &RejectError{Reason: "state too large"}
	}
	return b, err
}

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
