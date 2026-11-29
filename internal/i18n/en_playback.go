package i18n

func enPlayback() []Entry {
	return []Entry{
		PlaybackRetrying & areaMask:      {Other: "{1} is taking longer than usual · retrying…", Short: "retrying…"},
		PlaybackUnreachable & areaMask:   {Other: "{1} is not reachable", Short: "offline"},
		PlaybackAuthRejected & areaMask:  {Other: "{1} rejected the token ({2})", Short: "token rejected"},
		PlaybackBusy & areaMask:          {Other: "{1} is busy · try again"},
		PlaybackUnsupported & areaMask:   {Other: "{2} is not supported by {1}"},
		PlaybackRateLimited & areaMask:   {Other: "{1} is limiting requests · slowing down"},
		PlaybackNotFound & areaMask:      {Other: "{1} could not find that item"},
		PlaybackProtocol & areaMask:      {Other: "{1} sent an unexpected reply"},
		PlaybackTimeout & areaMask:       {Other: "{1} did not answer in time"},
		PlaybackControlFailed & areaMask: {Other: "{2} failed on {1}"},
		PlaybackQueueFailed & areaMask:   {Other: "could not read the queue from {1}"},
		PlaybackLyricsFailed & areaMask:  {Other: "Lyrics unavailable"},
		PlaybackArtFailed & areaMask:     {Other: "Artwork unavailable"},
	}
}
