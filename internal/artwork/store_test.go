package artwork

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
)

func testStore(t *testing.T, opts StoreOptions) *Store {
	t.Helper()
	store, err := NewStore(opts)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestNET01_ArtworkRefusesLoopbackAndMetadata(t *testing.T) {
	store := testStore(t, StoreOptions{HTTP: mockTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("private URL reached the transport")
		return nil, ErrSource
	})})
	for _, raw := range []string{"http://127.0.0.1/cover", "http://169.254.169.254/cover", "http://[::ffff:127.0.0.1]/cover"} {
		if _, err := store.Load(t.Context(), music.ArtworkRef{URL: raw, Origin: music.ArtUntrusted}, 0, nil); !errors.Is(err, ErrSource) {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for _, address := range []string{"127.0.0.1:443", "[::ffff:127.0.0.1]:443", "169.254.169.254:443", "100.64.1.2:443", "198.19.0.1:443", "[64:ff9b::7f00:1]:443"} {
		if err := denyPrivate("tcp", address, nil); !errors.Is(err, ErrSource) {
			t.Errorf("%s: %v", address, err)
		}
	}
	if err := denyPrivate("tcp", "8.8.8.8:443", nil); err != nil {
		t.Error(err)
	}
}

func TestSECFS04_RedirectToPrivateRefused(t *testing.T) {
	calls := 0
	store := testStore(t, StoreOptions{HTTP: mockTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("Authorization") != "" || req.Header.Get("apptoken") != "" {
			t.Error("artwork carried backend credentials")
		}
		r := response(nil)
		r.StatusCode = http.StatusFound
		r.Header.Set("Location", "https://127.0.0.1/cover")
		return r, nil
	})})
	_, err := store.Load(t.Context(), music.ArtworkRef{URL: "https://cover.test/image", Origin: music.ArtUntrusted}, 0, nil)
	if err == nil || calls != 1 {
		t.Fatalf("redirect result %v after %d requests", err, calls)
	}
}

func TestRES02_BombRejectedBeforeDecode(t *testing.T) {
	data := pngBytes()
	binary.BigEndian.PutUint32(data[16:20], 16_384)
	binary.BigEndian.PutUint32(data[20:24], 16_384)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	store := testStore(t, StoreOptions{HTTP: mockTransport(func(*http.Request) (*http.Response, error) {
		return response(data[:33]), nil
	})})
	if _, err := store.Load(t.Context(), music.ArtworkRef{URL: "https://cover.test/oversized"}, 0, nil); !errors.Is(err, errDecode) {
		t.Fatalf("oversized PNG: %v", err)
	}
}

func TestFS01_TruncatedPNGRedownloaded(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	transport := mockTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return response(pngBytes()), nil
	})
	opts := StoreOptions{Dir: dir, HTTP: transport, DiskBytes: 1 << 20}
	ref := music.ArtworkRef{URL: "https://cover.test/image"}
	if _, err := testStore(t, opts).Load(t.Context(), ref, 0, nil); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || !entryName.MatchString(files[0].Name()) {
		t.Fatalf("published entries: %v, %v", files, err)
	}
	path := filepath.Join(dir, files[0].Name())
	if err := os.WriteFile(path, pngBytes()[:33], 0o600); err != nil {
		t.Fatal(err)
	}
	img, err := testStore(t, opts).Load(t.Context(), ref, 0, nil)
	if err != nil || calls != 2 || img.W != 2 || img.H != 3 {
		t.Fatalf("redownload result: %v, %d requests", err, calls)
	}
	if _, err := testStore(t, opts).Load(t.Context(), ref, 0, nil); err != nil || calls != 2 {
		t.Fatalf("disk cache result: %v, %d requests", err, calls)
	}
}

func TestRES03_NegativeCacheStopsRedecode(t *testing.T) {
	clk := clock.NewFake(time.Now())
	calls := 0
	store := testStore(t, StoreOptions{Clock: clk, HTTP: mockTransport(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return response([]byte("invalid")), nil
		}
		return response(pngBytes()), nil
	})})
	ref := music.ArtworkRef{URL: "https://cover.test/image"}
	for range 2 {
		if _, err := store.Load(t.Context(), ref, 0, nil); !errors.Is(err, errDecode) || calls != 1 {
			t.Fatalf("negative cache result: %v, %d calls", err, calls)
		}
	}
	clk.Advance(badTTL)
	if _, err := store.Load(t.Context(), ref, 0, nil); err != nil || calls != 2 {
		t.Fatalf("expired negative result: %v, %d calls", err, calls)
	}
}

func TestREQ05FS_FileRootsConfined(t *testing.T) {
	root, outside, cache := t.TempDir(), t.TempDir(), t.TempDir()
	good := filepath.Join(root, "cover.png")
	other := filepath.Join(outside, "cover.png")
	for _, path := range []string{good, other} {
		if err := os.WriteFile(path, pngBytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link.png")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, "fifo.png")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	store := testStore(t, StoreOptions{Dir: cache, DiskBytes: 1 << 20, FileRoots: []string{root}})
	load := func(path string) (*Image, error) {
		return store.Load(t.Context(), music.ArtworkRef{URL: (&url.URL{Scheme: "file", Path: path}).String(), Origin: music.ArtFile}, 0, nil)
	}
	if img, err := load(good); err != nil || img.W != 2 {
		t.Fatalf("local image: %v", err)
	}
	for _, path := range []string{other, link, fifo, root + "/../" + filepath.Base(outside) + "/cover.png"} {
		if _, err := load(path); !errors.Is(err, ErrSource) {
			t.Errorf("local source was accepted: %v", err)
		}
	}
	if files, err := os.ReadDir(cache); err != nil || len(files) != 0 {
		t.Fatalf("local image was written to disk: %v, %v", files, err)
	}
}

func TestFS03_SweepExactNamesOnly(t *testing.T) {
	dir := t.TempDir()
	valid := strings.Repeat("a", 64) + ".img"
	notes := "notes.txt"
	for _, name := range []string{valid, notes} {
		if err := os.WriteFile(filepath.Join(dir, name), pngBytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, strings.Repeat("b", 64)+".img")
	if err := os.Symlink(notes, link); err != nil {
		t.Fatal(err)
	}
	store := testStore(t, StoreOptions{Dir: dir, DiskBytes: 0})
	if err := store.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Fatalf("sweep result: %v, %v", files, err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatal(err)
	}
}
