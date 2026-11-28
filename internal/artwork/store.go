package artwork

import (
	"context"
	"encoding/base64"
	"errors"
	"hash/fnv"
	"image"
	"image/draw"
	"net/http"
	"sync"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/clock"
	"github.com/stiffis/lazycider/internal/music"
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
		if i.disp != nil {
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
	opts StoreOptions
}

func NewStore(o StoreOptions) (*Store, error) { return &Store{opts: o}, nil }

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
	if ref.URL == "" || ref.Origin != music.ArtBackend {
		return nil, ErrSource
	}
	path, _, _, err := Cache(ref.URL)
	if err != nil {
		return nil, err
	}
	d, err := LoadDisplay(path)
	if err != nil {
		return nil, err
	}
	return FromDisplay(imageID(ref, px), d), nil
}

func (s *Store) Sweep(ctx context.Context) error { return ctx.Err() }
