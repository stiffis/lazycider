package i18n

func enCore() []Entry {
	return []Entry{
		CoreNotSupported & areaMask:       {Other: "not supported by {1}"},
		CorePasteIgnored & areaMask:       {Other: "paste ignored · g/ to search"},
		CoreTooManyCommands & areaMask:    {Other: "too many queued commands · dropped oldest"},
		CoreTerminalTooSmall & areaMask:   {Other: "Terminal too small", Short: "Too small"},
		CoreUnknownCommand & areaMask:     {Other: "E492: Not a command: {1}"},
		CoreBackendUnavailable & areaMask: {Other: "{1} is not reachable"},
		CoreStateUnsafe & areaMask:        {Other: "state file refused: {1}"},
	}
}
