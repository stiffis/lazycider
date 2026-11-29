package probe

type RGB struct{ R, G, B uint8 }

type SchemeChanged struct{ Dark bool }

type Source uint8

const (
	SourceNone Source = iota
	SourceOSC11
	SourceColorFGBG
	SourceDefault
)

type Result struct {
	Ran          bool
	HasBG        bool
	HasFG        bool
	BG, FG       RGB
	Palette      [16]RGB
	PaletteMask  uint16
	SchemeNotify bool
	Dark         bool
	Source       Source
	CellW, CellH int
}

func (r RGB) luminance() float64 {
	return 0.2126*float64(r.R) + 0.7152*float64(r.G) + 0.0722*float64(r.B)
}

func (r Result) Has(slot int) bool { return slot >= 0 && slot < 16 && r.PaletteMask&(1<<slot) != 0 }
