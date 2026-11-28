package i18n

func enInput() []Entry {
	return []Entry{
		InputHelpDown & areaMask:          {Other: "down one item"},
		InputHelpUp & areaMask:            {Other: "up one item"},
		InputHelpFirst & areaMask:         {Other: "first item"},
		InputHelpLast & areaMask:          {Other: "last item"},
		InputHelpOpen & areaMask:          {Other: "open or play"},
		InputHelpRight & areaMask:         {Other: "into, or next column"},
		InputHelpLeft & areaMask:          {Other: "up a level, or previous column"},
		InputHelpCatalogSearch & areaMask: {Other: "search the catalog"},
		InputHelpLyrics & areaMask:        {Other: "lyrics"},
		InputHelpUpNext & areaMask:        {Other: "up next"},
		InputHelpPaneRight & areaMask:     {Other: "pane to the right"},
		InputHelpCmdline & areaMask:       {Other: "command line"},
		InputHelpEscape & areaMask:        {Other: "cancel"},
		InputHelpQuit & areaMask:          {Other: "save and quit"},
	}
}
