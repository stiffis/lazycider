package i18n

const (
	InputHelpDown Key = AreaInput + iota
	InputHelpUp
	InputHelpFirst
	InputHelpLast
	InputHelpOpen
	InputHelpRight
	InputHelpLeft
	InputHelpCatalogSearch
	InputHelpLyrics
	InputHelpUpNext
	InputHelpPaneRight
	InputHelpCmdline
	InputHelpEscape
	InputHelpQuit
)

func inputNames() []string {
	return []string{
		InputHelpDown & areaMask:          "input.help.down",
		InputHelpUp & areaMask:            "input.help.up",
		InputHelpFirst & areaMask:         "input.help.first",
		InputHelpLast & areaMask:          "input.help.last",
		InputHelpOpen & areaMask:          "input.help.open",
		InputHelpRight & areaMask:         "input.help.right",
		InputHelpLeft & areaMask:          "input.help.left",
		InputHelpCatalogSearch & areaMask: "input.help.catalog_search",
		InputHelpLyrics & areaMask:        "input.help.lyrics",
		InputHelpUpNext & areaMask:        "input.help.up_next",
		InputHelpPaneRight & areaMask:     "input.help.pane_right",
		InputHelpCmdline & areaMask:       "input.help.cmdline",
		InputHelpEscape & areaMask:        "input.help.escape",
		InputHelpQuit & areaMask:          "input.help.quit",
	}
}
