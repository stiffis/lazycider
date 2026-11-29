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
		CoreStateReplace & areaMask:       {Other: "state.json was rejected ({1}). Replace it? y/N"},
		CoreStateNewer & areaMask:         {Other: "state.json is from a newer version; not saving this session"},
		CoreStateSaveFailed & areaMask:    {Other: "could not save state.json: {1}"},
		CoreSaveLocked & areaMask:         {Other: "another lazycider instance is saving; will retry"},
		CoreStateUnavailable & areaMask:   {Other: "Cannot save this session ({1})"},
	}
}
