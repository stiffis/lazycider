package i18n

func enContent() []Entry {
	return []Entry{
		ContentPageHome & areaMask:                {Other: "Home"},
		ContentPageNew & areaMask:                 {Other: "New"},
		ContentPageRadio & areaMask:               {Other: "Radio"},
		ContentPageRecentlyAdded & areaMask:       {Other: "Recently Added"},
		ContentPageSongs & areaMask:               {Other: "Songs"},
		ContentPageAlbums & areaMask:              {Other: "Albums"},
		ContentPageArtists & areaMask:             {Other: "Artists"},
		ContentPageAppleMusicPlaylists & areaMask: {Other: "Apple Music Playlists"},
		ContentPagePlaylist & areaMask:            {Other: "Playlist"},
		ContentPageAlbum & areaMask:               {Other: "Album"},
		ContentPageArtist & areaMask:              {Other: "Artist"},
		ContentPageSearch & areaMask:              {Other: "Search"},
		ContentPageSettings & areaMask:            {Other: "Settings"},
		ContentPageRecentlyPlayed & areaMask:      {Other: "Recently Played"},
	}
}
