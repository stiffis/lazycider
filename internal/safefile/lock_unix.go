//go:build unix

package safefile

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const (
	readFlags   = os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_CLOEXEC
	createFlags = os.O_WRONLY | os.O_CREATE | os.O_EXCL | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	lockWait    = 200 * time.Millisecond
	lockStep    = 10 * time.Millisecond
)

type statInfo struct {
	uid      uint32
	dev, ino uint64
}

func statOf(fi os.FileInfo) (statInfo, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return statInfo{}, false
	}
	return statInfo{uid: st.Uid, dev: uint64(st.Dev), ino: uint64(st.Ino)}, true
}

func euid() uint32 { return uint32(os.Geteuid()) }

func flock(f *os.File, how int) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := rc.Control(func(fd uintptr) { ferr = syscall.Flock(int(fd), how) }); err != nil {
		return err
	}
	return ferr
}

func lock(f *os.File) error {
	deadline := time.Now().Add(lockWait)
	for {
		err := flock(f, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return err
		}
		if time.Now().After(deadline) {
			return ErrLocked
		}
		time.Sleep(lockStep)
	}
}

func unlock(f *os.File) error { return flock(f, syscall.LOCK_UN) }
