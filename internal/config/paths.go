package config

import (
	"os"
	"path/filepath"
)

type Path uint16

const (
	PathVersion Path = iota
	PathThemeMode
	PathThemeFamily
	PathThemeBackground
	PathThemeOverrides
	PathLanguage
	PathArtworkMode
	PathArtworkCacheMaxMB
	PathBackendKind
	PathCiderAPIBase
	PathCiderTokenHeader
	PathCiderStorefront
	PathCiderAllowInsecureRemote
	PathCiderCAFile
	PathCiderCheckListener
	PathMPDAddress
	PathMPDMusicDir
	PathMPRISPlayer
	PathLyricsProviders
	PathPollingProfile
	PathPollingUnfocused
	PathLayoutSidebarWidth
	PathLayoutRightWidth
	PathLayoutSearchBox
	PathLayoutCover
	PathLayoutSections
	PathKeysTimeoutLen
	PathKeysWhichKey
	PathKeysLegacyHints
	PathKeysClipboard
	PathKeysIgnoreCase
	PathKeysSmartCase
	PathKeysWrapScan
	PathKeysHLSearch
	PathKeysIncSearch
	PathCount
)

func (p Path) String() string {
	switch p {
	case PathVersion:
		return "version"
	case PathThemeMode:
		return "theme.mode"
	case PathThemeFamily:
		return "theme.family"
	case PathThemeBackground:
		return "theme.background"
	case PathThemeOverrides:
		return "theme.overrides"
	case PathLanguage:
		return "language"
	case PathArtworkMode:
		return "artwork.mode"
	case PathArtworkCacheMaxMB:
		return "artwork.cacheMaxMB"
	case PathBackendKind:
		return "backend.kind"
	case PathCiderAPIBase:
		return "backend.cider.apiBase"
	case PathCiderTokenHeader:
		return "backend.cider.tokenHeader"
	case PathCiderStorefront:
		return "backend.cider.storefront"
	case PathCiderAllowInsecureRemote:
		return "backend.cider.allowInsecureRemote"
	case PathCiderCAFile:
		return "backend.cider.caFile"
	case PathCiderCheckListener:
		return "backend.cider.checkListener"
	case PathMPDAddress:
		return "backend.mpd.address"
	case PathMPDMusicDir:
		return "backend.mpd.musicDir"
	case PathMPRISPlayer:
		return "backend.mpris.player"
	case PathLyricsProviders:
		return "lyrics.providers"
	case PathPollingProfile:
		return "polling.profile"
	case PathPollingUnfocused:
		return "polling.unfocused"
	case PathLayoutSidebarWidth:
		return "layout.sidebarWidth"
	case PathLayoutRightWidth:
		return "layout.rightWidth"
	case PathLayoutSearchBox:
		return "layout.searchBox"
	case PathLayoutCover:
		return "layout.cover"
	case PathLayoutSections:
		return "layout.sections"
	case PathKeysTimeoutLen:
		return "keys.timeoutlen"
	case PathKeysWhichKey:
		return "keys.whichkey"
	case PathKeysLegacyHints:
		return "keys.legacyhints"
	case PathKeysClipboard:
		return "keys.clipboard"
	case PathKeysIgnoreCase:
		return "keys.ignorecase"
	case PathKeysSmartCase:
		return "keys.smartcase"
	case PathKeysWrapScan:
		return "keys.wrapscan"
	case PathKeysHLSearch:
		return "keys.hlsearch"
	case PathKeysIncSearch:
		return "keys.incsearch"
	}
	return ""
}

func PathByName(name string) (Path, bool) {
	for p := Path(0); p < PathCount; p++ {
		if p.String() == name {
			return p, true
		}
	}
	return 0, false
}

const (
	DirName    = "lazycider"
	FileName   = "config.json"
	MaxBytes   = 64 << 10
	SecretsDir = "secrets"
)

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, DirName), nil
}

func File() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName), nil
}
