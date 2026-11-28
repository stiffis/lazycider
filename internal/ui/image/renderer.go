package image

import (
	"time"

	"github.com/stiffis/lazycider/internal/artwork"
	"github.com/stiffis/lazycider/internal/term/probe"
)

type Mode uint8

const (
	ModeAuto Mode = iota
	ModeKitty
	ModeBlocks
	ModeOff
)

type Caps struct {
	Kitty    bool
	MaxCells int
	CellW    int
	CellH    int
}

type Slot uint16

type Frame struct {
	s string
	w int
}

func (f Frame) Width() int { return f.w }

func AppendFrame(dst []byte, f Frame) []byte { return append(dst, f.s...) }

type Placement struct {
	Lines         []Frame
	W, H          int
	Rev           uint64
	TransferUntil time.Time
}

type Renderer interface {
	Acquire() Slot
	Release(s Slot)
	Place(s Slot, img *artwork.Image, w, h int, now time.Time) Placement
	Settle(s Slot, now time.Time) bool
	Clear() string
	Issued(id uint32) bool
}

func Detect(getenv func(string) string, m Mode, p probe.Result) Caps { return detect(getenv, m, p) }

func NewRenderer(m Mode, c Caps) Renderer { return newRenderer(m, c) }

func Fit(panelW, panelH, imgW, imgH int, c Caps) (w, h int) {
	return fit(panelW, panelH, imgW, imgH, c)
}
