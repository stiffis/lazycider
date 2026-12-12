package i18n

func enChrome() []Entry {
	return []Entry{
		ChromeLyrics & areaMask:        {Other: "Lyrics", Short: "Lyr"},
		ChromeUpNext & areaMask:        {Other: "Up Next", Short: "Next"},
		ChromeVolume & areaMask:        {Other: "vol"},
		ChromeMuted & areaMask:         {Other: "muted"},
		ChromeNoSong & areaMask:        {Other: "No Song Playing"},
		ChromeConnecting & areaMask:    {Other: "connecting"},
		ChromeOffline & areaMask:       {Other: "offline"},
		ChromeOfflineRetry & areaMask:  {Other: "offline · retry {1} s"},
		ChromeTooSmallNeeds & areaMask: {Other: "needs {1} · now {2}"},
		ChromeQuitHint & areaMask:      {Other: ":q quit"},
		ChromeModeInsert & areaMask:    {Other: "-- INSERT --"},
		ChromeModeConfirm & areaMask:   {Other: "-- CONFIRM --"},
		ChromeModeVisual & areaMask:    {Other: "-- VISUAL LINE --"},
		ChromeInternalError & areaMask: {Other: "internal error · the last update was cut short"},
		ChromeControlFailed & areaMask: {Other: "{1} failed"},
		ChromeSaveFailed & areaMask:    {Other: "could not save the state"},
	}
}
