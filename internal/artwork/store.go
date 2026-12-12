package artwork

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"hash/fnv"
	"image"
	"image/draw"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/httpx"
	"github.com/stiffis/lazycider/internal/music"
	"github.com/stiffis/lazycider/internal/safefile"
)

var ErrSource = errors.New("artwork: unsupported source")

type Image struct {
	ID  uint64
	W   int
	H   int
	Pix []byte

	once sync.Once
	png  []byte
	disp *Display
}

func (i *Image) PNG() []byte {
	if i == nil {
		return nil
	}
	i.once.Do(func() {
		if i.png == nil && i.disp != nil {
			if raw, err := base64.StdEncoding.DecodeString(i.disp.PNG); err == nil {
				i.png = raw
			}
		}
	})
	return i.png
}

func (i *Image) Display() *Display {
	if i == nil {
		return nil
	}
	return i.disp
}

func FromDisplay(id uint64, d *Display) *Image {
	if d == nil || d.Image == nil {
		return nil
	}
	bnd := d.Image.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, bnd.Dx(), bnd.Dy()))
	draw.Draw(rgba, rgba.Bounds(), d.Image, bnd.Min, draw.Src)
	return &Image{ID: id, W: bnd.Dx(), H: bnd.Dy(), Pix: rgba.Pix, disp: d}
}

const maxArtworkBytes = 20 << 20

type StoreOptions struct {
	Dir       string
	HTTP      http.RoundTripper
	MaxBytes  int64
	MaxPixels int
	MemBytes  int64
	DiskBytes int64
	FileRoots []string
	Clock     clock.Clock
}

type Store struct {
	opts   StoreOptions
	public *http.Client
	cider  *http.Client
	local  *http.Client
	budget *hostBudget

	mu      sync.Mutex
	used    int64
	order   list.List
	images  map[imageKey]*list.Element
	flights map[imageKey]*loadFlight
	bad     map[[sha256.Size]byte]time.Time
	diskMu  sync.Mutex
	origin  string
}

type imageKey struct {
	source       string
	backend      string
	origin       music.ArtOrigin
	file         safefile.FileID
	side         int
	backendBytes bool
	endpoint     string
}

type imageEntry struct {
	key  imageKey
	img  *Image
	size int64
}

type loadFlight struct {
	done chan struct{}
	img  *Image
	err  error
}

const (
	maxStoreMem = 16 << 20
	maxEntries  = 256
)

func NewStore(o StoreOptions) (*Store, error) {
	if o.Clock == nil {
		o.Clock = clock.Real{}
	}
	if o.MaxBytes <= 0 || o.MaxBytes > maxArtworkBytes {
		o.MaxBytes = maxArtworkBytes
	}
	if o.MaxPixels <= 0 || o.MaxPixels > maxStorePixels {
		o.MaxPixels = maxStorePixels
	}
	if o.MemBytes <= 0 || o.MemBytes > maxStoreMem {
		o.MemBytes = maxStoreMem
	}
	o.FileRoots = append([]string(nil), o.FileRoots...)
	budget := newHostBudget(o.Clock)
	public, err := artClient(o.HTTP, "", budget)
	if err != nil {
		return nil, err
	}
	cider, err := artClient(o.HTTP, "cider", budget)
	if err != nil {
		return nil, err
	}
	local, err := loopbackClient(o.HTTP)
	if err != nil {
		return nil, err
	}
	return &Store{
		opts: o, public: public, cider: cider, local: local, budget: budget,
		images: make(map[imageKey]*list.Element), flights: make(map[imageKey]*loadFlight), bad: make(map[[sha256.Size]byte]time.Time),
	}, nil
}

func (s *Store) SetBackendOrigin(info backend.Info) {
	var scope string
	if info.Kind == "cider" {
		if u, err := httpx.ParseBase(info.Endpoint); err == nil && httpx.IsLoopbackHost(u.Hostname()) {
			scope = originOf(u)
		}
	}
	s.mu.Lock()
	s.origin = scope
	s.mu.Unlock()
}

func imageID(ref music.ArtworkRef, px int) uint64 {
	h := fnv.New64a()
	h.Write([]byte(ref.Backend))
	h.Write([]byte{0})
	if ref.Key != "" {
		h.Write([]byte(ref.Key))
	} else {
		h.Write([]byte(ref.URL))
	}
	h.Write([]byte{0, byte(px), byte(px >> 8)})
	return h.Sum64()
}

func (s *Store) Load(ctx context.Context, ref music.ArtworkRef, px int, src backend.ArtworkSource) (*Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	side := px
	if side <= 0 || side > maxThumbnailSide {
		side = maxThumbnailSide
	}
	key := imageKey{side: side}
	if ref.Origin == music.ArtFile {
		f, identity, err := s.openLocal(ref.URL)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		key.file = identity
		return s.load(ctx, key, func() (*Image, error) {
			data, err := httpx.ReadCapped(f, s.opts.MaxBytes)
			if err != nil {
				return nil, err
			}
			img, err := decodeThumbnail(ctx, bytes.NewReader(data), s.opts.MaxPixels, side)
			if err != nil {
				return nil, err
			}
			return newThumbnail(imageID(ref, side), img, side)
		})
	}
	if ref.Origin != music.ArtBackend && ref.Origin != music.ArtUntrusted {
		return nil, ErrSource
	}
	key.backend = ref.Backend
	key.origin = ref.Origin
	key.backendBytes = src != nil && ref.Origin == music.ArtBackend && ref.Key != ""
	key.source = ref.URL
	if ref.Origin == music.ArtBackend && ref.Backend == "cider" {
		s.mu.Lock()
		key.endpoint = s.origin
		s.mu.Unlock()
	}
	if key.backendBytes {
		key.source = ref.Key
	}
	return s.load(ctx, key, func() (*Image, error) {
		stable := key.source
		if !key.backendBytes {
			u, err := url.Parse(ref.URL)
			if err != nil || !allowedSource(u, ref, key.endpoint) {
				return nil, ErrSource
			}
			u.Host = strings.ToLower(u.Host)
			u.Fragment = ""
			stable = u.String()
		}
		if key.backendBytes {
			stable = "bytes\x00" + stable
		}
		diskKey := sha256.Sum256([]byte(ref.Backend + "\x00" + string(rune(ref.Origin)) + "\x00" + stable))
		return s.loadRemote(ctx, diskKey, side, ref, src, key.endpoint)
	})
}

func (s *Store) load(ctx context.Context, key imageKey, fn func() (*Image, error)) (*Image, error) {
	s.mu.Lock()
	if elem := s.images[key]; elem != nil {
		s.order.MoveToFront(elem)
		img := elem.Value.(*imageEntry).img
		s.mu.Unlock()
		return img, nil
	}
	if flight := s.flights[key]; flight != nil {
		s.mu.Unlock()
		select {
		case <-flight.done:
			return flight.img, flight.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	flight := &loadFlight{done: make(chan struct{})}
	s.flights[key] = flight
	s.mu.Unlock()

	img, err := fn()

	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.keep(key, img)
	}
	flight.img, flight.err = img, err
	delete(s.flights, key)
	close(flight.done)
	return img, err
}

func (s *Store) keep(key imageKey, img *Image) {
	size := int64(len(img.Pix) + len(img.png) + len(img.disp.PNG))
	if size > s.opts.MemBytes {
		return
	}
	s.images[key] = s.order.PushFront(&imageEntry{key: key, img: img, size: size})
	s.used += size
	for s.used > s.opts.MemBytes || s.order.Len() > maxEntries {
		last := s.order.Back()
		entry := last.Value.(*imageEntry)
		s.used -= entry.size
		delete(s.images, entry.key)
		s.order.Remove(last)
	}
}

func (s *Store) Sweep(ctx context.Context) error { return s.sweep(ctx) }
