package i18n

func esCore() []Entry {
	return []Entry{
		CoreNotSupported & areaMask:       {Other: "{1} no lo admite"},
		CorePasteIgnored & areaMask:       {Other: "pegado ignorado · g/ para buscar"},
		CoreTooManyCommands & areaMask:    {Other: "demasiados comandos en cola · se descartó el más antiguo"},
		CoreTerminalTooSmall & areaMask:   {Other: "Terminal demasiado pequeña", Short: "Muy pequeña"},
		CoreUnknownCommand & areaMask:     {Other: "E492: No es un comando: {1}"},
		CoreBackendUnavailable & areaMask: {Other: "no se puede conectar con {1}"},
		CoreStateUnsafe & areaMask:        {Other: "archivo de estado rechazado: {1}"},
		CoreStateReplace & areaMask:       {Other: "state.json fue rechazado ({1}). ¿Reemplazarlo? y/N"},
		CoreStateNewer & areaMask:         {Other: "state.json es de una versión más nueva; esta sesión no lo guardará"},
		CoreStateSaveFailed & areaMask:    {Other: "no se pudo guardar state.json: {1}"},
		CoreSaveLocked & areaMask:         {Other: "otra instancia de lazycider está guardando; se reintentará"},
		CoreStateUnavailable & areaMask:   {Other: "No se puede guardar esta sesión ({1})"},
	}
}
