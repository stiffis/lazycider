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
	ContentSidebarSearch
	ContentSectionAppleMusic
	ContentSectionLibrary
	ContentSectionPins
	ContentSectionAppleMusicPlaylists
	ContentSectionPlaylists
	ContentPinsEmpty
	ContentColNumber
	ContentColTitle
	ContentColArtist
	ContentColAlbum
	ContentColGenre
	ContentColTime
	ContentKindPlaylist
	ContentKindAlbum
	ContentKindArtist
	ContentItemSong
	ContentItemAlbum
	ContentItemArtist
	ContentItemPlaylist
	ContentItemStation
	ContentHeroPlay
	ContentFactsSongs
	ContentFactsHours
	ContentFactsMinutes
	ContentHintPlay
	ContentHintNext
	ContentHintLater
	ContentHintPlayNext
	ContentHintPlayLater
	ContentHintRetry
	ContentHintSearchList
	ContentHintSearchCatalog
	ContentHintSettings
	ContentHintHistory
	ContentStateLoading
	ContentStateEmpty
	ContentStateError
	ContentStateErrorReason
	ContentStateNoSongs
	ContentSearchSearching
	ContentSearchNoResults
	ContentSearchEmpty
	ContentSearchPreviewLoading
	ContentShelfPinned
	ContentShelfRange
	ContentUpNextQueue
	ContentUpNextHistory
	ContentUpNextClear
	ContentUpNextNothing
	ContentUpNextAutoplayContinues
	ContentUpNextAutoplaySimilar
	ContentUpNextThenSimilar
	ContentUpNextNoQueue
	ContentUpNextHistoryLocal
	ContentUpNextHistoryEmpty
	ContentUpNextNotConnected
	ContentAgoNow
	ContentAgoMinutes
	ContentAgoHours
	ContentLyricsTitle
	ContentLyricsSynced
	ContentLyricsPlain
	ContentLyricsNone
	ContentLyricsTried
	ContentLyricsLoading
	ContentLyricsAsking
	ContentLyricsOff
	ContentLyricsNoSong
	ContentShelfTopSongs
)

func contentNames() []string {
	return []string{
		ContentPageHome & areaMask:                   "content.page.home",
		ContentPageNew & areaMask:                    "content.page.new",
		ContentPageRadio & areaMask:                  "content.page.radio",
		ContentPageRecentlyAdded & areaMask:          "content.page.recently_added",
		ContentPageSongs & areaMask:                  "content.page.songs",
		ContentPageAlbums & areaMask:                 "content.page.albums",
		ContentPageArtists & areaMask:                "content.page.artists",
		ContentPageAppleMusicPlaylists & areaMask:    "content.page.apple_music_playlists",
		ContentPagePlaylist & areaMask:               "content.page.playlist",
		ContentPageAlbum & areaMask:                  "content.page.album",
		ContentPageArtist & areaMask:                 "content.page.artist",
		ContentPageSearch & areaMask:                 "content.page.search",
		ContentPageSettings & areaMask:               "content.page.settings",
		ContentPageRecentlyPlayed & areaMask:         "content.page.recently_played",
		ContentSidebarSearch & areaMask:              "content.sidebar.search",
		ContentSectionAppleMusic & areaMask:          "content.section.apple_music",
		ContentSectionLibrary & areaMask:             "content.section.library",
		ContentSectionPins & areaMask:                "content.section.pins",
		ContentSectionAppleMusicPlaylists & areaMask: "content.section.apple_music_playlists",
		ContentSectionPlaylists & areaMask:           "content.section.playlists",
		ContentPinsEmpty & areaMask:                  "content.pins.empty",
		ContentColNumber & areaMask:                  "content.col.number",
		ContentColTitle & areaMask:                   "content.col.title",
		ContentColArtist & areaMask:                  "content.col.artist",
		ContentColAlbum & areaMask:                   "content.col.album",
		ContentColGenre & areaMask:                   "content.col.genre",
		ContentColTime & areaMask:                    "content.col.time",
		ContentKindPlaylist & areaMask:               "content.kind.playlist",
		ContentKindAlbum & areaMask:                  "content.kind.album",
		ContentKindArtist & areaMask:                 "content.kind.artist",
		ContentItemSong & areaMask:                   "content.item.song",
		ContentItemAlbum & areaMask:                  "content.item.album",
		ContentItemArtist & areaMask:                 "content.item.artist",
		ContentItemPlaylist & areaMask:               "content.item.playlist",
		ContentItemStation & areaMask:                "content.item.station",
		ContentHeroPlay & areaMask:                   "content.hero.play",
		ContentFactsSongs & areaMask:                 "content.facts.songs",
		ContentFactsHours & areaMask:                 "content.facts.hours",
		ContentFactsMinutes & areaMask:               "content.facts.minutes",
		ContentHintPlay & areaMask:                   "content.hint.play",
		ContentHintNext & areaMask:                   "content.hint.next",
		ContentHintLater & areaMask:                  "content.hint.later",
		ContentHintPlayNext & areaMask:               "content.hint.play_next",
		ContentHintPlayLater & areaMask:              "content.hint.play_later",
		ContentHintRetry & areaMask:                  "content.hint.retry",
		ContentHintSearchList & areaMask:             "content.hint.search_list",
		ContentHintSearchCatalog & areaMask:          "content.hint.search_catalog",
		ContentHintSettings & areaMask:               "content.hint.settings",
		ContentHintHistory & areaMask:                "content.hint.history",
		ContentStateLoading & areaMask:               "content.state.loading",
		ContentStateEmpty & areaMask:                 "content.state.empty",
		ContentStateError & areaMask:                 "content.state.error",
		ContentStateErrorReason & areaMask:           "content.state.error_reason",
		ContentStateNoSongs & areaMask:               "content.state.no_songs",
		ContentSearchSearching & areaMask:            "content.search.searching",
		ContentSearchNoResults & areaMask:            "content.search.no_results",
		ContentSearchEmpty & areaMask:                "content.search.empty",
		ContentSearchPreviewLoading & areaMask:       "content.search.preview_loading",
		ContentShelfPinned & areaMask:                "content.shelf.pinned",
		ContentShelfRange & areaMask:                 "content.shelf.range",
		ContentUpNextQueue & areaMask:                "content.upnext.queue",
		ContentUpNextHistory & areaMask:              "content.upnext.history",
		ContentUpNextClear & areaMask:                "content.upnext.clear",
		ContentUpNextNothing & areaMask:              "content.upnext.nothing",
		ContentUpNextAutoplayContinues & areaMask:    "content.upnext.autoplay_continues",
		ContentUpNextAutoplaySimilar & areaMask:      "content.upnext.autoplay_similar",
		ContentUpNextThenSimilar & areaMask:          "content.upnext.then_similar",
		ContentUpNextNoQueue & areaMask:              "content.upnext.no_queue",
		ContentUpNextHistoryLocal & areaMask:         "content.upnext.history_local",
		ContentUpNextHistoryEmpty & areaMask:         "content.upnext.history_empty",
		ContentUpNextNotConnected & areaMask:         "content.upnext.not_connected",
		ContentAgoNow & areaMask:                     "content.ago.now",
		ContentAgoMinutes & areaMask:                 "content.ago.minutes",
		ContentAgoHours & areaMask:                   "content.ago.hours",
		ContentLyricsTitle & areaMask:                "content.lyrics.title",
		ContentLyricsSynced & areaMask:               "content.lyrics.synced",
		ContentLyricsPlain & areaMask:                "content.lyrics.plain",
		ContentLyricsNone & areaMask:                 "content.lyrics.none",
		ContentLyricsTried & areaMask:                "content.lyrics.tried",
		ContentLyricsLoading & areaMask:              "content.lyrics.loading",
		ContentLyricsAsking & areaMask:               "content.lyrics.asking",
		ContentLyricsOff & areaMask:                  "content.lyrics.off",
		ContentLyricsNoSong & areaMask:               "content.lyrics.no_song",
		ContentShelfTopSongs & areaMask:              "content.shelf.top_songs",
	}
}
