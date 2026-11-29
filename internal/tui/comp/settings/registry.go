package settings

import (
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/i18n"
)

type rowKind uint8

const (
	rowField rowKind = iota
	rowToken
	rowProvider
	rowSectionItem
	rowFile
	rowWarning
	rowCaps
)

type Field struct {
	Path   config.Path
	Kind   rowKind
	Label  i18n.Key
	Help   i18n.Key
	Option string
	Item   string
}

type secID uint8

const (
	secAppearance secID = iota
	secLanguage
	secSource
	secConnection
	secLyrics
	secPolling
	secLayout
	secKeys
	secDiagnostics
	secCount
)

func sectionKey(s secID) i18n.Key {
	return [secCount]i18n.Key{
		i18n.SettingsSecAppearance, i18n.SettingsSecLanguage, i18n.SettingsSecSource, i18n.SettingsSecConnection,
		i18n.SettingsSecLyrics, i18n.SettingsSecPolling, i18n.SettingsSecLayout, i18n.SettingsSecKeys, i18n.SettingsSecDiagnostics,
	}[s]
}

func sectionName(s secID) string {
	return [secCount]string{"appearance", "language", "source", "connection", "lyrics", "polling", "layout", "keys", "diagnostics"}[s]
}

func f(p config.Path, label, help i18n.Key, option string) Field {
	return Field{Path: p, Kind: rowField, Label: label, Help: help, Option: option}
}

func Registry() [][]Field {
	toggle := i18n.SettingsHelpToggle
	return [][]Field{
		secAppearance: {
			f(config.PathThemeMode, i18n.SettingsLabelThemeMode, i18n.SettingsHelpThemeMode, "background"),
			f(config.PathThemeFamily, i18n.SettingsLabelThemeFamily, i18n.SettingsHelpThemeFamily, "colorscheme"),
			f(config.PathThemeBackground, i18n.SettingsLabelBackground, i18n.SettingsHelpBackground, "themebackground"),
			f(config.PathArtworkMode, i18n.SettingsLabelArtwork, i18n.SettingsHelpArtwork, "artwork"),
			f(config.PathArtworkCacheMaxMB, i18n.SettingsLabelCacheMB, i18n.SettingsHelpCacheMB, "artworkcache"),
		},
		secLanguage: {
			f(config.PathLanguage, i18n.SettingsLabelLanguage, i18n.SettingsHelpLanguage, "language"),
		},
		secSource: {
			f(config.PathBackendKind, i18n.SettingsLabelBackend, i18n.SettingsHelpBackend, "backend"),
		},
		secConnection: {
			f(config.PathCiderAPIBase, i18n.BackendOptAPIBase, i18n.BackendHelpAPIBase, "api"),
			{Path: config.PathCiderAPIBase, Kind: rowToken, Label: i18n.BackendOptToken, Help: i18n.BackendHelpToken, Option: "token"},
			f(config.PathCiderTokenHeader, i18n.BackendOptTokenHeader, i18n.BackendHelpGeneric, "tokenheader"),
			f(config.PathCiderStorefront, i18n.BackendOptStorefront, i18n.BackendHelpStorefront, "storefront"),
			f(config.PathCiderCAFile, i18n.BackendOptCAFile, i18n.BackendHelpCAFile, "cafile"),
		},
		secLyrics: nil,
		secPolling: {
			f(config.PathPollingProfile, i18n.SettingsLabelProfile, i18n.SettingsHelpProfile, "polling"),
			f(config.PathPollingUnfocused, i18n.SettingsLabelUnfocused, i18n.SettingsHelpUnfocused, "unfocused"),
		},
		secLayout: {
			f(config.PathLayoutSidebarWidth, i18n.SettingsLabelSidebarWidth, i18n.SettingsHelpWidth, "sidebarwidth"),
			f(config.PathLayoutRightWidth, i18n.SettingsLabelRightWidth, i18n.SettingsHelpWidth, "rightwidth"),
			f(config.PathLayoutSearchBox, i18n.SettingsLabelSearchBox, toggle, "searchbox"),
			f(config.PathLayoutCover, i18n.SettingsLabelCover, toggle, "cover"),
		},
		secKeys: {
			f(config.PathKeysTimeoutLen, i18n.SettingsLabelTimeout, i18n.SettingsHelpTimeout, "timeoutlen"),
			f(config.PathKeysWhichKey, i18n.SettingsLabelWhichKey, toggle, "whichkey"),
			f(config.PathKeysLegacyHints, i18n.SettingsLabelLegacyHints, toggle, "legacyhints"),
			f(config.PathKeysClipboard, i18n.SettingsLabelClipboard, i18n.SettingsHelpClipboard, "clipboard"),
			f(config.PathKeysIgnoreCase, i18n.SettingsLabelIgnoreCase, toggle, "ignorecase"),
			f(config.PathKeysSmartCase, i18n.SettingsLabelSmartCase, toggle, "smartcase"),
			f(config.PathKeysWrapScan, i18n.SettingsLabelWrapScan, toggle, "wrapscan"),
			f(config.PathKeysHLSearch, i18n.SettingsLabelHLSearch, toggle, "hlsearch"),
			f(config.PathKeysIncSearch, i18n.SettingsLabelIncSearch, toggle, "incsearch"),
		},
		secDiagnostics: {
			{Kind: rowFile, Label: i18n.SettingsLabelConfigFile, Help: i18n.SettingsHelpDiagnostics},
			{Kind: rowWarning, Label: i18n.SettingsLabelWarnings, Help: i18n.SettingsHelpDiagnostics},
			{Kind: rowCaps, Label: i18n.SettingsLabelCaps, Help: i18n.SettingsHelpDiagnostics},
		},
	}
}

func connectionFields(kind string) []Field {
	switch kind {
	case "mpd":
		return []Field{
			f(config.PathMPDAddress, i18n.BackendOptAddress, i18n.BackendHelpGeneric, "mpdaddress"),
			f(config.PathMPDMusicDir, i18n.BackendOptMusicDir, i18n.BackendHelpGeneric, "musicdir"),
		}
	case "mpris":
		return []Field{f(config.PathMPRISPlayer, i18n.BackendOptPlayer, i18n.BackendHelpGeneric, "player")}
	}
	return Registry()[secConnection]
}

func backendName(kind string) i18n.Key {
	switch kind {
	case "mpd":
		return i18n.BackendMPD
	case "mpris":
		return i18n.BackendMPRIS
	}
	return i18n.BackendCider
}

func providerLabel(id string) string {
	switch id {
	case "lrclib":
		return "LRCLIB"
	case "lyricsovh":
		return "lyrics.ovh"
	}
	return ""
}

func providerHost(id string) string {
	switch id {
	case "lrclib":
		return "lrclib.net"
	case "lyricsovh":
		return "api.lyrics.ovh"
	}
	return ""
}
