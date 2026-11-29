package secret

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"
	"sync"

	"github.com/stiffis/lazycider/internal/safefile"
)

const (
	DirName     = "secrets"
	TokenFile   = "cider.token"
	MaxFile     = 4 << 10
	EnvToken    = "CIDER_API_TOKEN"
	EnvFile     = "CIDER_API_TOKEN_FILE"
	EnvBase     = "CIDER_API_BASE"
	DefaultBase = "http://localhost:10767"
)

var (
	ErrEnvOwned = errors.New("secret: the token comes from the environment")
	ErrOrigin   = errors.New("secret: invalid origin")
)

type Problem uint8

const (
	ProblemNone Problem = iota
	ProblemExposed
	ProblemInvalidEnv
	ProblemInvalidEnvFile
	ProblemUnreadableEnvFile
	ProblemInvalidFile
	ProblemUnsafeFile
)

type Options struct {
	Dir    string
	Getenv func(string) string
}

type Store struct {
	mu       sync.Mutex
	dir      string
	cred     Bound
	src      Source
	problems []Problem
}

type fileForm struct {
	Origin string `json:"origin"`
	Token  string `json:"token"`
}

func NormalizeOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	o := Origin(u)
	return o, o != ""
}

func envOrigin(getenv func(string) string) string {
	base := strings.TrimSpace(getenv(EnvBase))
	if base == "" {
		base = DefaultBase
	}
	o, _ := NormalizeOrigin(strings.TrimRight(base, "/"))
	return o
}

func Load(o Options) *Store {
	getenv := o.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	s := &Store{dir: o.Dir}
	origin := envOrigin(getenv)
	if v := strings.TrimSpace(getenv(EnvToken)); v != "" {
		if tok, err := New(v); err == nil && origin != "" {
			s.cred, s.src = Bound{Origin: origin, Value: tok}, SourceEnv
			return s
		}
		s.problems = append(s.problems, ProblemInvalidEnv)
	}
	if p := strings.TrimSpace(getenv(EnvFile)); p != "" {
		tok, prob := readEnvFile(p)
		if prob == ProblemNone && origin != "" {
			s.cred, s.src = Bound{Origin: origin, Value: tok}, SourceEnvFile
			return s
		}
		s.problems = append(s.problems, prob)
	}
	s.loadFile()
	return s
}

func readEnvFile(path string) (Secret, Problem) {
	f, _, err := safefile.OpenRegularAbs(path, MaxFile)
	if err != nil {
		return Secret{}, ProblemUnreadableEnvFile
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err != nil || len(b) > MaxFile {
		return Secret{}, ProblemUnreadableEnvFile
	}
	tok, err := New(string(bytes.TrimSpace(b)))
	clear(b)
	if err != nil {
		return Secret{}, ProblemInvalidEnvFile
	}
	return tok, ProblemNone
}

func (s *Store) openDir(create bool) (*safefile.Dir, error) {
	if s.dir == "" || !filepath.IsAbs(s.dir) {
		return nil, fs.ErrNotExist
	}
	if create {
		return safefile.OpenDir(s.dir, DirName)
	}
	return safefile.OpenDirIfExists(s.dir, DirName)
}

func (s *Store) loadFile() {
	d, err := s.openDir(false)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.problems = append(s.problems, ProblemUnsafeFile)
		}
		return
	}
	defer d.Close()
	b, _, exposed, err := d.ReadPrivate(TokenFile, MaxFile)
	if exposed {
		s.problems = append(s.problems, ProblemExposed)
	}
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.problems = append(s.problems, ProblemUnsafeFile)
		}
		return
	}
	var ff fileForm
	err = json.Unmarshal(b, &ff)
	clear(b)
	origin, ok := NormalizeOrigin(ff.Origin)
	tok, terr := New(ff.Token)
	ff = fileForm{}
	if err != nil || !ok || terr != nil {
		s.problems = append(s.problems, ProblemInvalidFile)
		return
	}
	s.cred, s.src = Bound{Origin: origin, Value: tok}, SourceFile
}

func (s *Store) Source() Source {
	if s == nil {
		return SourceNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.src
}

func (s *Store) Problems() []Problem {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Problem(nil), s.problems...)
}

func (s *Store) Has(p Problem) bool {
	for _, q := range s.Problems() {
		if q == p {
			return true
		}
	}
	return false
}

func (s *Store) Cred() Bound {
	if s == nil {
		return Bound{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cred
}

func (s *Store) BoundOrigin() string { return s.Cred().Origin }

func (s *Store) Matches(origin string) bool {
	c := s.Cred()
	return c.Value.IsSet() && origin != "" && c.Origin == origin
}

func (s *Store) For(origin string) Secret {
	if !s.Matches(origin) {
		return Secret{}
	}
	return s.Cred().Value
}

func (s *Store) Rebind(origin string) error {
	o, ok := NormalizeOrigin(origin)
	if !ok {
		return ErrOrigin
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cred.Value.IsSet() {
		return nil
	}
	next := Bound{Origin: o, Value: s.cred.Value}
	if s.src == SourceFile {
		if err := s.write(next); err != nil {
			return err
		}
	}
	s.cred = next
	return nil
}

func (s *Store) Save(b Bound) error {
	o, ok := NormalizeOrigin(b.Origin)
	if !ok || !b.Value.IsSet() {
		return ErrOrigin
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.src == SourceEnv || s.src == SourceEnvFile {
		return ErrEnvOwned
	}
	next := Bound{Origin: o, Value: b.Value}
	if err := s.write(next); err != nil {
		return err
	}
	s.cred, s.src = next, SourceFile
	return nil
}

func (s *Store) write(b Bound) error {
	d, err := s.openDir(true)
	if err != nil {
		return err
	}
	defer d.Close()
	data, err := encodeFile(b)
	if err != nil {
		return err
	}
	err = d.WriteAtomic(TokenFile, data)
	clear(data)
	return err
}

func encodeFile(b Bound) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(struct {
		Origin string `json:"origin"`
		Token  string `json:"token"`
	}{b.Origin, b.Value.Reveal()})
	return buf.Bytes(), err
}

func (s *Store) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.src == SourceEnv || s.src == SourceEnvFile {
		return ErrEnvOwned
	}
	d, err := s.openDir(false)
	if errors.Is(err, fs.ErrNotExist) {
		s.cred, s.src = Bound{}, SourceNone
		return nil
	}
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Remove(TokenFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.cred, s.src = Bound{}, SourceNone
	return nil
}
