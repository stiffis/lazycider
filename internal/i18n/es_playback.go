package i18n

func esPlayback() []Entry {
	return []Entry{
		PlaybackRetrying & areaMask:      {Other: "{1} tarda más de lo habitual · reintentando…", Short: "reintentando…"},
		PlaybackUnreachable & areaMask:   {Other: "no se puede conectar con {1}", Short: "sin conexión"},
		PlaybackAuthRejected & areaMask:  {Other: "{1} rechazó el token ({2})", Short: "token rechazado"},
		PlaybackBusy & areaMask:          {Other: "{1} está ocupado · inténtalo de nuevo"},
		PlaybackUnsupported & areaMask:   {Other: "{1} no admite {2}"},
		PlaybackRateLimited & areaMask:   {Other: "{1} está limitando las peticiones · bajando el ritmo"},
		PlaybackNotFound & areaMask:      {Other: "{1} no encontró ese elemento"},
		PlaybackProtocol & areaMask:      {Other: "{1} envió una respuesta inesperada"},
		PlaybackTimeout & areaMask:       {Other: "{1} no respondió a tiempo"},
		PlaybackControlFailed & areaMask: {Other: "{2} falló en {1}"},
		PlaybackQueueFailed & areaMask:   {Other: "no se pudo leer la cola de {1}"},
		PlaybackLyricsFailed & areaMask:  {Other: "Letra no disponible"},
		PlaybackArtFailed & areaMask:     {Other: "Portada no disponible"},
	}
}
