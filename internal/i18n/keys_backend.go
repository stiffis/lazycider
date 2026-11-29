package i18n

const (
	BackendCider Key = AreaBackend + iota
	BackendMPD
	BackendMPRIS
	BackendOptAPIBase
	BackendOptToken
	BackendOptTokenHeader
	BackendOptStorefront
	BackendOptCAFile
	BackendOptAddress
	BackendOptMusicDir
	BackendOptPlayer
	BackendHelpAPIBase
	BackendHelpToken
	BackendHelpStorefront
	BackendHelpCAFile
	BackendHelpGeneric
	BackendSwitched
	BackendDisconnected
	BackendTokenExposed
	BackendTokenInvalidEnv
	BackendTokenEnvFile
	BackendTokenInvalidEnvFile
	BackendTokenInvalidFile
	BackendTokenUnsafe
	BackendTokenWithheld
	BackendWarning
)

func backendNames() []string {
	return []string{
		BackendWarning & areaMask:             "backend.warning",
		BackendCider & areaMask:               "backend.cider",
		BackendMPD & areaMask:                 "backend.mpd",
		BackendMPRIS & areaMask:               "backend.mpris",
		BackendOptAPIBase & areaMask:          "backend.option.api_base",
		BackendOptToken & areaMask:            "backend.option.token",
		BackendOptTokenHeader & areaMask:      "backend.option.token_header",
		BackendOptStorefront & areaMask:       "backend.option.storefront",
		BackendOptCAFile & areaMask:           "backend.option.ca_file",
		BackendOptAddress & areaMask:          "backend.option.address",
		BackendOptMusicDir & areaMask:         "backend.option.music_dir",
		BackendOptPlayer & areaMask:           "backend.option.player",
		BackendHelpAPIBase & areaMask:         "backend.help.api_base",
		BackendHelpToken & areaMask:           "backend.help.token",
		BackendHelpStorefront & areaMask:      "backend.help.storefront",
		BackendHelpCAFile & areaMask:          "backend.help.ca_file",
		BackendHelpGeneric & areaMask:         "backend.help.generic",
		BackendSwitched & areaMask:            "backend.switched",
		BackendDisconnected & areaMask:        "backend.disconnected",
		BackendTokenExposed & areaMask:        "backend.token.exposed",
		BackendTokenInvalidEnv & areaMask:     "backend.token.invalid_env",
		BackendTokenEnvFile & areaMask:        "backend.token.env_file",
		BackendTokenInvalidEnvFile & areaMask: "backend.token.invalid_env_file",
		BackendTokenInvalidFile & areaMask:    "backend.token.invalid_file",
		BackendTokenUnsafe & areaMask:         "backend.token.unsafe",
		BackendTokenWithheld & areaMask:       "backend.token.withheld",
	}
}
