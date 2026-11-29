package i18n

const (
	CoreNotSupported Key = AreaCore + iota
	CorePasteIgnored
	CoreTooManyCommands
	CoreTerminalTooSmall
	CoreUnknownCommand
	CoreBackendUnavailable
	CoreStateUnsafe
	CoreStateReplace
	CoreStateNewer
	CoreStateSaveFailed
	CoreSaveLocked
	CoreStateUnavailable
)

func coreNames() []string {
	return []string{
		CoreNotSupported & areaMask:       "core.not_supported",
		CorePasteIgnored & areaMask:       "core.paste_ignored",
		CoreTooManyCommands & areaMask:    "core.too_many_commands",
		CoreTerminalTooSmall & areaMask:   "core.terminal_too_small",
		CoreUnknownCommand & areaMask:     "core.unknown_command",
		CoreBackendUnavailable & areaMask: "core.backend_unavailable",
		CoreStateUnsafe & areaMask:        "core.state_unsafe",
		CoreStateReplace & areaMask:       "core.state_replace",
		CoreStateNewer & areaMask:         "core.state_newer",
		CoreStateSaveFailed & areaMask:    "core.state_save_failed",
		CoreSaveLocked & areaMask:         "core.save_locked",
		CoreStateUnavailable & areaMask:   "core.state_unavailable",
	}
}
