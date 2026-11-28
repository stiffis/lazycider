package i18n

func esInput() []Entry {
	return []Entry{
		InputHelpDown & areaMask:          {Other: "bajar un elemento"},
		InputHelpUp & areaMask:            {Other: "subir un elemento"},
		InputHelpFirst & areaMask:         {Other: "primer elemento"},
		InputHelpLast & areaMask:          {Other: "último elemento"},
		InputHelpOpen & areaMask:          {Other: "abrir o reproducir"},
		InputHelpRight & areaMask:         {Other: "entrar, o columna siguiente"},
		InputHelpLeft & areaMask:          {Other: "subir un nivel, o columna anterior"},
		InputHelpCatalogSearch & areaMask: {Other: "buscar en el catálogo"},
		InputHelpLyrics & areaMask:        {Other: "letra"},
		InputHelpUpNext & areaMask:        {Other: "a continuación"},
		InputHelpPaneRight & areaMask:     {Other: "panel a la derecha"},
		InputHelpCmdline & areaMask:       {Other: "línea de comandos"},
		InputHelpEscape & areaMask:        {Other: "cancelar"},
		InputHelpQuit & areaMask:          {Other: "guardar y salir"},
	}
}
