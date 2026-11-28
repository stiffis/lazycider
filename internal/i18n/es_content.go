package i18n

func esContent() []Entry {
	return []Entry{
		ContentPageHome & areaMask:                {Other: "Inicio"},
		ContentPageNew & areaMask:                 {Other: "Novedades"},
		ContentPageRadio & areaMask:               {Other: "Radio"},
		ContentPageRecentlyAdded & areaMask:       {Other: "Agregado recientemente"},
		ContentPageSongs & areaMask:               {Other: "Canciones"},
		ContentPageAlbums & areaMask:              {Other: "Álbumes"},
		ContentPageArtists & areaMask:             {Other: "Artistas"},
		ContentPageAppleMusicPlaylists & areaMask: {Other: "Playlists de Apple Music"},
		ContentPagePlaylist & areaMask:            {Other: "Playlist"},
		ContentPageAlbum & areaMask:               {Other: "Álbum"},
		ContentPageArtist & areaMask:              {Other: "Artista"},
		ContentPageSearch & areaMask:              {Other: "Buscar"},
		ContentPageSettings & areaMask:            {Other: "Configuración"},
		ContentPageRecentlyPlayed & areaMask:      {Other: "Reproducido recientemente"},
	}
}
