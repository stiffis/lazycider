package artwork

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"sync"
	"time"
)

// Display keeps immutable image data plus small, guarded render caches. It can
// safely be shared by TUI snapshots without rebuilding art on every keypress.
type Display struct {
	Image image.Image
	PNG   string

	mu              sync.Mutex
	blocks          map[string]string
	inlineTransfers map[string]inlineTransferState
	renders         map[string]string
}

type inlineTransferState struct {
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

// Blocks uses two sampled pixels per terminal cell. This keeps real cover art
// visible in terminals without Kitty graphics, without an external executable.
func (d *Display) Blocks(width, height int) string {
	if d == nil || width < 1 || height < 1 {
		return ""
	}
	key := fmt.Sprintf("%dx%d", width, height)
	d.mu.Lock()
	if cached, ok := d.blocks[key]; ok {
		d.mu.Unlock()
		return cached
	}
	d.mu.Unlock()

	b := d.Image.Bounds()
	var out strings.Builder
	for y := 0; y < height; y++ {
		if y > 0 {
			out.WriteByte('\n')
		}
		for x := 0; x < width; x++ {
			sample := func(py int) color.NRGBA {
				return color.NRGBAModel.Convert(d.Image.At(b.Min.X+(2*x+1)*b.Dx()/(2*width), b.Min.Y+(2*py+1)*b.Dy()/(4*height))).(color.NRGBA)
			}
			top, bottom := sample(2*y), sample(2*y+1)
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", top.R, top.G, top.B, bottom.R, bottom.G, bottom.B)
		}
		out.WriteString("\x1b[0m")
	}
	result := out.String()
	d.mu.Lock()
	if d.blocks == nil {
		d.blocks = make(map[string]string)
	}
	if cached, ok := d.blocks[key]; ok {
		result = cached
	} else {
		d.blocks[key] = result
	}
	d.mu.Unlock()
	return result
}

// InlineTransferNeeded keeps the payload in frames produced during a short
// grace period so Bubble Tea cannot coalesce away the only transfer. Returning
// to an earlier terminal size starts a new transfer because Kitty associates
// the retained image ID with the most recent virtual-placement dimensions.
func (d *Display) InlineTransferNeeded(slot, placement string, now time.Time) bool {
	if d == nil || slot == "" || placement == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inlineTransfers == nil {
		d.inlineTransfers = make(map[string]inlineTransferState)
	}
	state, ok := d.inlineTransfers[slot]
	if !ok || state.placement != placement {
		d.inlineTransfers[slot] = inlineTransferState{placement: placement, startedAt: now}
		return true
	}
	return now.Sub(state.startedAt) <= 250*time.Millisecond
}

// CachedRender memoizes terminal-size-specific composition around the image.
// The builder runs outside the lock because it may use another Display cache.
func (d *Display) CachedRender(key string, build func() string) string {
	if d == nil || key == "" || build == nil {
		return ""
	}
	d.mu.Lock()
	if cached, ok := d.renders[key]; ok {
		d.mu.Unlock()
		return cached
	}
	d.mu.Unlock()

	result := build()
	d.mu.Lock()
	if d.renders == nil {
		d.renders = make(map[string]string)
	}
	if cached, ok := d.renders[key]; ok {
		result = cached
	} else {
		d.renders[key] = result
	}
	d.mu.Unlock()
	return result
}
