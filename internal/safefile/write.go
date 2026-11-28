package safefile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func (d *Dir) WriteAtomic(name string, data []byte) error {
	if err := checkName(name); err != nil {
		return err
	}
	tmp := "." + name + ".tmp"
	if err := checkName(tmp); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := lock(d.dir); err != nil {
		return err
	}
	defer unlock(d.dir)
	same, err := d.unchanged(name, data)
	if err != nil || same {
		return err
	}
	f, err := d.createTemp(tmp)
	if err != nil {
		return err
	}
	if err := d.commit(f, tmp, name, data); err != nil {
		d.root.Remove(tmp)
		return err
	}
	return nil
}

func (d *Dir) unchanged(name string, data []byte) (bool, error) {
	li, err := d.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if li.Mode()&fs.ModeSymlink != 0 {
		return false, ErrManaged
	}
	if !li.Mode().IsRegular() {
		return false, unsafeErr("not a regular file")
	}
	if _, err := trusted(li); err != nil {
		return false, err
	}
	if li.Size() != int64(len(data)) {
		return false, nil
	}
	old, _, err := d.ReadFile(name, int64(len(data)))
	return err == nil && bytes.Equal(old, data), nil
}

func (d *Dir) createTemp(tmp string) (*os.File, error) {
	f, err := d.root.OpenFile(tmp, createFlags, 0o600)
	if !errors.Is(err, fs.ErrExist) {
		return f, err
	}
	li, lerr := d.root.Lstat(tmp)
	if lerr != nil {
		return nil, lerr
	}
	if !li.Mode().IsRegular() {
		return nil, unsafeErr("leftover temp is not a regular file")
	}
	st, ok := statOf(li)
	if !ok || st.uid != euid() {
		return nil, unsafeErr("leftover temp owned by another user")
	}
	if err := d.root.Remove(tmp); err != nil {
		return nil, err
	}
	return d.root.OpenFile(tmp, createFlags, 0o600)
}

func (d *Dir) commit(f *os.File, tmp, name string, data []byte) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(0o600)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = d.root.Rename(tmp, name)
	}
	if err == nil {
		err = d.syncDir()
	}
	return err
}

func (d *Dir) syncDir() error {
	d.dirSyncs++
	return d.dir.Sync()
}

func (d *Dir) CreateExcl(name string) (*os.File, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	return d.root.OpenFile(name, createFlags, 0o600)
}

func (d *Dir) Publish(tmp *os.File, final string) error {
	base := filepath.Base(tmp.Name())
	if err := checkName(base); err != nil {
		tmp.Close()
		return err
	}
	if err := checkName(final); err != nil {
		tmp.Close()
		d.root.Remove(base)
		return err
	}
	err := tmp.Sync()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = d.root.Rename(base, final)
	}
	if err != nil {
		d.root.Remove(base)
	}
	return err
}
