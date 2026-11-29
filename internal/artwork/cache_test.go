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

	"github.com/stiffis/lazycider/internal/music"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func pngBytes() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 3)))
	return b.Bytes()
}
func response(b []byte) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(b))}
}

func TestConcurrentArtworkDownloadsDoNotShareTemporaryFiles(t *testing.T) {
	var calls atomic.Int32
	dir := t.TempDir()
	store := testStore(t, StoreOptions{Dir: dir, DiskBytes: 1 << 20, HTTP: mockTransport(func(*http.Request) (*http.Response, error) { calls.Add(1); return response(pngBytes()), nil })})
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			img, err := store.Load(t.Context(), music.ArtworkRef{Origin: music.ArtUntrusted, URL: "https://art.test/shared"}, 0, nil)
			if err != nil || img.W != 2 || img.H != 3 {
				t.Errorf("concurrent cache: %v", err)
			}
		}()
	}
	wg.Wait()
	files, err := os.ReadDir(dir)
	if err != nil || calls.Load() != 1 || len(files) != 1 || !entryName.MatchString(files[0].Name()) {
		t.Fatalf("concurrent publish: %v %v, %d requests", files, err, calls.Load())
	}
	st, err := os.Stat(filepath.Join(dir, files[0].Name()))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("cache file must be private", err)
	}

}

func FuzzDecodeThumbnail(f *testing.F) {
	f.Add(pngBytes())
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64<<10 {
			t.Skip()
		}
		img, err := decodeThumbnail(t.Context(), bytes.NewReader(data), 256*256, 32)
		if err == nil {
			size := img.Bounds().Size()
			if min(size.X, size.Y) < 1 || max(size.X, size.Y) > 32 {
				t.Fatalf("thumbnail dimensions %v", size)
			}
		}
	})
}

func TestArtworkSizeAndSchemeLimits(t *testing.T) {
	store := testStore(t, StoreOptions{MaxBytes: 1024, HTTP: mockTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 1025)))}, nil
	})})
	for _, url := range []string{"file:///etc/passwd", "https://art.test/large"} {
		if _, err := store.Load(t.Context(), music.ArtworkRef{Origin: music.ArtUntrusted, URL: url}, 0, nil); err == nil {
			t.Fatalf("accepted %s", url)
		}
	}
}
