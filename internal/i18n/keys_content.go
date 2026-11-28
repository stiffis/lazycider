package i18n

const (
	ContentPageHome Key = AreaContent + iota
	ContentPageNew
	ContentPageRadio
	ContentPageRecentlyAdded
	ContentPageSongs
	ContentPageAlbums
	ContentPageArtists
	ContentPageAppleMusicPlaylists
	ContentPagePlaylist
	ContentPageAlbum
	ContentPageArtist
	ContentPageSearch
	ContentPageSettings
	ContentPageRecentlyPlayed
)

func contentNames() []string {
	return []string{
		ContentPageHome & areaMask:                "content.page.home",
		ContentPageNew & areaMask:                 "content.page.new",
		ContentPageRadio & areaMask:               "content.page.radio",
		ContentPageRecentlyAdded & areaMask:       "content.page.recently_added",
		ContentPageSongs & areaMask:               "content.page.songs",
		ContentPageAlbums & areaMask:              "content.page.albums",
		ContentPageArtists & areaMask:             "content.page.artists",
		ContentPageAppleMusicPlaylists & areaMask: "content.page.apple_music_playlists",
		ContentPagePlaylist & areaMask:            "content.page.playlist",
		ContentPageAlbum & areaMask:               "content.page.album",
		ContentPageArtist & areaMask:              "content.page.artist",
		ContentPageSearch & areaMask:              "content.page.search",
		ContentPageSettings & areaMask:            "content.page.settings",
		ContentPageRecentlyPlayed & areaMask:      "content.page.recently_played",
	}
}
