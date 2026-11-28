package config

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/safefile"
	"github.com/stiffis/lazycider/internal/text"
)

const (
	RejectedName = "config.json.rejected"
	LoadDeadline = 2 * time.Second
)

var ErrRejected = errors.New("config: config.json was rejected; confirm before replacing it")

type Store struct {
	mu       sync.Mutex
	parent   string
	getenv   func(string) string
	dir      *safefile.Dir
	layer    Layer
	edited   map[Path]bool
	id       safefile.FileID
	present  bool
	status   FileStatus
	unknown  []string
	fileWarn []Warning
	merged   bool
}

func OpenStore(parent string, getenv func(string) string) *Store {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	return &Store{parent: parent, getenv: getenv, layer: Layer{}, edited: map[Path]bool{}}
}

func (s *Store) Path() string { return filepath.Join(s.parent, DirName, FileName) }

func (s *Store) Load() *Effective {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read()
	return s.resolve()
}

func (s *Store) read() {
	s.layer, s.unknown, s.fileWarn, s.present, s.id = Layer{}, nil, nil, false, safefile.FileID{}
	path := s.Path()
	s.status = FileStatus{State: FileAbsent, Path: path}
	if s.parent == "" || !filepath.IsAbs(s.parent) {
		return
	}
	if s.dir == nil {
		d, err := safefile.OpenDirIfExists(s.parent, DirName)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			s.status = FileStatus{State: FileUnsafe, Path: path, Reason: reasonOf(err)}
			return
		}
		s.dir = d
	}
	b, id, state, err := s.readFile()
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	s.present = true
	if err != nil {
		st := FileRejected
		if errors.Is(err, safefile.ErrUnsafe) {
			st = FileUnsafe
		}
		if errors.Is(err, safefile.ErrTimeout) {
			s.fileWarn = append(s.fileWarn, Warning{Path: FileName, Key: i18n.SettingsWarnSlow})
		}
		s.status = FileStatus{State: st, Path: path, Reason: reasonOf(err)}
		return
	}
	s.id = id
	d, err := Decode(b)
	if err != nil {
		s.status = FileStatus{State: FileRejected, Path: path, Reason: reasonOf(err)}
		return
	}
	s.layer, s.unknown = d.Layer, d.Unknown
	s.fileWarn = append(s.fileWarn, d.Warnings...)
	for _, k := range d.Unknown {
		s.fileWarn = append(s.fileWarn, Warning{Path: k, Key: i18n.SettingsWarnUnknownKey, Detail: k})
	}
	s.status = FileStatus{State: state, Path: path}
	if d.Newer {
		s.status.State = FileNewer
	}
}

func (s *Store) readFile() ([]byte, safefile.FileID, FileState, error) {
	li, err := s.dir.Lstat(FileName)
	if err != nil {
		return nil, safefile.FileID{}, FileAbsent, err
	}
	if li.Mode()&fs.ModeSymlink != 0 {
		b, id, err := s.dir.ReadManaged(FileName, MaxBytes, LoadDeadline)
		return b, id, FileManaged, err
	}
	b, id, exposed, err := s.dir.ReadPrivate(FileName, MaxBytes)
	if exposed {
		s.fileWarn = append(s.fileWarn, Warning{Path: FileName, Key: i18n.SettingsWarnTightened})
	}
	return b, id, FileLoaded, err
}

func reasonOf(err error) string {
	var re *RejectError
	switch {
	case errors.As(err, &re):
		return re.Reason
	case errors.Is(err, safefile.ErrTooBig):
		return "larger than 64 KiB"
	case errors.Is(err, safefile.ErrTimeout):
		return "read timed out"
	case errors.Is(err, safefile.ErrUnsafe):
		msg := err.Error()
		if i := strings.LastIndex(msg, ": "); i >= 0 {
			msg = msg[i+2:]
		}
		return text.Clean(msg, maxKeyName)
	}
	return "unreadable"
}

func resolveOrder() []Path {
	out := make([]Path, 0, PathCount)
	out = append(out, PathCiderAllowInsecureRemote)
	for p := PathThemeMode; p < PathCount; p++ {
		if p != PathCiderAllowInsecureRemote {
			out = append(out, p)
		}
	}
	return out
}

func Resolve(file Layer, getenv func(string) string) *Effective {
	e := Defaults()
	for _, p := range resolveOrder() {
		spec := SpecOf(p)
		if spec.Env != "" && getenv != nil {
			if raw := strings.TrimSpace(getenv(spec.Env)); raw != "" {
				if v, err := Validate(p, raw, &e.Settings); err == nil {
					set(&e.Settings, p, v)
					e.Origin[p], e.EnvName[p] = SourceEnv, spec.Env
					continue
				}
				e.Warnings = append(e.Warnings, Warning{Path: p.String(), Key: i18n.SettingsWarnEnvInvalid, Detail: spec.Env})
			}
		}
		raw, ok := file[p]
		if !ok {
			continue
		}
		v, err := Validate(p, raw, &e.Settings)
		if err != nil {
			var fe *FieldError
			detail := ""
			if errors.As(err, &fe) {
				detail = fe.Reason
			}
			e.Warnings = append(e.Warnings, Warning{Path: p.String(), Key: i18n.SettingsWarnInvalid, Detail: text.Clean(detail, maxKeyName)})
			continue
		}
		set(&e.Settings, p, v)
		e.Origin[p] = SourceFile
	}
	if getenv != nil && getenv("NO_COLOR") != "" {
		e.NoColor = true
	}
	return e
}

func (s *Store) resolve() *Effective {
	e := Resolve(s.layer, s.getenv)
	e.File = s.status
	e.Warnings = append(append([]Warning(nil), s.fileWarn...), e.Warnings...)
	if s.merged {
		e.Warnings = append(e.Warnings, Warning{Path: FileName, Key: i18n.SettingsWarnMerged})
	}
	return e
}

func (s *Store) Effective() *Effective {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resolve()
}

func (s *Store) Status() FileStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func Diff(a, b *Effective) AreaSet {
	var out AreaSet
	for p := PathThemeMode; p < PathCount; p++ {
		if Format(&a.Settings, p) != Format(&b.Settings, p) {
			out = out.With(SpecOf(p).Area)
		}
	}
	if a.NoColor != b.NoColor {
		out = out.With(AreaTheme)
	}
	return out
}

func (s *Store) Apply(cur *Effective, p Patch) (*Effective, AreaSet, error) {
	if p.Path == PathVersion || p.Path >= PathCount {
		return cur, 0, fieldErr(p.Path, "not settable")
	}
	if cur != nil && cur.SourceOf(p.Path) == SourceEnv {
		return cur, 0, &EnvLockError{Path: p.Path, Name: cur.EnvName[p.Path]}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	base := cur
	if base == nil {
		base = s.resolve()
	}
	next := s.layer.Clone()
	if p.Reset {
		delete(next, p.Path)
	} else {
		v, err := Validate(p.Path, p.Value, &base.Settings)
		if err != nil {
			return cur, 0, err
		}
		next[p.Path] = v
	}
	prev := s.layer
	s.layer = next
	eff := s.resolve()
	areas := Diff(base, eff)
	if areas == 0 && sameLayer(prev, next) {
		return eff, 0, nil
	}
	s.edited[p.Path] = true
	return eff, areas, nil
}

func sameLayer(a, b Layer) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func (s *Store) Dirty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.edited) > 0
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.status.State {
	case FileRejected:
		return ErrRejected
	case FileManaged, FileNewer, FileUnsafe:
		return ErrReadOnly
	}
	if len(s.edited) == 0 {
		return nil
	}
	if s.dir == nil {
		if s.parent == "" || !filepath.IsAbs(s.parent) {
			return ErrReadOnly
		}
		d, err := safefile.OpenDir(s.parent, DirName)
		if err != nil {
			return err
		}
		s.dir = d
	}
	if err := s.merge(); err != nil {
		return err
	}
	if len(s.layer) == 0 && !s.present {
		return nil
	}
	data, err := Encode(s.layer)
	if err != nil {
		return err
	}
	if err := s.dir.WriteAtomic(FileName, data); err != nil {
		return err
	}
	s.id = safefile.FileID{}
	if _, id, _, err := s.dir.ReadPrivate(FileName, MaxBytes); err == nil {
		s.id = id
	}
	s.present = true
	s.status = FileStatus{State: FileLoaded, Path: s.Path()}
	return nil
}

func (s *Store) merge() error {
	changed := s.present && s.dir.Changed(FileName, s.id)
	if !s.present {
		if _, err := s.dir.Lstat(FileName); err == nil {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	mine, edited := s.layer, s.edited
	s.read()
	switch s.status.State {
	case FileAbsent, FileLoaded:
	default:
		return ErrReadOnly
	}
	for p := range edited {
		if v, ok := mine[p]; ok {
			s.layer[p] = v
		} else {
			delete(s.layer, p)
		}
	}
	s.edited = edited
	s.merged = true
	return nil
}

func (s *Store) ReplaceRejected() error {
	s.mu.Lock()
	if s.status.State != FileRejected || s.dir == nil {
		s.mu.Unlock()
		return nil
	}
	if err := s.dir.Rename(FileName, RejectedName); err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.mu.Unlock()
		return err
	}
	s.status, s.present, s.id = FileStatus{State: FileAbsent, Path: s.Path()}, false, safefile.FileID{}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) Changed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == nil {
		return false
	}
	if !s.present {
		_, err := s.dir.Lstat(FileName)
		return err == nil
	}
	return s.dir.Changed(FileName, s.id)
}

func (s *Store) Reload() *Effective {
	s.mu.Lock()
	defer s.mu.Unlock()
	mine, edited := s.layer, s.edited
	s.read()
	if s.status.Writable() {
		for p := range edited {
			if v, ok := mine[p]; ok {
				s.layer[p] = v
			} else {
				delete(s.layer, p)
			}
		}
	}
	return s.resolve()
}

func (s *Store) Syncs() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == nil {
		return 0
	}
	return s.dir.Syncs()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == nil {
		return nil
	}
	err := s.dir.Close()
	s.dir = nil
	return err
}
