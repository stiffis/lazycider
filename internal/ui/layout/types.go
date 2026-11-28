package layout

type Size struct{ W, H int }

type Region uint8

const (
	RegTransport Region = iota
	RegSidebar
	RegNavbar
	RegPage
	RegPageDetail
	RegCover
	RegRight
	RegBottombar
	RegStatusline
	RegOverlay
	RegionCount
)

type Rect struct{ X, Y, W, H int }

type SideMode uint8

const (
	SideHidden SideMode = iota
	SideShown
	SideDrawer
)

type RightMode uint8

const (
	RightClosed RightMode = iota
	RightShown
	RightStacked
)

type HeroSize uint8

const (
	HeroNone HeroSize = iota
	HeroCompact
	HeroFull
)

const (
	CoverOff uint8 = iota
	CoverOn
)

const (
	OverlayNone uint8 = iota
	OverlayHelp
	OverlayInfo
	OverlayConfirm
)

const (
	MinW = 60
	MinH = 12
)

type Options struct {
	SidebarPct, RightPct   int
	SidebarCols, RightCols int
	ShowSidebar            bool
	RightOpen              bool
	SettingsRoute          bool
	HasSong                bool
	Artwork                bool
	CoverMode              uint8
	CoverAspect            float64
	SearchSplit            bool
	Overlay                uint8
	Focus                  Region
	Rev                    uint64
}

type Seg struct {
	Region Region
	Line   int
	Glyph  uint8
	Div    bool
}

type Row struct {
	Segs []Seg
	Last bool
}

type Layout struct {
	Size
	Rects        [RegionCount]Rect
	Side         SideMode
	Right        RightMode
	Hero         HeroSize
	CoverRows    int
	CoverCols    int
	Rules        bool
	TransportRow bool
	MergedStatus bool
	ListRows     int
	ShelfRows    int
	Rows         []Row
	Rev          uint64
}

func (l *Layout) TooSmall() bool { return l.W < MinW || l.H < MinH }

func (l *Layout) Visible(r Region) bool { return l.Rects[r].W > 0 && l.Rects[r].H > 0 }
