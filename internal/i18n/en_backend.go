package i18n

func enBackend() []Entry {
	return []Entry{
		BackendWarning & areaMask:             {Other: "Player warning · {1}"},
		BackendCider & areaMask:               {Other: "Cider"},
		BackendMPD & areaMask:                 {Other: "MPD"},
		BackendMPRIS & areaMask:               {Other: "MPRIS"},
		BackendOptAPIBase & areaMask:          {Other: "API base"},
		BackendOptToken & areaMask:            {Other: "API token"},
		BackendOptTokenHeader & areaMask:      {Other: "Token header"},
		BackendOptStorefront & areaMask:       {Other: "Storefront"},
		BackendOptCAFile & areaMask:           {Other: "CA file"},
		BackendOptAddress & areaMask:          {Other: "Address"},
		BackendOptMusicDir & areaMask:         {Other: "Music directory", Short: "Music dir"},
		BackendOptPlayer & areaMask:           {Other: "Player"},
		BackendHelpAPIBase & areaMask:         {Other: "http(s)://host:port of Cider's RPC server. Enter applies."},
		BackendHelpToken & areaMask:           {Other: "Write-only. Enter edits, dd deletes the stored token."},
		BackendHelpStorefront & areaMask:      {Other: "auto or a two-letter country code."},
		BackendHelpCAFile & areaMask:          {Other: "Absolute path of a PEM bundle for an https API base."},
		BackendHelpGeneric & areaMask:         {Other: "Applies when the backend reconnects."},
		BackendSwitched & areaMask:            {Other: "Backend: {1} · u to undo"},
		BackendDisconnected & areaMask:        {Other: "disconnected"},
		BackendTokenExposed & areaMask:        {Other: "the Cider token was readable by other users; regenerate it in Cider"},
		BackendTokenInvalidEnv & areaMask:     {Other: "CIDER_API_TOKEN ignored: use 1-4096 visible ASCII characters"},
		BackendTokenEnvFile & areaMask:        {Other: "CIDER_API_TOKEN_FILE ignored: the file is not private or not readable"},
		BackendTokenInvalidEnvFile & areaMask: {Other: "CIDER_API_TOKEN_FILE ignored: invalid token"},
		BackendTokenInvalidFile & areaMask:    {Other: "stored Cider token ignored: invalid secrets file"},
		BackendTokenUnsafe & areaMask:         {Other: "stored Cider token ignored: unsafe secrets directory"},
		BackendTokenWithheld & areaMask:       {Other: "token not sent to {1}"},
	}
}
