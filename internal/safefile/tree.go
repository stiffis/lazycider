package safefile

import (
	"os"
	"path/filepath"
	"strings"
)

type Tree struct {
	root *os.Root
}

func OpenTree(abs string) (*Tree, error) {
	if !filepath.IsAbs(abs) || strings.IndexByte(abs, 0) >= 0 {
		return nil, unsafeErr("tree root must be absolute")
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	return &Tree{root: root}, nil
}

func checkRel(rel string) error {
	if rel == "" || filepath.IsAbs(rel) || strings.IndexByte(rel, 0) >= 0 {
		return ErrName
	}
	for _, el := range strings.Split(filepath.ToSlash(rel), "/") {
		if el == ".." {
			return ErrName
		}
	}
	return nil
}

func (t *Tree) OpenRegular(rel string, max int64, requireOwner bool) (*os.File, os.FileInfo, error) {
	if err := checkRel(rel); err != nil {
		return nil, nil, err
	}
	f, err := t.root.OpenFile(rel, readFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = unsafeErr("not a regular file")
	}
	if err == nil && fi.Size() > max {
		err = ErrTooBig
	}
	if err == nil && requireOwner {
		if st, ok := statOf(fi); !ok || st.uid != euid() {
			err = unsafeErr("owned by another user")
		}
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, fi, nil
}

func (t *Tree) Close() error { return t.root.Close() }

func OpenRegularAbs(path string, max int64) (*os.File, os.FileInfo, error) {
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		return nil, nil, unsafeErr("path must be absolute")
	}
	return openFollow(filepath.Clean(path), max, ownerSelfOrRoot)
}
