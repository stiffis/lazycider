package safefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

var ErrTimeout = errors.New("safefile: read deadline exceeded")

type ownerRule uint8

const (
	ownerSelf ownerRule = iota
	ownerSelfOrRoot
)

const followFlags = os.O_RDONLY | syscall.O_NONBLOCK | syscall.O_CLOEXEC

func openFollow(path string, max int64, rule ownerRule) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, followFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err == nil {
		err = checkFollowed(fi, max, rule)
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, fi, nil
}

func checkFollowed(fi os.FileInfo, max int64, rule ownerRule) error {
	if !fi.Mode().IsRegular() {
		return unsafeErr("not a regular file")
	}
	st, ok := statOf(fi)
	if !ok {
		return unsafeErr("no owner information")
	}
	perm := fi.Mode().Perm()
	var err error
	if rule == ownerSelf {
		err = checkOwnedPerm(st.uid, perm)
	} else {
		err = checkFollowedPerm(st.uid, perm)
	}
	if err != nil {
		return err
	}
	if fi.Size() > max {
		return ErrTooBig
	}
	return nil
}

func checkOwnedPerm(uid uint32, perm os.FileMode) error {
	if uid != euid() {
		return unsafeErr("owned by another user")
	}
	if perm&0o022 != 0 {
		return unsafeErr("writable by group or others")
	}
	return nil
}

func checkFollowedPerm(uid uint32, perm os.FileMode) error {
	switch {
	case uid == 0 && (perm == 0o400 || perm == 0o440):
		return nil
	case uid != euid() && uid != 0:
		return unsafeErr("owned by another user")
	case perm&0o077 != 0:
		return unsafeErr("readable by group or others")
	}
	return nil
}

func withDeadline(d time.Duration, read func() ([]byte, FileID, error)) ([]byte, FileID, error) {
	if d <= 0 {
		return read()
	}
	type result struct {
		b   []byte
		id  FileID
		err error
	}
	done := make(chan result, 1)
	go func() {
		b, id, err := read()
		done <- result{b, id, err}
	}()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case r := <-done:
		return r.b, r.id, r.err
	case <-t.C:
		return nil, FileID{}, ErrTimeout
	}
}

func OpenDirIfExists(parent, name string) (*Dir, error) {
	if !filepath.IsAbs(parent) {
		return nil, unsafeErr("relative parent")
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(parent, name)); err != nil {
		return nil, err
	}
	return OpenDir(parent, name)
}

func (d *Dir) ReadPrivate(name string, max int64) ([]byte, FileID, bool, error) {
	if err := checkName(name); err != nil {
		return nil, FileID{}, false, err
	}
	li, err := d.root.Lstat(name)
	if err != nil {
		return nil, FileID{}, false, err
	}
	var f *os.File
	var fi os.FileInfo
	if li.Mode()&fs.ModeSymlink != 0 {
		f, fi, err = openFollow(filepath.Join(d.path, name), max, ownerSelf)
	} else {
		f, fi, err = d.openChecked(name)
		if err == nil && !sameFile(li, fi) {
			err = unsafeErr("file changed while opening")
		}
		if err == nil && fi.Size() > max {
			err = ErrTooBig
		}
		if err != nil && f != nil {
			f.Close()
		}
	}
	if err != nil {
		return nil, FileID{}, false, err
	}
	defer f.Close()
	exposed := fi.Mode().Perm()&0o077 != 0
	if exposed {
		if err := f.Chmod(0o600); err != nil {
			return nil, FileID{}, true, err
		}
	}
	b, err := readCapped(f, max)
	if err != nil {
		return nil, FileID{}, exposed, err
	}
	return b, idOf(fi), exposed, nil
}

func (d *Dir) Syncs() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dirSyncs
}
