package i18n

const (
	SettingsTitle Key = AreaSettings + iota
	SettingsSecAppearance
	SettingsSecLanguage
	SettingsSecSource
	SettingsSecConnection
	SettingsSecLyrics
	SettingsSecPolling
	SettingsSecLayout
	SettingsSecKeys
	SettingsSecDiagnostics
	SettingsLabelThemeMode
	SettingsLabelThemeFamily
	SettingsLabelBackground
	SettingsLabelArtwork
	SettingsLabelCacheMB
	SettingsLabelRedetect
	SettingsLabelLanguage
	SettingsLabelBackend
	SettingsLabelProfile
	SettingsLabelUnfocused
	SettingsLabelSidebarWidth
	SettingsLabelRightWidth
	SettingsLabelSearchBox
	SettingsLabelCover
	SettingsLabelTimeout
	SettingsLabelWhichKey
	SettingsLabelLegacyHints
	SettingsLabelClipboard
	SettingsLabelIgnoreCase
	SettingsLabelSmartCase
	SettingsLabelWrapScan
	SettingsLabelHLSearch
	SettingsLabelIncSearch
	SettingsLabelConfigFile
	SettingsLabelWarnings
	SettingsLabelCaps
	SettingsHelpThemeMode
	SettingsHelpThemeFamily
	SettingsHelpBackground
	SettingsHelpArtwork
	SettingsHelpCacheMB
	SettingsHelpRedetect
	SettingsHelpLanguage
	SettingsHelpBackend
	SettingsHelpProfile
	SettingsHelpUnfocused
	SettingsHelpWidth
	SettingsHelpToggle
	SettingsHelpTimeout
	SettingsHelpClipboard
	SettingsHelpDiagnostics
	SettingsHelpLyrics
	SettingsHelpSections
	SettingsOn
	SettingsOff
	SettingsAuto
	SettingsAutoResolved
	SettingsTokenSetEnv
	SettingsTokenSetFile
	SettingsTokenSetSecrets
	SettingsTokenNotSet
	SettingsBadgeEnv
	SettingsBadgeRejected
	SettingsBadgeStaged
	SettingsBadgeNotInBuild
	SettingsNotePrivacy
	SettingsNoteTerminalFamily
	SettingsNoteNoColor
	SettingsNoteInsecure
	SettingsNoteCaps
	SettingsFileAbsent
	SettingsFileLoaded
	SettingsFileManaged
	SettingsFileNewer
	SettingsFileRejected
	SettingsFileUnsafe
	SettingsWarnInvalid
	SettingsWarnUnknownKey
	SettingsWarnEnvInvalid
	SettingsWarnTightened
	SettingsWarnBackendMissing
	SettingsWarnSlow
	SettingsWarnMerged
	SettingsWarnClamped
	SettingsConfirmSendToken
	SettingsConfirmReplace
	SettingsConfirmDeleteToken
	SettingsErrEnvLocked
	SettingsErrInvalid
	SettingsErrReadOnly
	SettingsErrSaveFailed
	SettingsErrTokenCmd
	SettingsApplied
	SettingsKeptBase
	SettingsHints
	SettingsBadgeDraft
	SettingsLabelEditing
)

func settingsNames() []string {
	return []string{
		SettingsTitle & areaMask:              "settings.title",
		SettingsSecAppearance & areaMask:      "settings.section.appearance",
		SettingsSecLanguage & areaMask:        "settings.section.language",
		SettingsSecSource & areaMask:          "settings.section.source",
		SettingsSecConnection & areaMask:      "settings.section.connection",
		SettingsSecLyrics & areaMask:          "settings.section.lyrics",
		SettingsSecPolling & areaMask:         "settings.section.polling",
		SettingsSecLayout & areaMask:          "settings.section.layout",
		SettingsSecKeys & areaMask:            "settings.section.keys",
		SettingsSecDiagnostics & areaMask:     "settings.section.diagnostics",
		SettingsLabelThemeMode & areaMask:     "settings.label.theme_mode",
		SettingsLabelThemeFamily & areaMask:   "settings.label.theme_family",
		SettingsLabelBackground & areaMask:    "settings.label.background",
		SettingsLabelArtwork & areaMask:       "settings.label.artwork",
		SettingsLabelCacheMB & areaMask:       "settings.label.cache_mb",
		SettingsLabelRedetect & areaMask:      "settings.label.redetect",
		SettingsLabelLanguage & areaMask:      "settings.label.language",
		SettingsLabelBackend & areaMask:       "settings.label.backend",
		SettingsLabelProfile & areaMask:       "settings.label.profile",
		SettingsLabelUnfocused & areaMask:     "settings.label.unfocused",
		SettingsLabelSidebarWidth & areaMask:  "settings.label.sidebar_width",
		SettingsLabelRightWidth & areaMask:    "settings.label.right_width",
		SettingsLabelSearchBox & areaMask:     "settings.label.search_box",
		SettingsLabelCover & areaMask:         "settings.label.cover",
		SettingsLabelTimeout & areaMask:       "settings.label.timeout",
		SettingsLabelWhichKey & areaMask:      "settings.label.which_key",
		SettingsLabelLegacyHints & areaMask:   "settings.label.legacy_hints",
		SettingsLabelClipboard & areaMask:     "settings.label.clipboard",
		SettingsLabelIgnoreCase & areaMask:    "settings.label.ignore_case",
		SettingsLabelSmartCase & areaMask:     "settings.label.smart_case",
		SettingsLabelWrapScan & areaMask:      "settings.label.wrap_scan",
		SettingsLabelHLSearch & areaMask:      "settings.label.hl_search",
		SettingsLabelIncSearch & areaMask:     "settings.label.inc_search",
		SettingsLabelConfigFile & areaMask:    "settings.label.config_file",
		SettingsLabelWarnings & areaMask:      "settings.label.warnings",
		SettingsLabelCaps & areaMask:          "settings.label.caps",
		SettingsHelpThemeMode & areaMask:      "settings.help.theme_mode",
		SettingsHelpThemeFamily & areaMask:    "settings.help.theme_family",
		SettingsHelpBackground & areaMask:     "settings.help.background",
		SettingsHelpArtwork & areaMask:        "settings.help.artwork",
		SettingsHelpCacheMB & areaMask:        "settings.help.cache_mb",
		SettingsHelpRedetect & areaMask:       "settings.help.redetect",
		SettingsHelpLanguage & areaMask:       "settings.help.language",
		SettingsHelpBackend & areaMask:        "settings.help.backend",
		SettingsHelpProfile & areaMask:        "settings.help.profile",
		SettingsHelpUnfocused & areaMask:      "settings.help.unfocused",
		SettingsHelpWidth & areaMask:          "settings.help.width",
		SettingsHelpToggle & areaMask:         "settings.help.toggle",
		SettingsHelpTimeout & areaMask:        "settings.help.timeout",
		SettingsHelpClipboard & areaMask:      "settings.help.clipboard",
		SettingsHelpDiagnostics & areaMask:    "settings.help.diagnostics",
		SettingsHelpLyrics & areaMask:         "settings.help.lyrics",
		SettingsHelpSections & areaMask:       "settings.help.sections",
		SettingsOn & areaMask:                 "settings.on",
		SettingsOff & areaMask:                "settings.off",
		SettingsAuto & areaMask:               "settings.auto",
		SettingsAutoResolved & areaMask:       "settings.auto_resolved",
		SettingsTokenSetEnv & areaMask:        "settings.token.set_env",
		SettingsTokenSetFile & areaMask:       "settings.token.set_file",
		SettingsTokenSetSecrets & areaMask:    "settings.token.set_secrets",
		SettingsTokenNotSet & areaMask:        "settings.token.not_set",
		SettingsBadgeEnv & areaMask:           "settings.badge.env",
		SettingsBadgeRejected & areaMask:      "settings.badge.rejected",
		SettingsBadgeStaged & areaMask:        "settings.badge.staged",
		SettingsBadgeNotInBuild & areaMask:    "settings.badge.not_in_build",
		SettingsNotePrivacy & areaMask:        "settings.note.privacy",
		SettingsNoteTerminalFamily & areaMask: "settings.note.terminal_family",
		SettingsNoteNoColor & areaMask:        "settings.note.no_color",
		SettingsNoteInsecure & areaMask:       "settings.note.insecure",
		SettingsNoteCaps & areaMask:           "settings.note.caps",
		SettingsFileAbsent & areaMask:         "settings.file.absent",
		SettingsFileLoaded & areaMask:         "settings.file.loaded",
		SettingsFileManaged & areaMask:        "settings.file.managed",
		SettingsFileNewer & areaMask:          "settings.file.newer",
		SettingsFileRejected & areaMask:       "settings.file.rejected",
		SettingsFileUnsafe & areaMask:         "settings.file.unsafe",
		SettingsWarnInvalid & areaMask:        "settings.warn.invalid",
		SettingsWarnUnknownKey & areaMask:     "settings.warn.unknown_key",
		SettingsWarnEnvInvalid & areaMask:     "settings.warn.env_invalid",
		SettingsWarnTightened & areaMask:      "settings.warn.tightened",
		SettingsWarnBackendMissing & areaMask: "settings.warn.backend_missing",
		SettingsWarnSlow & areaMask:           "settings.warn.slow",
		SettingsWarnMerged & areaMask:         "settings.warn.merged",
		SettingsWarnClamped & areaMask:        "settings.warn.clamped",
		SettingsConfirmSendToken & areaMask:   "settings.confirm.send_token",
		SettingsConfirmReplace & areaMask:     "settings.confirm.replace",
		SettingsConfirmDeleteToken & areaMask: "settings.confirm.delete_token",
		SettingsErrEnvLocked & areaMask:       "settings.err.env_locked",
		SettingsErrInvalid & areaMask:         "settings.err.invalid",
		SettingsErrReadOnly & areaMask:        "settings.err.read_only",
		SettingsErrSaveFailed & areaMask:      "settings.err.save_failed",
		SettingsErrTokenCmd & areaMask:        "settings.err.token_cmd",
		SettingsApplied & areaMask:            "settings.applied",
		SettingsKeptBase & areaMask:           "settings.kept_base",
		SettingsHints & areaMask:              "settings.hints",
		SettingsBadgeDraft & areaMask:         "settings.badge.draft",
		SettingsLabelEditing & areaMask:       "settings.hints.editing",
	}
}
