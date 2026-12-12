package i18n

func esChrome() []Entry {
	return []Entry{
		ChromeLyrics & areaMask:        {Other: "Letra", Short: "Letra"},
		ChromeUpNext & areaMask:        {Other: "A continuación", Short: "Cola"},
		ChromeVolume & areaMask:        {Other: "vol"},
		ChromeMuted & areaMask:         {Other: "silencio"},
		ChromeNoSong & areaMask:        {Other: "Nada en reproducción"},
		ChromeConnecting & areaMask:    {Other: "conectando"},
		ChromeOffline & areaMask:       {Other: "sin conexión"},
		ChromeOfflineRetry & areaMask:  {Other: "sin conexión · reintento en {1} s"},
		ChromeTooSmallNeeds & areaMask: {Other: "necesita {1} · ahora {2}"},
		ChromeQuitHint & areaMask:      {Other: ":q salir"},
		ChromeModeInsert & areaMask:    {Other: "-- INSERTAR --"},
		ChromeModeConfirm & areaMask:   {Other: "-- CONFIRMAR --"},
		ChromeModeVisual & areaMask:    {Other: "-- VISUAL LÍNEA --"},
		ChromeInternalError & areaMask: {Other: "error interno · la última actualización quedó incompleta"},
		ChromeControlFailed & areaMask: {Other: "falló {1}"},
		ChromeSaveFailed & areaMask:    {Other: "no se pudo guardar el estado"},
	}
}
