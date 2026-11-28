package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFS11_ConfigPathsLiveInTheTestRoot(t *testing.T) {
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dir, testRoot) || dir != filepath.Join(base, DirName) {
		t.Fatalf("config dir %q escapes the isolated root %q", dir, testRoot)
	}
	f, err := File()
	if err != nil || filepath.Base(f) != FileName || filepath.Dir(f) != dir {
		t.Fatalf("config file %q, %v", f, err)
	}
}

func TestDefaultArtworkCacheIs64MiB(t *testing.T) {
	if got := Defaults().Artwork.CacheMaxMB; got != 64 {
		t.Fatalf("artwork.cacheMaxMB default %d, want 64", got)
	}
}
