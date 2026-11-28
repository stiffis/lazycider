package i18n

const (
	PlaybackRetrying Key = AreaPlayback + iota
	PlaybackUnreachable
	PlaybackAuthRejected
	PlaybackBusy
	PlaybackUnsupported
	PlaybackRateLimited
	PlaybackNotFound
	PlaybackProtocol
	PlaybackTimeout
	PlaybackControlFailed
	PlaybackQueueFailed
	PlaybackLyricsFailed
	PlaybackArtFailed
)

func playbackNames() []string {
	return []string{
		PlaybackRetrying & areaMask:      "playback.retrying",
		PlaybackUnreachable & areaMask:   "playback.unreachable",
		PlaybackAuthRejected & areaMask:  "playback.auth_rejected",
		PlaybackBusy & areaMask:          "playback.busy",
		PlaybackUnsupported & areaMask:   "playback.unsupported",
		PlaybackRateLimited & areaMask:   "playback.rate_limited",
		PlaybackNotFound & areaMask:      "playback.not_found",
		PlaybackProtocol & areaMask:      "playback.protocol",
		PlaybackTimeout & areaMask:       "playback.timeout",
		PlaybackControlFailed & areaMask: "playback.control_failed",
		PlaybackQueueFailed & areaMask:   "playback.queue_failed",
		PlaybackLyricsFailed & areaMask:  "playback.lyrics_failed",
		PlaybackArtFailed & areaMask:     "playback.art_failed",
	}
}
