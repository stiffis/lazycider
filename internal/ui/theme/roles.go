package theme

type Role uint8

const (
	Text Role = iota
	TextStrong
	TextMuted
	TextDisabled
	Surface
	SurfaceRaised
	SurfaceSunken
	Divider
	FocusMark
	SectionHeader
	Selection
	SelectionInactive
	Playing
	Accent
	OnAccent
	Badge
	TransportIcon
	TransportActive
	ProgressFill
	ProgressTrack
	VolumeFill
	VolumeTrack
	LyricActive
	LyricInactive
	LyricEmpty
	Error
	Warning
	Success
	Info
	PendingKeys
	FieldLabel
	FieldValue
	FieldValueFocused
	FieldSourceBadge
	TabActive
	TabInactive
	KeyHint
	RoleCount
)

type ColorKind uint8

const (
	ColorDefault ColorKind = iota
	ColorSlot
	ColorIndex256
	ColorRGB
)

type Color struct {
	Kind    ColorKind
	N       uint8
	R, G, B uint8
}

type Attrs uint8

const (
	Bold Attrs = 1 << iota
	Faint
	Italic
	Underline
	Reverse
)

type Style struct {
	FG, BG Color
	Attr   Attrs
}

func Slot(n uint8) Color { return Color{Kind: ColorSlot, N: n} }
