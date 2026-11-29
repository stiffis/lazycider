package config

import "github.com/stiffis/lazycider/internal/i18n"

const Version = 1

type Mode uint8

const (
	ModeSystem Mode = iota
	ModeDark
	ModeLight
)

type Family uint8

const (
	FamilyTerminal Family = iota
	FamilyGruvbox
	FamilyEverforest
	FamilyCider
)

type Background uint8

const (
	BackgroundTerminal Background = iota
	BackgroundPalette
)

type ArtworkMode uint8

const (
	ArtworkAuto ArtworkMode = iota
	ArtworkKitty
	ArtworkBlocks
	ArtworkOff
)

type Profile uint8

const (
	ProfileNormal Profile = iota
	ProfileSaver
)

type Unfocused uint8

const (
	UnfocusedSaver Unfocused = iota
	UnfocusedSame
)

type Clipboard uint8

const (
	ClipboardOSC52 Clipboard = iota
	ClipboardOff
)

type Width struct {
	Auto bool
	Cols int
}

type Toggle struct {
	ID string
	On bool
}

type Override struct {
	Role  string
	Color string
}

type ThemeSettings struct {
	Mode       Mode
	Family     Family
	Background Background
	Overrides  []Override
}

type ArtworkSettings struct {
	Mode       ArtworkMode
	CacheMaxMB int
}

type CiderSettings struct {
	APIBase             string
	TokenHeader         string
	Storefront          string
	AllowInsecureRemote bool
	CAFile              string
	CheckListener       bool
}

type MPDSettings struct {
	Address  string
	MusicDir string
}

type MPRISSettings struct {
	Player string
}

type BackendSettings struct {
	Kind  string
	Cider CiderSettings
	MPD   MPDSettings
	MPRIS MPRISSettings
}

type PollingSettings struct {
	Profile   Profile
	Unfocused Unfocused
}

type LayoutSettings struct {
	SidebarWidth Width
	RightWidth   Width
	SearchBox    bool
	Cover        bool
	Sections     []Toggle
}

type KeySettings struct {
	TimeoutLen  int
	WhichKey    bool
	LegacyHints bool
	Clipboard   Clipboard
	IgnoreCase  bool
	SmartCase   bool
	WrapScan    bool
	HLSearch    bool
	IncSearch   bool
}

type Settings struct {
	Theme    ThemeSettings
	Language string
	Artwork  ArtworkSettings
	Backend  BackendSettings
	Lyrics   []Toggle
	Polling  PollingSettings
	Layout   LayoutSettings
	Keys     KeySettings
}

type Source uint8

const (
	SourceDefault Source = iota
	SourceFile
	SourceEnv
)

type FileState uint8

const (
	FileAbsent FileState = iota
	FileLoaded
	FileManaged
	FileNewer
	FileRejected
	FileUnsafe
)

type FileStatus struct {
	State  FileState
	Path   string
	Reason string
}

func (f FileStatus) Writable() bool { return f.State == FileAbsent || f.State == FileLoaded }

type Warning struct {
	Path   string
	Key    i18n.Key
	Detail string
}

type Effective struct {
	Settings
	Origin   map[Path]Source
	EnvName  map[Path]string
	Warnings []Warning
	File     FileStatus
	NoColor  bool
}

func (e *Effective) SourceOf(p Path) Source {
	if e == nil || e.Origin == nil {
		return SourceDefault
	}
	return e.Origin[p]
}

type Area uint16

const (
	AreaTheme Area = 1 << iota
	AreaLocale
	AreaArtwork
	AreaBackend
	AreaLyrics
	AreaPolling
	AreaLayout
	AreaKeys
	AreaStorefront
)

type AreaSet uint16

func (s AreaSet) Has(a Area) bool { return uint16(s)&uint16(a) != 0 }

func (s AreaSet) With(a Area) AreaSet { return AreaSet(uint16(s) | uint16(a)) }

type Patch struct {
	Path  Path
	Value string
	Reset bool
}
