package event

import (
	"time"

	"github.com/stiffis/lazycider/internal/backend"
	"github.com/stiffis/lazycider/internal/caps"
	"github.com/stiffis/lazycider/internal/config"
	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/persist"
)

const (
	KindStateLoaded Kind = baseApp + iota
	KindStateSaved
	KindConfigChanged
	KindLayoutOptionsChanged
	KindKeyOptionsChanged
	KindArtworkModeChanged
	KindLyricsProvidersChanged
	KindCapsChanged
	KindBackendSwapped
	KindVisibilityChanged
	KindNotice
	KindConfirmRequested
	KindTokenChanged
)

const (
	NoticeConfirmSendToken = i18n.SettingsConfirmSendToken
	NoticeConfirmReplace   = i18n.SettingsConfirmReplace
	NoticeKeptBase         = i18n.SettingsKeptBase
	NoticeEnvLocked        = i18n.SettingsErrEnvLocked
	NoticeInvalid          = i18n.SettingsErrInvalid
	NoticeReadOnly         = i18n.SettingsErrReadOnly
	NoticeSaveFailed       = i18n.SettingsErrSaveFailed
	NoticeApplied          = i18n.SettingsApplied
	NoticeBackendMissing   = i18n.SettingsWarnBackendMissing
	NoticeTokenExposed     = i18n.BackendTokenExposed
	NoticeTokenWithheld    = i18n.BackendTokenWithheld
	NoticeBackendSwitched  = i18n.BackendSwitched
	NoticeDisconnected     = i18n.BackendDisconnected
	NoticeStateUnsafe      = i18n.CoreStateUnsafe
	NoticeStateReplace     = i18n.CoreStateReplace
	NoticeStateNewer       = i18n.CoreStateNewer
	NoticeStateSaveFailed  = i18n.CoreStateSaveFailed
)

type TokenSource uint8

const (
	TokenNone TokenSource = iota
	TokenEnv
	TokenEnvFile
	TokenSecrets
)

type LayoutPrefs struct {
	SidebarCols, RightCols int
	SearchBox              bool
	Cover                  bool
	Sections               []string
}

type KeyPrefs struct {
	TimeoutMS   int
	WhichKey    bool
	LegacyHints bool
	IgnoreCase  bool
	SmartCase   bool
	WrapScan    bool
	HLSearch    bool
	IncSearch   bool
}

type StateLoaded struct {
	Snapshot persist.Snapshot
	Err      error
}

type StateSaved struct {
	Quit bool
	Err  error
}

type ConfigChanged struct {
	Areas config.AreaSet
	Eff   *config.Effective
}

type LayoutOptionsChanged struct{ Opts LayoutPrefs }

type KeyOptionsChanged struct{ Opts KeyPrefs }

type ArtworkModeChanged struct{ Mode uint8 }

type LyricsProvidersChanged struct {
	Order   []string
	Enabled []bool
}

type CapsChanged struct {
	Caps    caps.Set
	Backend string
}

type BackendSwapped struct {
	B    backend.Backend
	Info backend.Info
}

type VisibilityChanged struct{ Queue, Lyrics, TermFocus bool }

type Notice struct {
	Source   string
	Severity Severity
	Key      i18n.Key
	Args     []string
	TTL      time.Duration
}

type ConfirmRequested struct {
	Source string
	Token  uint64
	Key    i18n.Key
	Args   []string
}

type TokenChanged struct {
	Source   TokenSource
	Withheld bool
}

func (StateLoaded) Kind() Kind            { return KindStateLoaded }
func (StateSaved) Kind() Kind             { return KindStateSaved }
func (ConfigChanged) Kind() Kind          { return KindConfigChanged }
func (LayoutOptionsChanged) Kind() Kind   { return KindLayoutOptionsChanged }
func (KeyOptionsChanged) Kind() Kind      { return KindKeyOptionsChanged }
func (ArtworkModeChanged) Kind() Kind     { return KindArtworkModeChanged }
func (LyricsProvidersChanged) Kind() Kind { return KindLyricsProvidersChanged }
func (CapsChanged) Kind() Kind            { return KindCapsChanged }
func (BackendSwapped) Kind() Kind         { return KindBackendSwapped }
func (VisibilityChanged) Kind() Kind      { return KindVisibilityChanged }
func (Notice) Kind() Kind                 { return KindNotice }
func (ConfirmRequested) Kind() Kind       { return KindConfirmRequested }
func (TokenChanged) Kind() Kind           { return KindTokenChanged }
