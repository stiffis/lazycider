package i18n

func esBackend() []Entry {
	return []Entry{
		BackendWarning & areaMask:             {Other: "Aviso del reproductor · {1}"},
		BackendCider & areaMask:               {Other: "Cider"},
		BackendMPD & areaMask:                 {Other: "MPD"},
		BackendMPRIS & areaMask:               {Other: "MPRIS"},
		BackendOptAPIBase & areaMask:          {Other: "URL de la API"},
		BackendOptToken & areaMask:            {Other: "Token de la API"},
		BackendOptTokenHeader & areaMask:      {Other: "Cabecera del token"},
		BackendOptStorefront & areaMask:       {Other: "Tienda"},
		BackendOptCAFile & areaMask:           {Other: "Archivo de CA"},
		BackendOptAddress & areaMask:          {Other: "Dirección"},
		BackendOptMusicDir & areaMask:         {Other: "Carpeta de música", Short: "Música"},
		BackendOptPlayer & areaMask:           {Other: "Reproductor"},
		BackendHelpAPIBase & areaMask:         {Other: "http(s)://host:puerto del servidor RPC de Cider. Enter aplica."},
		BackendHelpToken & areaMask:           {Other: "Solo escritura. Enter edita, dd borra el token guardado."},
		BackendHelpStorefront & areaMask:      {Other: "auto o un código de país de dos letras."},
		BackendHelpCAFile & areaMask:          {Other: "Ruta absoluta de un paquete PEM para una URL https."},
		BackendHelpGeneric & areaMask:         {Other: "Se aplica cuando el backend se reconecta."},
		BackendSwitched & areaMask:            {Other: "Backend: {1} · u para deshacer"},
		BackendDisconnected & areaMask:        {Other: "desconectado"},
		BackendTokenExposed & areaMask:        {Other: "el token de Cider era legible por otros usuarios; genéralo de nuevo en Cider"},
		BackendTokenInvalidEnv & areaMask:     {Other: "CIDER_API_TOKEN ignorado: usa de 1 a 4096 caracteres ASCII visibles"},
		BackendTokenEnvFile & areaMask:        {Other: "CIDER_API_TOKEN_FILE ignorado: el archivo no es privado o no se puede leer"},
		BackendTokenInvalidEnvFile & areaMask: {Other: "CIDER_API_TOKEN_FILE ignorado: token no válido"},
		BackendTokenInvalidFile & areaMask:    {Other: "token de Cider guardado ignorado: archivo de secretos no válido"},
		BackendTokenUnsafe & areaMask:         {Other: "token de Cider guardado ignorado: carpeta de secretos insegura"},
		BackendTokenWithheld & areaMask:       {Other: "token no enviado a {1}"},
	}
}
