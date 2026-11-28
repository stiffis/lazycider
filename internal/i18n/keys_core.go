package i18n

const (
	CoreNotSupported Key = AreaCore + iota
	CorePasteIgnored
	CoreTooManyCommands
	CoreTerminalTooSmall
	CoreUnknownCommand
	CoreBackendUnavailable
	CoreStateUnsafe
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
	}
}
