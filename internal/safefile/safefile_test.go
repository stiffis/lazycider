package safefile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func openTestDir(t *testing.T) *Dir {
	t.Helper()
	d, err := OpenDir(t.TempDir(), "app")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestFS06_OpenDirCreatesOnlyTheLastComponentWith0700(t *testing.T) {
	parent := t.TempDir()
	if _, err := OpenDir(filepath.Join(parent, "missing"), "app"); err == nil {
		t.Fatal("OpenDir created a missing parent")
	}
	d, err := OpenDir(parent, "app")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	fi, err := os.Stat(d.Path())
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v %v", fi.Mode(), err)
	}
}

func TestFS06_OpenDirTightensAReadableDirThroughTheDescriptor(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "app")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := OpenDir(parent, "app")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o700 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
}

func TestFS06_SymlinkedDirIsRefused(t *testing.T) {
	parent := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(parent, "app")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDir(parent, "app"); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
}

func TestFS06_GroupWritableDirIsRefused(t *testing.T) {
	for _, mode := range []os.FileMode{0o770, 0o707, 0o777} {
		parent := t.TempDir()
		path := filepath.Join(parent, "app")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenDir(parent, "app"); !errors.Is(err, ErrUnsafe) {
			t.Fatalf("mode %o: err = %v, want ErrUnsafe", mode, err)
		}
	}
}

func TestFS06_RegularFileInPlaceOfTheDirIsRefused(t *testing.T) {
	parent := t.TempDir()
	if err := os.WriteFile(filepath.Join(parent, "app"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDir(parent, "app"); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
}

func TestFS06_RelativeParentIsRefused(t *testing.T) {
	if _, err := OpenDir("relative", "app"); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("err = %v", err)
	}
}

func TestREQ01FS_NamesAreValidated(t *testing.T) {
	d := openTestDir(t)
	long := string(bytes.Repeat([]byte("a"), 129))
	for _, name := range []string{"", ".", "..", "..x", "a/b", "../x", "a b", "a\x00", "é", long} {
		if err := d.WriteAtomic(name, []byte("x")); !errors.Is(err, ErrName) {
			t.Errorf("WriteAtomic(%q) = %v", name, err)
		}
		if _, _, err := d.ReadFile(name, 1); !errors.Is(err, ErrName) {
			t.Errorf("ReadFile(%q) = %v", name, err)
		}
		if err := d.Remove(name); !errors.Is(err, ErrName) {
			t.Errorf("Remove(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"state.json", ".state.json.tmp", "A-z_0.9"} {
		if err := checkName(name); err != nil {
			t.Errorf("checkName(%q) = %v", name, err)
		}
	}
}

func TestREQ01FS_WriteAtomicRoundTripsWith0600(t *testing.T) {
	d := openTestDir(t)
	if err := d.WriteAtomic("f.json", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(d.Path(), "f.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteAtomic("f.json", []byte("two")); err != nil {
		t.Fatal(err)
	}
	b, id, err := d.ReadFile("f.json", 16)
	if err != nil || string(b) != "two" || id.Size != 3 {
		t.Fatalf("%q %+v %v", b, id, err)
	}
	fi, _ := os.Stat(filepath.Join(d.Path(), "f.json"))
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", fi.Mode().Perm())
	}
	if _, err := os.Lstat(filepath.Join(d.Path(), ".f.json.tmp")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("temp left behind: %v", err)
	}
	if d.Changed("f.json", id) {
		t.Fatal("Changed reports an untouched file")
	}
	if err := d.WriteAtomic("f.json", []byte("three")); err != nil {
		t.Fatal(err)
	}
	if !d.Changed("f.json", id) {
		t.Fatal("Changed misses a rewrite")
	}
}

func TestFS04_StaleTempIsReplaced(t *testing.T) {
	d := openTestDir(t)
	stale := filepath.Join(d.Path(), ".f.json.tmp")
	if err := os.WriteFile(stale, []byte("crash leftover"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteAtomic("f.json", []byte("fresh")); err != nil {
		t.Fatal(err)
	}
	b, _, err := d.ReadFile("f.json", 16)
	if err != nil || string(b) != "fresh" {
		t.Fatalf("%q %v", b, err)
	}
	if _, err := os.Lstat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("leftover still present: %v", err)
	}
}

func TestFS04_ForeignTempIsNeverRemoved(t *testing.T) {
	d := openTestDir(t)
	target := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(d.Path(), ".f.json.tmp")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteAtomic("f.json", []byte("x")); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlinked temp was removed: %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("symlink target written: %q", b)
	}
}

func TestFS09_DirectoryIsSyncedAfterRename(t *testing.T) {
	d := openTestDir(t)
	if err := d.WriteAtomic("f.json", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if d.dirSyncs != 1 {
		t.Fatalf("dir syncs = %d, want 1", d.dirSyncs)
	}
	if err := d.WriteAtomic("f.json", []byte("b")); err != nil {
		t.Fatal(err)
	}
	if d.dirSyncs != 2 {
		t.Fatalf("dir syncs = %d, want 2", d.dirSyncs)
	}
}

func TestFS09_UnchangedBytesSkipTheWrite(t *testing.T) {
	d := openTestDir(t)
	if err := d.WriteAtomic("f.json", []byte("same")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := d.Chtimes("f.json", old); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(filepath.Join(d.Path(), "f.json"))
	syncs := d.dirSyncs
	if err := d.WriteAtomic("f.json", []byte("same")); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(filepath.Join(d.Path(), "f.json"))
	if !after.ModTime().Equal(before.ModTime()) || !sameFile(before, after) || d.dirSyncs != syncs {
		t.Fatal("unchanged bytes were rewritten")
	}
}

func TestREQ01FS_SymlinkedTargetIsManagedAndNeverReplaced(t *testing.T) {
	d := openTestDir(t)
	target := filepath.Join(t.TempDir(), "dotfile")
	if err := os.WriteFile(target, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(d.Path(), "f.json")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.ReadFile("f.json", 16); !errors.Is(err, ErrManaged) {
		t.Fatalf("ReadFile err = %v", err)
	}
	if err := d.WriteAtomic("f.json", []byte("x")); !errors.Is(err, ErrManaged) {
		t.Fatalf("WriteAtomic err = %v", err)
	}
	if fi, _ := os.Lstat(filepath.Join(d.Path(), "f.json")); fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatal("the link was replaced")
	}
}

func TestFS06_FIFOIsRefusedWithoutBlocking(t *testing.T) {
	d := openTestDir(t)
	if err := syscall.Mkfifo(filepath.Join(d.Path(), "f.json"), 0o600); err != nil {
		t.Skip("mkfifo:", err)
	}
	start := time.Now()
	_, _, err := d.ReadFile("f.json", 16)
	if !errors.Is(err, ErrUnsafe) {
		t.Fatalf("ReadFile err = %v", err)
	}
	if _, _, err := d.OpenRegular("f.json", 16); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("OpenRegular err = %v", err)
	}
	if el := time.Since(start); el > 10*time.Millisecond {
		t.Fatalf("FIFO took %v", el)
	}
}

func TestFS06_GroupWritableFileIsRefused(t *testing.T) {
	d := openTestDir(t)
	p := filepath.Join(d.Path(), "f.json")
	if err := os.WriteFile(p, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o662); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.ReadFile("f.json", 16); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("err = %v", err)
	}
	if err := d.WriteAtomic("f.json", []byte("x")); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("write err = %v", err)
	}
}

func TestREQ01FS_ReadCapIsEnforced(t *testing.T) {
	d := openTestDir(t)
	if err := d.WriteAtomic("f.json", bytes.Repeat([]byte("x"), 17)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.ReadFile("f.json", 16); !errors.Is(err, ErrTooBig) {
		t.Fatalf("err = %v", err)
	}
	if _, _, err := d.OpenRegular("f.json", 16); !errors.Is(err, ErrTooBig) {
		t.Fatalf("OpenRegular err = %v", err)
	}
	if b, _, err := d.ReadFile("f.json", 17); err != nil || len(b) != 17 {
		t.Fatalf("%d %v", len(b), err)
	}
}

func TestREQ01FS_MissingFileIsNotExist(t *testing.T) {
	d := openTestDir(t)
	if _, _, err := d.ReadFile("absent.json", 16); !os.IsNotExist(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestFS04_CreateExclAndPublish(t *testing.T) {
	d := openTestDir(t)
	f, err := d.CreateExcl("abc.img.tmp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateExcl("abc.img.tmp"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second CreateExcl = %v", err)
	}
	if _, err := f.Write([]byte("png")); err != nil {
		t.Fatal(err)
	}
	if err := d.Publish(f, "abc.img"); err != nil {
		t.Fatal(err)
	}
	b, _, err := d.ReadFile("abc.img", 8)
	if err != nil || string(b) != "png" {
		t.Fatalf("%q %v", b, err)
	}
	entries, err := d.ReadDir(10)
	if err != nil || len(entries) != 1 || entries[0].Name() != "abc.img" {
		t.Fatalf("entries %v %v", entries, err)
	}
	if err := d.Rename("abc.img", "def.img"); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove("def.img"); err != nil {
		t.Fatal(err)
	}
	if entries, _ := d.ReadDir(10); len(entries) != 0 {
		t.Fatalf("entries %v", entries)
	}
}

func TestREQ01FS_TreeRejectsEscapes(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "song.flac"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(base, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenTree("relative"); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("relative tree: %v", err)
	}
	tr, err := OpenTree(base)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	f, fi, err := tr.OpenRegular("song.flac", 8, true)
	if err != nil || fi.Size() != 3 {
		t.Fatalf("%v %v", fi, err)
	}
	f.Close()
	for _, rel := range []string{"", "/etc/passwd", "../x", "a/../../x", "a\x00b"} {
		if _, _, err := tr.OpenRegular(rel, 8, false); !errors.Is(err, ErrName) {
			t.Errorf("OpenRegular(%q) = %v", rel, err)
		}
	}
	if _, _, err := tr.OpenRegular("link", 8, false); err == nil {
		t.Error("followed a link out of the tree")
	}
	if _, _, err := tr.OpenRegular("fifo", 8, false); !errors.Is(err, ErrUnsafe) {
		t.Errorf("fifo: %v", err)
	}
	if _, _, err := tr.OpenRegular("song.flac", 2, false); !errors.Is(err, ErrTooBig) {
		t.Errorf("cap: %v", err)
	}
}

func outsideFile(t *testing.T, name string, data []byte, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func outsideFIFO(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestREQ02FS_ManagedFIFODoesNotHang(t *testing.T) {
	d := openTestDir(t)
	if err := os.Symlink(outsideFIFO(t), filepath.Join(d.Path(), "config.json")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, _, err := d.ReadManaged("config.json", 64<<10, 2*time.Second)
	if !errors.Is(err, ErrUnsafe) {
		t.Fatalf("err = %v, want ErrUnsafe", err)
	}
	if el := time.Since(start); el > time.Second {
		t.Fatalf("managed FIFO read took %v", el)
	}
}

func TestREQ02FS_ManagedLinkAppliesTheDescriptorChecks(t *testing.T) {
	d := openTestDir(t)
	link := func(target string) {
		t.Helper()
		p := filepath.Join(d.Path(), "config.json")
		os.Remove(p)
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	link(outsideFile(t, "ok.json", []byte(`{"version":1}`), 0o644))
	b, id, err := d.ReadManaged("config.json", 64, time.Second)
	if err != nil || string(b) != `{"version":1}` || id.Ino == 0 {
		t.Fatalf("read = %q %+v %v", b, id, err)
	}
	link(outsideFile(t, "gw.json", []byte(`{}`), 0o664))
	if _, _, err := d.ReadManaged("config.json", 64, time.Second); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("group-writable target: %v", err)
	}
	link(outsideFile(t, "big.json", make([]byte, 65), 0o600))
	if _, _, err := d.ReadManaged("config.json", 64, time.Second); !errors.Is(err, ErrTooBig) {
		t.Fatalf("oversize target: %v", err)
	}
	link(filepath.Join(t.TempDir(), "missing.json"))
	if _, _, err := d.ReadManaged("config.json", 64, time.Second); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("dangling link: %v", err)
	}
	if err := d.WriteAtomic("plain.json", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.ReadManaged("plain.json", 64, time.Second); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("regular file through ReadManaged: %v", err)
	}
}

func TestREQ02FS_ManagedReadHonoursTheDeadline(t *testing.T) {
	start := time.Now()
	_, _, err := withDeadline(20*time.Millisecond, func() ([]byte, FileID, error) {
		time.Sleep(time.Second)
		return nil, FileID{}, nil
	})
	if !errors.Is(err, ErrTimeout) || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

func TestREQ03FS_TokenFileRules(t *testing.T) {
	good := outsideFile(t, "token", []byte("tok"), 0o600)
	f, fi, err := OpenRegularAbs(good, 4096)
	if err != nil || fi.Size() != 3 {
		t.Fatalf("owned 0600 file: %v", err)
	}
	f.Close()
	cases := []struct {
		name string
		path string
		want error
	}{
		{"relative", "token", ErrUnsafe},
		{"nul", good + "\x00", ErrUnsafe},
		{"group readable", outsideFile(t, "t640", []byte("tok"), 0o640), ErrUnsafe},
		{"world readable", outsideFile(t, "t644", []byte("tok"), 0o644), ErrUnsafe},
		{"too big", outsideFile(t, "tbig", make([]byte, 4097), 0o600), ErrTooBig},
		{"fifo", outsideFIFO(t), ErrUnsafe},
		{"directory", t.TempDir(), ErrUnsafe},
	}
	for _, c := range cases {
		start := time.Now()
		f, _, err := OpenRegularAbs(c.path, 4096)
		if f != nil {
			f.Close()
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
		if time.Since(start) > time.Second {
			t.Errorf("%s: blocked", c.name)
		}
	}
	if fi, err := os.Stat("/etc/passwd"); err == nil && fi.Mode().Perm()&0o077 != 0 {
		if f, _, err := OpenRegularAbs("/etc/passwd", 1<<20); !errors.Is(err, ErrUnsafe) {
			if f != nil {
				f.Close()
			}
			t.Errorf("root-owned world-readable file accepted: %v", err)
		}
	}
}

func TestREQ03FS_RootCredentialModes(t *testing.T) {
	for _, c := range []struct {
		uid  uint32
		perm os.FileMode
		ok   bool
	}{
		{0, 0o400, true}, {0, 0o440, true}, {0, 0o600, true}, {0, 0o644, false}, {0, 0o444, false},
		{euid(), 0o600, true}, {euid(), 0o400, true}, {euid(), 0o640, false}, {euid() + 1, 0o600, euid()+1 == 0},
	} {
		err := checkFollowedPerm(c.uid, c.perm)
		if (err == nil) != c.ok {
			t.Errorf("uid %d mode %o: err = %v", c.uid, c.perm, err)
		}
	}
}

func TestREQ03FS_ReadPrivateTightensAnExposedFile(t *testing.T) {
	d := openTestDir(t)
	p := filepath.Join(d.Path(), "cider.token")
	if err := os.WriteFile(p, []byte("tok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	b, _, exposed, err := d.ReadPrivate("cider.token", 4096)
	if err != nil || string(b) != "tok" || !exposed {
		t.Fatalf("read = %q exposed=%v %v", b, exposed, err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 0600", fi.Mode().Perm())
	}
	if _, _, exposed, err := d.ReadPrivate("cider.token", 4096); err != nil || exposed {
		t.Fatalf("second read exposed=%v %v", exposed, err)
	}
	if err := os.Chmod(p, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := d.ReadPrivate("cider.token", 4096); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("world-writable token: %v", err)
	}
}

func TestOpenDirIfExistsNeverCreates(t *testing.T) {
	parent := t.TempDir()
	if _, err := OpenDirIfExists(parent, "secrets"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(parent, "secrets")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("OpenDirIfExists created the directory")
	}
}

func TestFS09_SyncsCountsDirectoryFsyncs(t *testing.T) {
	d := openTestDir(t)
	if err := d.WriteAtomic("f.json", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteAtomic("f.json", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if n := d.Syncs(); n != 1 {
		t.Fatalf("Syncs = %d, want 1", n)
	}
}

func TestREQ01FS_ConcurrentWritersNeverExposePartialFiles(t *testing.T) {
	d := openTestDir(t)
	if err := d.WriteAtomic("f.json", []byte(`{"n":0}`)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 8)
	for i := range 8 {
		go func() { done <- d.WriteAtomic("f.json", []byte(`{"n":`+string(rune('1'+i))+`}`)) }()
	}
	for range 50 {
		b, err := os.ReadFile(filepath.Join(d.Path(), "f.json"))
		if err != nil || len(b) != 7 {
			t.Fatalf("reader saw %q %v", b, err)
		}
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestREQ01FS_SecondInstanceLockTimesOut(t *testing.T) {
	d := openTestDir(t)
	other, err := os.Open(d.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := flock(other, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := d.WriteAtomic("f.json", []byte("x")); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want ErrLocked", err)
	}
	if el := time.Since(start); el < lockWait || el > lockWait+500*time.Millisecond {
		t.Fatalf("lock wait %v", el)
	}
	if err := unlock(other); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteAtomic("f.json", []byte("x")); err != nil {
		t.Fatal(err)
	}
}
