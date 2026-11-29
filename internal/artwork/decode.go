package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
)

const (
	maxThumbnailSide = 600
	maxStorePixels   = 2048 * 2048
)

var (
	errDecode = errors.New("artwork: invalid or oversized image")
	decodeOne = make(chan struct{}, 1)
)

func decodeThumbnail(ctx context.Context, r io.ReadSeeker, pixels int, side int) (*image.RGBA, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case decodeOne <- struct{}{}:
	}
	defer func() { <-decodeOne }()
	config, format, err := image.DecodeConfig(r)
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, errDecode
	}
	switch config.ColorModel {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model, color.Alpha16Model:
		pixels /= 2
	}
	if config.Width < 1 || config.Height < 1 || config.Width > pixels/config.Height {
		return nil, errDecode
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, actual, err := image.Decode(r)
	if err != nil || actual != format || img.Bounds().Size() != image.Pt(config.Width, config.Height) {
		return nil, errDecode
	}
	return scale(img, side), nil
}

func scale(img image.Image, side int) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > side {
		w, h = max(1, w*side/long), max(1, h*side/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
		return dst
	}
	for y := range h {
		for x := range w {
			dst.Set(x, y, img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	return dst
}

func newThumbnail(id uint64, src *image.RGBA, side int) (*Image, error) {
	if max(src.Bounds().Dx(), src.Bounds().Dy()) > side {
		src = scale(src, side)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, src); err != nil {
		return nil, err
	}
	raw := data.Bytes()
	display := &Display{Image: src, PNG: base64.StdEncoding.EncodeToString(raw)}
	return &Image{ID: id, W: src.Bounds().Dx(), H: src.Bounds().Dy(), Pix: src.Pix, png: raw, disp: display}, nil
}
