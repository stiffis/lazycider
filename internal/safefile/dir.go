package safefile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	ErrUnsafe  = errors.New("safefile: untrusted path")
	ErrManaged = errors.New("safefile: managed symlink")
	ErrTooBig  = errors.New("safefile: file too large")
	ErrLocked  = errors.New("safefile: another instance is writing")
	ErrName    = errors.New("safefile: invalid name")
)

const maxName = 128

type Dir struct {
	path     string
	root     *os.Root
	dir      *os.File
	mu       sync.Mutex
	dirSyncs int
}

type FileID struct {
	Dev, Ino uint64
	Size     int64
	Mtime    time.Time
}

func unsafeErr(reason string) error { return fmt.Errorf("%w: %s", ErrUnsafe, reason) }

func checkName(name string) error {
	if name == "" || len(name) > maxName || name == "." || len(name) >= 2 && name[:2] == ".." {
		return ErrName
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return ErrName
		}
	}
	return nil
}

func trusted(fi os.FileInfo) (statInfo, error) {
	st, ok := statOf(fi)
	if !ok {
		return st, unsafeErr("no owner information")
	}
	if st.uid != euid() {
		return st, unsafeErr("owned by another user")
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return st, unsafeErr("writable by group or others")
	}
	return st, nil
}

func idOf(fi os.FileInfo) FileID {
	st, _ := statOf(fi)
	return FileID{Dev: st.dev, Ino: st.ino, Size: fi.Size(), Mtime: fi.ModTime()}
}

func sameFile(a, b os.FileInfo) bool {
	sa, oka := statOf(a)
	sb, okb := statOf(b)
	return oka && okb && sa.dev == sb.dev && sa.ino == sb.ino
}

func OpenDir(parent, name string) (*Dir, error) {
	if !filepath.IsAbs(parent) {
		return nil, unsafeErr("relative parent")
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	path := filepath.Join(parent, name)
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	li, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !li.IsDir() {
		return nil, unsafeErr("not a directory")
	}
	if _, err := trusted(li); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	d, err := pin(root, li)
	if err != nil {
		root.Close()
		return nil, err
	}
	d.path = path
	return d, nil
}

func pin(root *os.Root, li os.FileInfo) (*Dir, error) {
	f, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err == nil && (!fi.IsDir() || !sameFile(li, fi)) {
		err = unsafeErr("directory changed while opening")
	}
	if err == nil {
		_, err = trusted(fi)
	}
	if err == nil {
		err = f.Chmod(0o700)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Dir{root: root, dir: f}, nil
}

func (d *Dir) Path() string { return d.path }

func (d *Dir) openChecked(name string) (*os.File, os.FileInfo, error) {
	f, err := d.root.OpenFile(name, readFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = unsafeErr("not a regular file")
	}
	if err == nil {
		_, err = trusted(fi)
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, fi, nil
}

func readCapped(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, ErrTooBig
	}
	return b, nil
}

func (d *Dir) ReadFile(name string, max int64) ([]byte, FileID, error) {
	if err := checkName(name); err != nil {
		return nil, FileID{}, err
	}
	for range 2 {
		li, err := d.root.Lstat(name)
		if err != nil {
			return nil, FileID{}, err
		}
		if li.Mode()&fs.ModeSymlink != 0 {
			return nil, FileID{}, ErrManaged
		}
		if !li.Mode().IsRegular() {
			return nil, FileID{}, unsafeErr("not a regular file")
		}
		f, fi, err := d.openChecked(name)
		if err != nil {
			return nil, FileID{}, err
		}
		if !sameFile(li, fi) {
			f.Close()
			continue
		}
		if fi.Size() > max {
			f.Close()
			return nil, FileID{}, ErrTooBig
		}
		b, err := readCapped(f, max)
		f.Close()
		if err != nil {
			return nil, FileID{}, err
		}
		return b, idOf(fi), nil
	}
	return nil, FileID{}, unsafeErr("file changed while opening")
}

func (d *Dir) ReadManaged(name string, max int64, deadline time.Duration) ([]byte, FileID, error) {
	if err := checkName(name); err != nil {
		return nil, FileID{}, err
	}
	li, err := d.root.Lstat(name)
	if err != nil {
		return nil, FileID{}, err
	}
	if li.Mode()&fs.ModeSymlink == 0 {
		return nil, FileID{}, unsafeErr("not a managed link")
	}
	return withDeadline(deadline, func() ([]byte, FileID, error) {
		f, fi, err := openFollow(filepath.Join(d.path, name), max, ownerSelf)
		if err != nil {
			return nil, FileID{}, err
		}
		defer f.Close()
		b, err := readCapped(f, max)
		if err != nil {
			return nil, FileID{}, err
		}
		return b, idOf(fi), nil
	})
}

func (d *Dir) OpenRegular(name string, max int64) (*os.File, os.FileInfo, error) {
	if err := checkName(name); err != nil {
		return nil, nil, err
	}
	f, fi, err := d.openChecked(name)
	if err != nil {
		return nil, nil, err
	}
	if fi.Size() > max {
		f.Close()
		return nil, nil, ErrTooBig
	}
	return f, fi, nil
}

func (d *Dir) Remove(name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return d.root.Remove(name)
}

func (d *Dir) Rename(oldName, newName string) error {
	if err := checkName(oldName); err != nil {
		return err
	}
	if err := checkName(newName); err != nil {
		return err
	}
	return d.root.Rename(oldName, newName)
}

func (d *Dir) ReadDir(max int) ([]os.DirEntry, error) {
	f, err := d.root.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(max)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return entries, err
}

func (d *Dir) Lstat(name string) (os.FileInfo, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	return d.root.Lstat(name)
}

func (d *Dir) Chtimes(name string, t time.Time) error {
	li, err := d.Lstat(name)
	if err != nil {
		return err
	}
	if !li.Mode().IsRegular() {
		return unsafeErr("not a regular file")
	}
	return d.root.Chtimes(name, t, t)
}

func (d *Dir) Changed(name string, id FileID) bool {
	li, err := d.Lstat(name)
	if err != nil {
		return true
	}
	now := idOf(li)
	return now.Dev != id.Dev || now.Ino != id.Ino || now.Size != id.Size || !now.Mtime.Equal(id.Mtime)
}

func (d *Dir) Close() error {
	err := d.dir.Close()
	if rerr := d.root.Close(); err == nil {
		err = rerr
	}
	return err
}
