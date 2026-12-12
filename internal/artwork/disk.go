package artwork

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/safefile"
)

const (
	maxDiskFiles = 300
	maxSweep     = 10_000
	badTTL       = 10 * time.Minute
	tmpTTL       = 15 * time.Minute
	touchAfter   = 24 * time.Hour
)

var entryName = regexp.MustCompile(`^[0-9a-f]{64}\.img(?:\.tmp)?$`)

func (s *Store) openDisk() (*safefile.Dir, error) {
	if s.opts.Dir != "" {
		return safefile.OpenDir(filepath.Dir(s.opts.Dir), filepath.Base(s.opts.Dir))
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	app, err := safefile.OpenDir(base, "lazycider")
	if err != nil {
		return nil, err
	}
	defer app.Close()
	return safefile.OpenDir(app.Path(), "artwork")
}

func (s *Store) loadRemote(ctx context.Context, key [sha256.Size]byte, side int, ref music.ArtworkRef, src backend.ArtworkSource, endpoint string) (*Image, error) {
	now := s.opts.Clock.Now()
	if s.badEntry(key, now) {
		return nil, errDecode
	}
	name := hex.EncodeToString(key[:]) + ".img"
	var dir *safefile.Dir
	var corrupt bool
	if s.opts.DiskBytes > 0 {
		dir, _ = s.openDisk()
		if dir != nil {
			defer dir.Close()
			img, err := s.readDisk(ctx, dir, name, now)
			if err == nil {
				return newThumbnail(imageID(ref, side), img, side)
			}
			corrupt = errors.Is(err, errDecode)
		}
	}
	reader, err := s.readSource(ctx, ref, src, endpoint)
	if err != nil {
		if corrupt && ctx.Err() == nil && !errors.Is(err, ErrBudget) {
			s.markBad(key, now)
		}
		return nil, err
	}
	img, err := decodeThumbnail(ctx, reader, s.opts.MaxPixels, maxThumbnailSide)
	if err != nil {
		if errors.Is(err, errDecode) {
			s.markBad(key, now)
		}
		return nil, err
	}
	thumbnail, err := newThumbnail(imageID(ref, side), img, side)
	if err != nil {
		return nil, err
	}
	if dir != nil && ctx.Err() == nil {
		data := thumbnail.png
		if img.Bounds().Size() != image.Pt(thumbnail.W, thumbnail.H) {
			full, err := newThumbnail(0, img, maxThumbnailSide)
			if err != nil {
				return nil, err
			}
			data = full.png
		}
		if int64(len(data)) <= s.opts.DiskBytes {
			s.diskMu.Lock()
			if publish(dir, name, data) == nil {
				_ = s.sweepDir(ctx, dir, now)
			}
			s.diskMu.Unlock()
		}
	}
	return thumbnail, nil
}

func (s *Store) badEntry(key [sha256.Size]byte, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until := s.bad[key]; now.Before(until) {
		return true
	}
	delete(s.bad, key)
	return false
}

func (s *Store) markBad(key [sha256.Size]byte, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bad) >= maxEntries {
		for hash, until := range s.bad {
			if !now.Before(until) {
				delete(s.bad, hash)
			}
		}
		if len(s.bad) >= maxEntries {
			for hash := range s.bad {
				delete(s.bad, hash)
				break
			}
		}
	}
	s.bad[key] = now.Add(badTTL)
}

func (s *Store) readDisk(ctx context.Context, dir *safefile.Dir, name string, now time.Time) (*image.RGBA, error) {
	f, info, err := dir.OpenRegular(name, s.opts.MaxBytes)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := decodeThumbnail(ctx, io.NewSectionReader(f, 0, s.opts.MaxBytes), s.opts.MaxPixels, maxThumbnailSide)
	if errors.Is(err, errDecode) {
		s.diskMu.Lock()
		if current, statErr := dir.Lstat(name); statErr == nil && os.SameFile(info, current) {
			_ = dir.Remove(name)
		}
		s.diskMu.Unlock()
	}
	if err == nil && now.Sub(info.ModTime()) >= touchAfter {
		_ = dir.Chtimes(name, now)
	}
	return img, err
}

func publish(dir *safefile.Dir, name string, data []byte) error {
	tmp := name + ".tmp"
	f, err := dir.CreateExcl(tmp)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = dir.Remove(tmp)
		return err
	}
	return dir.Publish(f, name)
}

type diskEntry struct {
	name  string
	mtime time.Time
	size  int64
}

func (s *Store) sweep(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := s.openDisk()
	if err != nil {
		return err
	}
	defer dir.Close()
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	return s.sweepDir(ctx, dir, s.opts.Clock.Now())
}

func (s *Store) sweepDir(ctx context.Context, dir *safefile.Dir, now time.Time) error {
	all, err := dir.ReadDir(maxSweep)
	if err != nil {
		return err
	}
	var entries []diskEntry
	var used int64
	var firstErr error
	remove := func(name string) {
		if err := dir.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	for _, item := range all {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := item.Name()
		if !entryName.MatchString(name) || !item.Type().IsRegular() {
			continue
		}
		info, err := dir.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != uint32(os.Geteuid()) {
			continue
		}
		if strings.HasSuffix(name, ".tmp") {
			if now.Sub(info.ModTime()) >= tmpTTL {
				remove(name)
			}
			continue
		}
		size := info.Size()
		if size > s.opts.DiskBytes || s.opts.DiskBytes <= 0 {
			remove(name)
			continue
		}
		used += size
		entries = append(entries, diskEntry{name: name, mtime: info.ModTime(), size: size})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].mtime.Before(entries[j].mtime) })
	for i, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(entries)-i <= maxDiskFiles && used <= s.opts.DiskBytes {
			break
		}
		remove(entry.name)
		used -= entry.size
	}
	return firstErr
}
