package config

import "strings"

type Kind uint8

const (
	KindVersion Kind = iota
	KindEnum
	KindBool
	KindInt
	KindWidth
	KindString
	KindList
	KindMap
)

type Spec struct {
	Path    Path
	Kind    Kind
	Values  []string
	Min     int
	Max     int
	Step    int
	Env     string
	Area    Area
	IDs     []string
	ItemKey string
}

const (
	maxListItems = 8
	maxOverrides = 32
	maxString    = 256
	maxPath      = 4096
	maxUnknown   = 10
	maxKeyName   = 64
)

func LyricsIDs() []string { return []string{"backend", "lrclib", "lyricsovh"} }

func SectionIDs() []string {
	return []string{"appleMusic", "library", "pins", "appleMusicPlaylists", "playlists"}
}

func BackendKinds() []string { return []string{"cider", "mpd", "mpris"} }

func RoleNames() []string {
	return []string{
		"text", "textStrong", "textMuted", "textDisabled", "surface", "surfaceRaised", "surfaceSunken",
		"divider", "focusMark", "sectionHeader", "selection", "selectionInactive", "playing", "accent",
		"onAccent", "badge", "transportIcon", "transportActive", "progressFill", "progressTrack",
		"volumeFill", "volumeTrack", "lyricActive", "lyricInactive", "lyricEmpty", "error", "warning",
		"success", "info", "pendingKeys", "fieldLabel", "fieldValue", "fieldValueFocused",
		"fieldSourceBadge", "tabActive", "tabInactive", "keyHint",
	}
}

func Specs() []Spec {
	return []Spec{
		PathVersion:                  {Kind: KindVersion},
		PathThemeMode:                {Kind: KindEnum, Values: []string{"system", "dark", "light"}, Env: "LAZYCIDER_THEME", Area: AreaTheme},
		PathThemeFamily:              {Kind: KindEnum, Values: []string{"terminal", "gruvbox", "everforest", "cider"}, Env: "LAZYCIDER_THEME_FAMILY", Area: AreaTheme},
		PathThemeBackground:          {Kind: KindEnum, Values: []string{"terminal", "palette"}, Area: AreaTheme},
		PathThemeOverrides:           {Kind: KindMap, IDs: RoleNames(), Area: AreaTheme},
		PathLanguage:                 {Kind: KindEnum, Values: []string{"auto", "en", "es"}, Env: "LAZYCIDER_LANG", Area: AreaLocale},
		PathArtworkMode:              {Kind: KindEnum, Values: []string{"auto", "kitty", "blocks", "off"}, Env: "LAZYCIDER_ARTWORK", Area: AreaArtwork},
		PathArtworkCacheMaxMB:        {Kind: KindInt, Min: 0, Max: 4096, Step: 16, Area: AreaArtwork},
		PathBackendKind:              {Kind: KindEnum, Values: BackendKinds(), Env: "LAZYCIDER_BACKEND", Area: AreaBackend},
		PathCiderAPIBase:             {Kind: KindString, Env: "CIDER_API_BASE", Area: AreaBackend},
		PathCiderTokenHeader:         {Kind: KindEnum, Values: []string{"apptoken", "apitoken"}, Env: "CIDER_API_TOKEN_HEADER", Area: AreaBackend},
		PathCiderStorefront:          {Kind: KindString, Env: "CIDER_STOREFRONT", Area: AreaStorefront},
		PathCiderAllowInsecureRemote: {Kind: KindBool, Area: AreaBackend},
		PathCiderCAFile:              {Kind: KindString, Area: AreaBackend},
		PathCiderCheckListener:       {Kind: KindBool, Area: AreaBackend},
		PathMPDAddress:               {Kind: KindString, Area: AreaBackend},
		PathMPDMusicDir:              {Kind: KindString, Area: AreaBackend},
		PathMPRISPlayer:              {Kind: KindString, Area: AreaBackend},
		PathLyricsProviders:          {Kind: KindList, IDs: LyricsIDs(), ItemKey: "enabled", Area: AreaLyrics},
		PathPollingProfile:           {Kind: KindEnum, Values: []string{"normal", "saver"}, Env: "LAZYCIDER_POLLING", Area: AreaPolling},
		PathPollingUnfocused:         {Kind: KindEnum, Values: []string{"saver", "same"}, Area: AreaPolling},
		PathLayoutSidebarWidth:       {Kind: KindWidth, Min: 18, Max: 48, Step: 1, Area: AreaLayout},
		PathLayoutRightWidth:         {Kind: KindWidth, Min: 24, Max: 64, Step: 1, Area: AreaLayout},
		PathLayoutSearchBox:          {Kind: KindBool, Area: AreaLayout},
		PathLayoutCover:              {Kind: KindBool, Area: AreaLayout},
		PathLayoutSections:           {Kind: KindList, IDs: SectionIDs(), ItemKey: "visible", Area: AreaLayout},
		PathKeysTimeoutLen:           {Kind: KindInt, Min: 200, Max: 5000, Step: 100, Area: AreaKeys},
		PathKeysWhichKey:             {Kind: KindBool, Area: AreaKeys},
		PathKeysLegacyHints:          {Kind: KindBool, Area: AreaKeys},
		PathKeysClipboard:            {Kind: KindEnum, Values: []string{"osc52", "off"}, Area: AreaKeys},
		PathKeysIgnoreCase:           {Kind: KindBool, Area: AreaKeys},
		PathKeysSmartCase:            {Kind: KindBool, Area: AreaKeys},
		PathKeysWrapScan:             {Kind: KindBool, Area: AreaKeys},
		PathKeysHLSearch:             {Kind: KindBool, Area: AreaKeys},
		PathKeysIncSearch:            {Kind: KindBool, Area: AreaKeys},
	}
}

func SpecOf(p Path) Spec {
	if p >= PathCount {
		return Spec{}
	}
	s := Specs()[p]
	s.Path = p
	return s
}

func EnvNames() []string {
	out := []string{"CIDER_API_TOKEN", "CIDER_API_TOKEN_FILE", "NO_COLOR", "LAZYCIDER_TERM_PROBE"}
	for _, s := range Specs() {
		if s.Env != "" {
			out = append(out, s.Env)
		}
	}
	return out
}

func indexOf(vals []string, v string) int {
	for i, x := range vals {
		if x == v {
			return i
		}
	}
	return -1
}

func (s Spec) id(raw string) (string, bool) {
	for _, id := range s.IDs {
		if strings.EqualFold(id, raw) {
			return id, true
		}
	}
	return "", false
}
