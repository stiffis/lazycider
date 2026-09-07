package artwork

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func setupCache(t *testing.T, f mockTransport) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	old := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = old })
}
func pngBytes() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 3)))
	return b.Bytes()
}
func response(b []byte) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(b))}
}

func TestCacheRetriesInvalidDownloadsAndPublishesPrivately(t *testing.T) {
	calls := 0
	setupCache(t, func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return response([]byte("not an image")), nil
		}
		return response(pngBytes()), nil
	})
	if _, _, _, err := Cache("https://art.test/cover"); err == nil {
		t.Fatal("invalid image accepted")
	}
	path, w, h, err := Cache("https://art.test/cover")
	if err != nil || w != 2 || h != 3 {
		t.Fatalf("retry: %s %dx%d %v", path, w, h, err)
	}
	Cache("https://art.test/cover")
	if calls != 2 {
		t.Fatalf("cache miss: %d requests", calls)
	}
	st, _ := os.Stat(path)
	dir, _ := os.Stat(filepath.Dir(path))
	if st.Mode().Perm() != 0600 || dir.Mode().Perm() != 0700 {
		t.Fatal("cache permissions are not private")
	}
	os.WriteFile(path, []byte("corrupt"), 0600)
	if _, _, _, err := Cache("https://art.test/cover"); err != nil || calls != 3 {
		t.Fatal("corrupt cached image was not repaired")
	}
}

func TestConcurrentArtworkDownloadsDoNotShareTemporaryFiles(t *testing.T) {
	var calls atomic.Int32
	setupCache(t, func(*http.Request) (*http.Response, error) { calls.Add(1); return response(pngBytes()), nil })
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, w, h, err := Cache("https://art.test/shared")
			if err != nil || w != 2 || h != 3 {
				t.Errorf("concurrent cache: %v", err)
			}
		}()
	}
	wg.Wait()
	files, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "lazycider", "artwork", ".download-*"))
	if len(files) != 0 {
		t.Fatal("temporary files left behind")
	}
}

func TestArtworkSizeAndSchemeLimits(t *testing.T) {
	setupCache(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", maxArtworkBytes+1)))}, nil
	})
	for _, url := range []string{"file:///etc/passwd", "https://art.test/large"} {
		if _, _, _, err := Cache(url); err == nil {
			t.Fatalf("accepted %s", url)
		}
	}
}
