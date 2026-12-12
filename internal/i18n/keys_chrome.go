package i18n

const (
	ChromeLyrics Key = AreaChrome + iota
	ChromeUpNext
	ChromeVolume
	ChromeMuted
	ChromeNoSong
	ChromeConnecting
	ChromeOffline
	ChromeOfflineRetry
	ChromeTooSmallNeeds
	ChromeQuitHint
	ChromeModeInsert
	ChromeModeConfirm
	ChromeModeVisual
	ChromeInternalError
	ChromeControlFailed
	ChromeSaveFailed
)

func chromeNames() []string {
	return []string{
		ChromeLyrics & areaMask:        "chrome.lyrics",
		ChromeUpNext & areaMask:        "chrome.up_next",
		ChromeVolume & areaMask:        "chrome.volume",
		ChromeMuted & areaMask:         "chrome.muted",
		ChromeNoSong & areaMask:        "chrome.no_song",
		ChromeConnecting & areaMask:    "chrome.connecting",
		ChromeOffline & areaMask:       "chrome.offline",
		ChromeOfflineRetry & areaMask:  "chrome.offline_retry",
		ChromeTooSmallNeeds & areaMask: "chrome.too_small_needs",
		ChromeQuitHint & areaMask:      "chrome.quit_hint",
		ChromeModeInsert & areaMask:    "chrome.mode_insert",
		ChromeModeConfirm & areaMask:   "chrome.mode_confirm",
		ChromeModeVisual & areaMask:    "chrome.mode_visual",
		ChromeInternalError & areaMask: "chrome.internal_error",
		ChromeControlFailed & areaMask: "chrome.control_failed",
		ChromeSaveFailed & areaMask:    "chrome.save_failed",
	}
}
