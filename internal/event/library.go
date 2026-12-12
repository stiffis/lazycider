package event

import "github.com/stiffis/lazycider/internal/music"

const (
	KindPlaylistsLoaded Kind = baseLibrary + iota
	KindContainerLoaded
	KindSongsLoaded
	KindSectionLoaded
	KindPinsChanged
	KindContextChanged
	KindRecentlyPlayedLoaded
)

type PlaylistContext struct {
	Ref    music.ItemRef
	Name   string
	IDs    []string
	Cursor int
	Ready  bool
}

type PlaylistsLoaded struct {
	Playlists []music.Playlist
	Err       error
}

type ContainerLoaded struct {
	Ref    music.ItemRef
	Title  string
	Page   music.TrackPage
	Append bool
	Err    error
}

type SongsLoaded struct {
	Page   music.TrackPage
	Append bool
	Err    error
}

type SectionLoaded struct {
	Section music.Section
	Page    music.ItemPage
	Append  bool
	Err     error
}

type PinsChanged struct {
	Pins  []music.Item
	Marks []rune
}

type ContextChanged struct{ Ctx PlaylistContext }

type RecentlyPlayedLoaded struct {
	Items []music.Item
	Err   error
}

func (PlaylistsLoaded) Kind() Kind      { return KindPlaylistsLoaded }
func (ContainerLoaded) Kind() Kind      { return KindContainerLoaded }
func (SongsLoaded) Kind() Kind          { return KindSongsLoaded }
func (SectionLoaded) Kind() Kind        { return KindSectionLoaded }
func (PinsChanged) Kind() Kind          { return KindPinsChanged }
func (ContextChanged) Kind() Kind       { return KindContextChanged }
func (RecentlyPlayedLoaded) Kind() Kind { return KindRecentlyPlayedLoaded }
