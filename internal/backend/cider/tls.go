package cider

import (
	"crypto/x509"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/stiffis/lazycider/internal/safefile"
)

const (
	OptCAFile = "caFile"
	maxCAFile = 64 << 10
)

var (
	errCAPath = errors.New("caFile must be an absolute path")
	errCAFile = errors.New("caFile holds no PEM certificate")
	errCASize = errors.New("caFile is larger than 64 KiB")
)

func validateCAFile(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if !filepath.IsAbs(v) || strings.ContainsRune(v, 0) {
		return errCAPath
	}
	return nil
}

func caPool(r io.Reader) (*x509.CertPool, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxCAFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxCAFile {
		return nil, errCASize
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(b) {
		return nil, errCAFile
	}
	return pool, nil
}

func loadCAFile(path string) (*x509.CertPool, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	if err := validateCAFile(path); err != nil {
		return nil, err
	}
	f, _, err := safefile.OpenRegularAbs(path, maxCAFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return caPool(f)
}

func caReason(err error) string {
	switch {
	case errors.Is(err, errCAPath), errors.Is(err, errCAFile), errors.Is(err, errCASize):
		return err.Error()
	case errors.Is(err, safefile.ErrUnsafe):
		return OptCAFile + ": refused as unsafe or not yet supported"
	}
	return OptCAFile + ": unreadable"
}
