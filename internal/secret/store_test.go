package secret

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const storeSentinel = "SENTINEL-5e1c0d"

func envOf(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

func configDir(t *testing.T) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "lazycider")
	if err := os.Mkdir(d, 0o700); err != nil {
		t.Fatal(err)
	}
	return d
}

func writeTokenFile(t *testing.T, dir, body string, mode os.FileMode) string {
	t.Helper()
	sd := filepath.Join(dir, DirName)
	if err := os.MkdirAll(sd, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sd, TokenFile)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func filesContaining(t *testing.T, root, needle string) []string {
	t.Helper()
	var hits []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), needle) {
			hits = append(hits, p)
		}
		return nil
	})
	return hits
}

func TestREQ03FS_WorldReadableTokenWarns(t *testing.T) {
	dir := configDir(t)
	p := writeTokenFile(t, dir, `{"origin":"http://localhost:10767","token":"tok"}`, 0o644)
	s := Load(Options{Dir: dir})
	if s.Source() != SourceFile || !s.Matches("http://localhost:10767") {
		t.Fatalf("source %v, cred origin %q", s.Source(), s.BoundOrigin())
	}
	if !s.Has(ProblemExposed) {
		t.Fatalf("problems = %v, want ProblemExposed", s.Problems())
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode not tightened: %v %v", fi.Mode(), err)
	}
	if again := Load(Options{Dir: dir}); again.Has(ProblemExposed) {
		t.Fatal("a tightened file still warns")
	}
}

func TestREQ03FS_TokenFileRules(t *testing.T) {
	dir := configDir(t)
	writeTokenFile(t, dir, `{"origin":"http://localhost:10767","token":"from-file"}`, 0o600)
	cred := filepath.Join(t.TempDir(), "cred")
	if err := os.WriteFile(cred, []byte("from-env-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvFile: cred})})
	if s.Source() != SourceEnvFile || !s.Matches("http://localhost:10767") {
		t.Fatalf("env file not used: %v", s.Source())
	}
	s = Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvFile: cred, EnvToken: "from-env"})})
	if s.Source() != SourceEnv {
		t.Fatalf("env token must win: %v", s.Source())
	}
	loose := filepath.Join(t.TempDir(), "loose")
	if err := os.WriteFile(loose, []byte("tok"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chmod(loose, 0o640)
	for name, path := range map[string]string{"relative": "cred", "group readable": loose, "missing": filepath.Join(t.TempDir(), "none")} {
		s := Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvFile: path})})
		if !s.Has(ProblemUnreadableEnvFile) || s.Source() != SourceFile {
			t.Errorf("%s: problems %v source %v", name, s.Problems(), s.Source())
		}
	}
	bad := filepath.Join(t.TempDir(), "bad")
	os.WriteFile(bad, []byte("two words"), 0o600)
	if s := Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvFile: bad})}); !s.Has(ProblemInvalidEnvFile) {
		t.Errorf("invalid env file token accepted: %v", s.Problems())
	}
	if err := Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvFile: cred})}).Save(Bound{Origin: "http://localhost:10767", Value: mustNew(t, "x")}); !errors.Is(err, ErrEnvOwned) {
		t.Fatalf("an env-file token was written back: %v", err)
	}
	if b, _ := os.ReadFile(cred); string(b) != "from-env-file\n" {
		t.Fatal("the env file was modified")
	}
}

func mustNew(t *testing.T, v string) Secret {
	t.Helper()
	s, err := New(v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNET05_EnvTokenIsBoundToTheEnvBase(t *testing.T) {
	s := Load(Options{Getenv: envOf(map[string]string{EnvToken: "tok", EnvBase: "https://Cider.Example:9000/"})})
	if s.BoundOrigin() != "https://cider.example:9000" {
		t.Fatalf("origin = %q", s.BoundOrigin())
	}
	if s.For("http://localhost:10767").IsSet() {
		t.Fatal("token handed to a different origin")
	}
	if !s.For("https://cider.example:9000").IsSet() {
		t.Fatal("token withheld from its own origin")
	}
	if d := Load(Options{Getenv: envOf(map[string]string{EnvToken: "tok"})}); d.BoundOrigin() != "http://localhost:10767" {
		t.Fatalf("default origin = %q", d.BoundOrigin())
	}
}

func TestNET05_RebindSavesTheNewOrigin(t *testing.T) {
	dir := configDir(t)
	s := Load(Options{Dir: dir})
	if err := s.Save(Bound{Origin: "http://localhost:10767", Value: mustNew(t, "tok")}); err != nil {
		t.Fatal(err)
	}
	if err := s.Rebind("http://192.168.1.5:10767"); err != nil {
		t.Fatal(err)
	}
	again := Load(Options{Dir: dir})
	if again.BoundOrigin() != "http://192.168.1.5:10767" || again.Matches("http://localhost:10767") {
		t.Fatalf("reloaded origin = %q", again.BoundOrigin())
	}
	if err := again.Rebind("ftp://x"); !errors.Is(err, ErrOrigin) {
		t.Fatalf("bad origin: %v", err)
	}
	env := Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvToken: "envtok"})})
	if err := env.Rebind("http://10.0.0.2:1"); err != nil || env.BoundOrigin() != "http://10.0.0.2:1" {
		t.Fatalf("env rebind: %v %q", err, env.BoundOrigin())
	}
	if Load(Options{Dir: dir}).BoundOrigin() != "http://192.168.1.5:10767" {
		t.Fatal("an env rebind reached the secrets file")
	}
}

func TestSECFS20_SharedValidatorRejectsEverySource(t *testing.T) {
	dir := configDir(t)
	if s := Load(Options{Getenv: envOf(map[string]string{EnvToken: "a\r\nX-Evil: 1"})}); !s.Has(ProblemInvalidEnv) || s.Source() != SourceNone {
		t.Fatalf("env: %v %v", s.Problems(), s.Source())
	}
	for _, body := range []string{`{"origin":"http://localhost:10767","token":"a b"}`, `{"origin":"file:///x","token":"t"}`, `not json`, `{"origin":"http://u:p@h:1","token":"t"}`} {
		writeTokenFile(t, dir, body, 0o600)
		if s := Load(Options{Dir: dir}); !s.Has(ProblemInvalidFile) || s.Source() != SourceNone {
			t.Errorf("%s: %v %v", body, s.Problems(), s.Source())
		}
	}
}

func TestSECFS20_SentinelInNoFileOrError(t *testing.T) {
	dir := configDir(t)
	env := Load(Options{Dir: dir, Getenv: envOf(map[string]string{EnvToken: storeSentinel})})
	if err := env.Save(Bound{Origin: "http://localhost:10767", Value: mustNew(t, storeSentinel)}); err == nil || strings.Contains(err.Error(), storeSentinel) {
		t.Fatalf("save over an env token: %v", err)
	}
	env.Rebind("http://localhost:1")
	if err := env.Delete(); err == nil || strings.Contains(err.Error(), storeSentinel) {
		t.Fatalf("delete of an env token: %v", err)
	}
	for _, v := range []string{fmt.Sprintf("%+v", env), fmt.Sprintf("%#v", env.Cred()), fmt.Sprint(env.Cred())} {
		if strings.Contains(v, storeSentinel) {
			t.Fatalf("formatted store leaks the token: %s", v)
		}
	}
	if hits := filesContaining(t, filepath.Dir(dir), storeSentinel); len(hits) > 0 {
		t.Fatalf("env token written to %v", hits)
	}
	s := Load(Options{Dir: dir})
	if err := s.Save(Bound{Origin: "ftp://x", Value: mustNew(t, storeSentinel)}); err == nil || strings.Contains(err.Error(), storeSentinel) {
		t.Fatalf("invalid save: %v", err)
	}
	if err := s.Save(Bound{Origin: "http://localhost:10767", Value: mustNew(t, storeSentinel)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if hits := filesContaining(t, filepath.Dir(dir), storeSentinel); len(hits) > 0 {
		t.Fatalf("deleted token still on disk: %v", hits)
	}
	if again := Load(Options{Dir: dir}); again.Source() != SourceNone {
		t.Fatal("deleted token reloaded")
	}
}

func TestLoadWithoutASecretsDirCreatesNothing(t *testing.T) {
	dir := configDir(t)
	if s := Load(Options{Dir: dir}); s.Source() != SourceNone || len(s.Problems()) != 0 {
		t.Fatalf("empty dir: %v %v", s.Source(), s.Problems())
	}
	if _, err := os.Lstat(filepath.Join(dir, DirName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("loading created the secrets dir")
	}
}
