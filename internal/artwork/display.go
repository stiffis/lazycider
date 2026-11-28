package artwork

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	renderCacheSize   = 2
	transferSlotLimit = 4
	transferWindow    = 250 * time.Millisecond
)

type lru2 struct {
	keys [renderCacheSize]string
	vals [renderCacheSize]string
	n    int
}

func (c *lru2) get(k string) (string, bool) {
	for i := 0; i < c.n; i++ {
		if c.keys[i] != k {
			continue
		}
		v := c.vals[i]
		copy(c.keys[1:i+1], c.keys[:i])
		copy(c.vals[1:i+1], c.vals[:i])
		c.keys[0], c.vals[0] = k, v
		return v, true
	}
	return "", false
}

func (c *lru2) put(k, v string) {
	if _, ok := c.get(k); ok {
		c.vals[0] = v
		return
	}
	if c.n < renderCacheSize {
		c.n++
	}
	copy(c.keys[1:c.n], c.keys[:c.n-1])
	copy(c.vals[1:c.n], c.vals[:c.n-1])
	c.keys[0], c.vals[0] = k, v
}

func (c *lru2) len() int { return c.n }

type Display struct {
	Image image.Image
	PNG   string

	mu        sync.Mutex
	blocks    lru2
	renders   lru2
	transfers []inlineTransferState
}

type inlineTransferState struct {
	slot      string
	placement string
	startedAt time.Time
}

func LoadDisplay(path string) (*Display, error) {
	if _, _, err := imageDimensions(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if max(w, h) > 480 {
		if w >= h {
			h = max(1, h*480/w)
			w = 480
		} else {
			w = max(1, w*480/h)
			h = 480
		}
	}
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			small.Set(x, y, img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, small); err != nil {
		return nil, err
	}
	return &Display{Image: small, PNG: base64.StdEncoding.EncodeToString(pngData.Bytes())}, nil
}

func sizeKey(w, h int) string { return strconv.Itoa(w) + "x" + strconv.Itoa(h) }

func appendRGB(dst []byte, c color.NRGBA) []byte {
	dst = strconv.AppendUint(dst, uint64(c.R), 10)
	dst = append(dst, ';')
	dst = strconv.AppendUint(dst, uint64(c.G), 10)
	dst = append(dst, ';')
	return strconv.AppendUint(dst, uint64(c.B), 10)
}

func (d *Display) Blocks(width, height int) string {
	if d == nil || d.Image == nil || width < 1 || height < 1 {
		return ""
	}
	key := sizeKey(width, height)
	d.mu.Lock()
	if cached, ok := d.blocks.get(key); ok {
		d.mu.Unlock()
		return cached
	}
	d.mu.Unlock()

	b := d.Image.Bounds()
	out := make([]byte, 0, height*(width*40+8))
	for y := 0; y < height; y++ {
		if y > 0 {
			out = append(out, '\n')
		}
		for x := 0; x < width; x++ {
			sample := func(py int) color.NRGBA {
				return color.NRGBAModel.Convert(d.Image.At(b.Min.X+(2*x+1)*b.Dx()/(2*width), b.Min.Y+(2*py+1)*b.Dy()/(4*height))).(color.NRGBA)
			}
			top, bottom := sample(2*y), sample(2*y+1)
			out = append(out, "\x1b[38;2;"...)
			out = appendRGB(out, top)
			out = append(out, "m\x1b[48;2;"...)
			out = appendRGB(out, bottom)
			out = append(out, "m▀"...)
		}
		out = append(out, "\x1b[0m"...)
	}
	result := string(out)
	d.mu.Lock()
	d.blocks.put(key, result)
	d.mu.Unlock()
	return result
}

func (d *Display) InlineTransferNeeded(slot, placement string, now time.Time) bool {
	if d == nil || slot == "" || placement == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.transfers {
		st := &d.transfers[i]
		if st.slot != slot {
			continue
		}
		if st.placement != placement {
			st.placement, st.startedAt = placement, now
			return true
		}
		return now.Sub(st.startedAt) <= transferWindow
	}
	if len(d.transfers) >= transferSlotLimit {
		copy(d.transfers, d.transfers[1:])
		d.transfers = d.transfers[:len(d.transfers)-1]
	}
	d.transfers = append(d.transfers, inlineTransferState{slot: slot, placement: placement, startedAt: now})
	return true
}

func carriesPayload(s string) bool { return strings.Contains(s, "\x1b_") }

func (d *Display) CachedRender(key string, build func() string) string {
	if d == nil || key == "" || build == nil {
		return ""
	}
	d.mu.Lock()
	if cached, ok := d.renders.get(key); ok {
		d.mu.Unlock()
		return cached
	}
	d.mu.Unlock()

	result := build()
	if carriesPayload(result) {
		return result
	}
	d.mu.Lock()
	d.renders.put(key, result)
	d.mu.Unlock()
	return result
}

func (d *Display) cacheSizes() (blocks, renders, transfers int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.blocks.len(), d.renders.len(), len(d.transfers)
}
